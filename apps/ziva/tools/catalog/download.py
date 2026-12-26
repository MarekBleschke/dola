"""Download the source dumps into $XDG_CACHE_HOME/ziva/catalog/raw/<key>/ (spec section 3).

    python3 tools/catalog/download.py [--only off|usda] [--with-generic] [--force]

Source URLs live in tools/catalog/sources.json as
    {key: {"url": ..., "group": "off"|"usda", "extract": [csv names], "generic": bool}}.
`fetch` streams one URL to disk in chunks; it never holds the file in memory.
A source with "extract" is a zip: the listed files are extracted flat into
$XDG_CACHE_HOME/ziva/catalog/raw/<key>/ (zip folder names dropped), and re-extracted when missing or of the
wrong size.

USDA file names carry the release date, so update the URLs in sources.json from
https://fdc.nal.usda.gov/download-datasets for a new release.

A file already present with the size the server reports (HEAD Content-Length) is
skipped unless --force. An interrupted download leaves `<file>.part`, which the next
run resumes with an HTTP Range request (or restarts if the server ignores Range).
$XDG_CACHE_HOME/ziva/catalog/raw/manifest.json records url, file, size, sha256 and downloaded_at per source key;
build_db.py copies it into the DB's meta table.

Sources marked "generic": true (USDA Foundation, SR Legacy: no barcodes) are only
fetched with --with-generic.
"""
import argparse
import contextlib
import hashlib
import http.client
import json
import shutil
import sys
import time
import urllib.error
import urllib.request
import zipfile
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import urlsplit

import xdg

RAW = xdg.raw_dir()  # $XDG_CACHE_HOME/ziva/catalog/raw, never inside the repo
SOURCES = Path(__file__).resolve().parent / "sources.json"

USER_AGENT = "ziva-catalog-build/1.0"
CHUNK = 1 << 20
ATTEMPTS = 3  # downloads whose content fails verification are retried this often


class DownloadError(Exception):
    pass


class BadContent(DownloadError):
    """The bytes arrived but are not what the source should be (e.g. a zip lacking files)."""


def _progress_line(done, total, started):
    rate = done / max(time.monotonic() - started, 1e-6) / 1e6
    if total:
        return f"\r  {done / 1e6:,.1f} / {total / 1e6:,.1f} MB ({done * 100 // total}%) {rate:.1f} MB/s"
    return f"\r  {done / 1e6:,.1f} MB {rate:.1f} MB/s"


def fetch(url, dest, progress=None, verify=None):
    """Stream `url` to `dest` via `dest.part`. Returns the final byte count.

    A leftover .part (from an interrupted run) is resumed with `Range: bytes=N-` plus
    `If-Range: <validator>`, the ETag or Last-Modified recorded in `.part.validator` when
    the .part was started; without one there is no resume. If the server answers 200
    instead of 206 (no Range support, or the file changed) the download restarts from
    zero. Network errors keep the .part for the next run; HTTP errors delete it.
    `verify(part_path)` may raise DownloadError to reject the content before it replaces
    `dest`; the .part is then deleted.
    """
    progress = progress or sys.stderr
    dest = Path(dest)
    dest.parent.mkdir(parents=True, exist_ok=True)
    part = dest.with_name(dest.name + ".part")
    validator_file = dest.with_name(dest.name + ".part.validator")
    validator = validator_file.read_text().strip() if validator_file.exists() else ""
    offset = part.stat().st_size if part.exists() and validator else 0
    headers = {"User-Agent": USER_AGENT}
    if offset:
        headers["Range"] = f"bytes={offset}-"
        headers["If-Range"] = validator
    req = urllib.request.Request(url, headers=headers)
    try:
        with urllib.request.urlopen(req) as resp:
            resumed = offset and resp.status == 206 and _range_start(resp) == offset
            if not resumed:
                offset = 0
                _record_validator(validator_file, resp)
            if resumed:
                progress.write(f"  resuming at {offset / 1e6:,.1f} MB\n")
            length = resp.headers.get("Content-Length")
            total = offset + int(length) if length else 0
            with open(part, "ab" if resumed else "wb") as out:
                done, started, last = offset, time.monotonic(), 0.0
                while chunk := resp.read(CHUNK):
                    out.write(chunk)
                    done += len(chunk)
                    now = time.monotonic()
                    if now - last >= 0.5:
                        progress.write(_progress_line(done, total, started))
                        progress.flush()
                        last = now
            progress.write(_progress_line(done, total or done, started) + "\n")
    except urllib.error.HTTPError as e:
        e.close()
        part.unlink(missing_ok=True)
        validator_file.unlink(missing_ok=True)
        if e.code == 416 and offset:  # .part is already complete or larger than the file
            return fetch(url, dest, progress, verify)
        raise DownloadError(f"{url}: {e}") from e
    except (urllib.error.URLError, OSError, http.client.HTTPException) as e:
        raise DownloadError(f"{url}: {e!r} (partial download kept, rerun to resume)") from e
    if total and done != total:
        raise DownloadError(f"{url}: got {done} bytes, expected {total} "
                            "(partial download kept, rerun to resume)")
    if verify is not None:
        try:
            verify(part)
        except DownloadError:
            part.unlink(missing_ok=True)
            validator_file.unlink(missing_ok=True)
            raise
    part.replace(dest)
    validator_file.unlink(missing_ok=True)
    return done


def _record_validator(path, resp):
    """Remember what identifies this version of the file, for a later If-Range."""
    etag = resp.headers.get("ETag", "")
    value = etag if etag and not etag.startswith("W/") else resp.headers.get("Last-Modified", "")
    if value:
        path.write_text(value + "\n")
    else:
        path.unlink(missing_ok=True)


def _range_start(resp):
    """First byte offset of a 206 response's Content-Range (`bytes 100-199/200`), or None."""
    value = resp.headers.get("Content-Range", "")
    try:
        return int(value.split()[1].split("-")[0])
    except (IndexError, ValueError):
        return None


def check_zip(zip_path, names):
    """Raise BadContent unless zip_path is a zip containing every basename in names."""
    with _open_zip(zip_path) as z:
        _members(z, zip_path, names)


@contextlib.contextmanager
def _open_zip(zip_path):
    """zipfile.ZipFile(zip_path); an unreadable or corrupt zip raises BadContent."""
    try:
        z = zipfile.ZipFile(zip_path)
    except (zipfile.BadZipFile, OSError) as e:
        raise BadContent(f"{zip_path}: {e}") from e
    with z:
        yield z


def _members(z, zip_path, names):
    """{basename: ZipInfo} of the zip's files; BadContent unless every name in names is there."""
    members = {Path(i.filename).name: i for i in z.infolist() if not i.is_dir()}
    missing = [n for n in names if n not in members]
    if missing:
        raise BadContent(f"{zip_path} lacks {', '.join(missing)} (truncated or "
                         "changed release? rerun with --force)")
    return members


def extract(zip_path, dest_dir, names, force=False):
    """Extract the members whose basename is in `names` flat into dest_dir.

    Members already present with the right size are left alone unless `force`. Returns the names
    actually written. Raises BadContent if the zip is unreadable or lacks a name, DownloadError
    if writing fails.
    """
    dest_dir = Path(dest_dir)
    written = []
    with _open_zip(zip_path) as z:
        members = _members(z, zip_path, names)
        try:
            for name in names:
                info, dest = members[name], dest_dir / name
                if not force and dest.exists() and dest.stat().st_size == info.file_size:
                    continue
                part = dest.with_name(name + ".part")
                with z.open(info) as src, open(part, "wb") as out:
                    shutil.copyfileobj(src, out, CHUNK)
                part.replace(dest)
                written.append(name)
        except zipfile.BadZipFile as e:  # e.g. a member failing its CRC
            raise BadContent(f"{zip_path}: {e}") from e
        except OSError as e:
            raise DownloadError(f"{zip_path}: {e}") from e
    return written


def load_sources(path=SOURCES):
    return json.loads(Path(path).read_text(encoding="utf-8"))


def selected(sources, only=None, with_generic=False):
    return {k: s for k, s in sources.items()
            if (only is None or s["group"] == only) and (with_generic or not s.get("generic"))}


def dest_for(key, url, raw=RAW):
    return raw / key / Path(urlsplit(url).path).name


def remote_size(url):
    """Content-Length from a HEAD request (redirects followed), or None if unknown.

    A failing HEAD (offline, 405, ...) is not fatal: a present file is then kept as is.
    """
    req = urllib.request.Request(url, method="HEAD", headers={"User-Agent": USER_AGENT})
    try:
        with urllib.request.urlopen(req) as resp:
            length = resp.headers.get("Content-Length")
            return int(length) if length else None
    except (urllib.error.URLError, OSError, http.client.HTTPException, ValueError) as e:
        if isinstance(e, urllib.error.HTTPError):
            e.close()
        print(f"warning: HEAD {url} failed: {e}", file=sys.stderr)
        return None


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        while chunk := f.read(CHUNK):
            h.update(chunk)
    return h.hexdigest()


def _now():
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def load_manifest(raw):
    path = raw / "manifest.json"
    return json.loads(path.read_text(encoding="utf-8")) if path.exists() else {}


def save_manifest(raw, manifest):
    raw.mkdir(parents=True, exist_ok=True)
    tmp = raw / "manifest.json.tmp"
    tmp.write_text(json.dumps(manifest, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    tmp.replace(raw / "manifest.json")


def manifest_entry(url, dest, raw, downloaded_at):
    return {"url": url, "file": dest.relative_to(raw).as_posix(), "size": dest.stat().st_size,
            "sha256": sha256_file(dest), "downloaded_at": downloaded_at}


def download_one(key, src, raw, manifest, force=False, log=None):
    """Fetch (or skip) one source, extract it, and update its manifest entry in place."""
    log = log or sys.stderr
    url, dest = src["url"], dest_for(key, src["url"], raw)
    size = remote_size(url)
    have = dest.stat().st_size if dest.exists() else None
    if not force and have is not None and (size is None or have == size):
        print(f"{key}: {dest} present ({have:,} bytes), skipping (use --force)", file=log)
        old = manifest.get(key, {})
        if old.get("url") != url or old.get("size") != have:
            print(f"{key}: hashing {dest.name} for the manifest", file=log)
            manifest[key] = manifest_entry(url, dest, raw, old.get("downloaded_at")
                                           or datetime.fromtimestamp(dest.stat().st_mtime, timezone.utc)
                                           .isoformat(timespec="seconds"))
    else:
        if force:
            dest.with_name(dest.name + ".part").unlink(missing_ok=True)
            dest.with_name(dest.name + ".part.validator").unlink(missing_ok=True)
        print(f"{key}: {url} -> {dest}", file=log)
        names = src.get("extract")
        verify = (lambda part: check_zip(part, names)) if names else None
        for attempt in range(1, ATTEMPTS + 1):
            try:
                fetch(url, dest, progress=log, verify=verify)
                break
            except BadContent as e:
                # USDA's mirrors sometimes serve a stale zip; network errors are not
                # retried here, they keep the .part for a resume on the next run.
                if attempt == ATTEMPTS:
                    raise
                print(f"{key}: {e}; retrying ({attempt}/{ATTEMPTS})", file=log)
        manifest[key] = manifest_entry(url, dest, raw, _now())
    if src.get("extract"):
        for name in extract(dest, dest.parent, src["extract"], force=force):
            print(f"{key}: extracted {name}", file=log)


def main(argv=None, sources_path=SOURCES, raw=RAW):
    p = argparse.ArgumentParser(description="Download the OFF and USDA dumps into $XDG_CACHE_HOME/ziva/catalog/raw/.")
    p.add_argument("--only", choices=["off", "usda"], help="download only one source group")
    p.add_argument("--with-generic", action="store_true",
                   help="also fetch USDA Foundation + SR Legacy (generic foods, no barcodes)")
    p.add_argument("--force", action="store_true",
                   help="re-download and re-extract even if the files are present")
    args = p.parse_args(argv)

    sources = selected(load_sources(sources_path), args.only, args.with_generic)
    if not sources:
        p.error(f"no sources configured for --only {args.only}")
    manifest = load_manifest(raw)
    try:
        for key, src in sources.items():
            download_one(key, src, raw, manifest, force=args.force)
            save_manifest(raw, manifest)
    except DownloadError as e:
        print(f"error: {e}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
