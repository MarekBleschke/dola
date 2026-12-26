"""Tests for download.py against a local HTTP server (never the real dumps)."""
import contextlib
import hashlib
import http.server
import io
import json
import tempfile
import threading
import unittest
import zipfile
from pathlib import Path

import download

PAYLOAD = bytes(range(256)) * 4096  # 1 MiB, several chunks


def make_zip(with_branded=True):
    """A USDA-shaped zip: CSVs inside a release-named folder, plus files we don't need."""
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w") as z:
        z.writestr("FDC_branded_2026-10-29/", "")
        z.writestr("FDC_branded_2026-10-29/food.csv", "food\n")
        if with_branded:
            z.writestr("FDC_branded_2026-10-29/branded_food.csv", "branded\n")
        z.writestr("FDC_branded_2026-10-29/food_attribute.csv", "unused\n")
    return buf.getvalue()


ZIP = make_zip()
STALE_ZIP = make_zip(with_branded=False)
FILES = {"/dump.gz": PAYLOAD, "/usda.zip": ZIP, "/norange.gz": PAYLOAD, "/stale.zip": STALE_ZIP}
NO_RANGE = {"/norange.gz"}  # served as if the server ignored Range headers


class Handler(http.server.BaseHTTPRequestHandler):
    """Static files with HEAD, single-range `Range: bytes=N-` support and a fault switch."""
    protocol_version = "HTTP/1.1"
    seen_user_agents = []
    seen_paths = []
    seen_ranges = []
    drop_after = {}  # path -> bytes to send before cutting the connection (once)

    def do_HEAD(self):
        self.respond(head=True)

    def do_GET(self):
        Handler.seen_user_agents.append(self.headers.get("User-Agent"))
        Handler.seen_paths.append(self.path)
        Handler.seen_ranges.append(self.headers.get("Range"))
        self.respond(head=False)

    def respond(self, head):
        body = FILES.get(self.path)
        if body is None:
            self.send_error(404)
            return
        ranged = self.path not in NO_RANGE
        etag = '"%s"' % hashlib.sha256(body).hexdigest()[:16]
        start = 0
        rng = self.headers.get("Range")
        if_range = self.headers.get("If-Range")
        if (ranged and rng and rng.startswith("bytes=") and rng.endswith("-")
                and if_range in (None, etag)):
            start = int(rng[len("bytes="):-1])
        if start >= len(body):
            self.send_response(416)
            self.send_header("Content-Range", f"bytes */{len(body)}")
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        if start:
            self.send_response(206)
            self.send_header("Content-Range", f"bytes {start}-{len(body) - 1}/{len(body)}")
        else:
            self.send_response(200)
        if ranged:
            self.send_header("Accept-Ranges", "bytes")
        self.send_header("ETag", etag)
        self.send_header("Content-Length", str(len(body) - start))
        self.end_headers()
        if head:
            return
        cut = Handler.drop_after.pop(self.path, None)
        if cut is not None:
            self.wfile.write(body[start:start + cut])
            self.wfile.flush()
            self.close_connection = True
            return
        self.wfile.write(body[start:])

    def log_message(self, *args):
        pass


class LocalServerTestCase(unittest.TestCase):
    """Serves FILES from a local HTTP server and gives each test a temp dir."""

    @classmethod
    def setUpClass(cls):
        cls.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=cls.server.serve_forever, daemon=True).start()
        cls.base = f"http://127.0.0.1:{cls.server.server_address[1]}"

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        Handler.seen_user_agents.clear()
        Handler.seen_paths.clear()
        Handler.seen_ranges.clear()
        Handler.drop_after.clear()


class FetchTests(LocalServerTestCase):
    def test_streams_file_to_disk_with_user_agent_and_progress(self):
        dest = Path(self.tmp.name) / "off" / "dump.gz"
        out = io.StringIO()
        size = download.fetch(f"{self.base}/dump.gz", dest, progress=out)
        self.assertEqual(dest.read_bytes(), PAYLOAD)
        self.assertEqual(size, len(PAYLOAD))
        self.assertEqual(Handler.seen_user_agents, ["ziva-catalog-build/1.0"])
        self.assertIn("100%", out.getvalue())

    def test_http_error_raises_and_leaves_no_file(self):
        dest = Path(self.tmp.name) / "missing.gz"
        with self.assertRaises(download.DownloadError):
            download.fetch(f"{self.base}/nope", dest, progress=io.StringIO())
        self.assertFalse(dest.exists())


class ResumeTests(LocalServerTestCase):
    def fetch(self, path, dest):
        return download.fetch(f"{self.base}{path}", dest, progress=io.StringIO())

    def test_interrupted_download_keeps_part_and_resumes_with_range(self):
        dest = Path(self.tmp.name) / "dump.gz"
        Handler.drop_after["/dump.gz"] = 300_000
        with self.assertRaises(download.DownloadError):
            self.fetch("/dump.gz", dest)
        self.assertFalse(dest.exists())
        self.assertEqual(dest.with_name("dump.gz.part").stat().st_size, 300_000)

        self.assertEqual(self.fetch("/dump.gz", dest), len(PAYLOAD))
        self.assertEqual(Handler.seen_ranges[-1], "bytes=300000-")
        self.assertEqual(dest.read_bytes(), PAYLOAD)
        self.assertFalse(dest.with_name("dump.gz.part").exists())

    def test_resume_is_refused_when_the_remote_file_changed(self):
        # Load-balanced mirrors (seen on fdc.nal.usda.gov) can serve different versions of
        # one URL; If-Range makes the server send the whole new file instead of a splice.
        dest = Path(self.tmp.name) / "dump.gz"
        Handler.drop_after["/dump.gz"] = 300_000
        with self.assertRaises(download.DownloadError):
            self.fetch("/dump.gz", dest)
        changed = bytes(reversed(PAYLOAD))
        self.addCleanup(FILES.__setitem__, "/dump.gz", PAYLOAD)
        FILES["/dump.gz"] = changed
        self.assertEqual(self.fetch("/dump.gz", dest), len(changed))
        self.assertEqual(dest.read_bytes(), changed)

    def test_part_without_recorded_validator_is_not_resumed(self):
        dest = Path(self.tmp.name) / "dump.gz"
        dest.with_name("dump.gz.part").write_bytes(b"x" * 1000)  # unknown origin
        self.assertEqual(self.fetch("/dump.gz", dest), len(PAYLOAD))
        self.assertEqual(Handler.seen_ranges, [None])
        self.assertEqual(dest.read_bytes(), PAYLOAD)

    def test_part_past_the_end_restarts_and_still_verifies_the_content(self):
        # A .part as long as the file gets 416 from the server; the fresh download that
        # follows must still go through `verify` (a stale zip must not slip through).
        dest = Path(self.tmp.name) / "stale.zip"
        dest.with_name("stale.zip.part").write_bytes(STALE_ZIP)
        etag = '"%s"' % hashlib.sha256(STALE_ZIP).hexdigest()[:16]
        dest.with_name("stale.zip.part.validator").write_text(etag + "\n")
        with self.assertRaises(download.BadContent):
            download.fetch(f"{self.base}/stale.zip", dest, progress=io.StringIO(),
                           verify=lambda part: download.check_zip(part, ["branded_food.csv"]))
        self.assertEqual(Handler.seen_ranges, [f"bytes={len(STALE_ZIP)}-", None])
        self.assertFalse(dest.exists())

    def test_server_without_range_support_restarts_from_zero(self):
        dest = Path(self.tmp.name) / "norange.gz"
        dest.with_name("norange.gz.part").write_bytes(b"garbage")
        self.assertEqual(self.fetch("/norange.gz", dest), len(PAYLOAD))
        self.assertEqual(dest.read_bytes(), PAYLOAD)


class MainTests(LocalServerTestCase):
    """download.main() with a fixture sources.json pointing at the local server."""

    def setUp(self):
        super().setUp()
        d = Path(self.tmp.name)
        self.raw = d / "raw"
        self.sources = d / "sources.json"
        self.sources.write_text(json.dumps({
            "off": {"url": f"{self.base}/dump.gz", "group": "off"},
            "usda_branded": {"url": f"{self.base}/usda.zip", "group": "usda",
                             "extract": ["food.csv", "branded_food.csv"]},
        }))

    def run_main(self, *args):
        with contextlib.redirect_stderr(io.StringIO()):
            return download.main(list(args), sources_path=self.sources, raw=self.raw)

    def test_only_usda_fetches_and_extracts_listed_csvs_flat(self):
        self.assertEqual(self.run_main("--only", "usda"), 0)
        self.assertEqual(Handler.seen_paths, ["/usda.zip"])
        d = self.raw / "usda_branded"
        self.assertEqual((d / "food.csv").read_text(), "food\n")
        self.assertEqual((d / "branded_food.csv").read_text(), "branded\n")
        self.assertFalse((d / "food_attribute.csv").exists())
        self.assertFalse((self.raw / "off").exists())

    def test_only_off_skips_usda(self):
        self.assertEqual(self.run_main("--only", "off"), 0)
        self.assertEqual(Handler.seen_paths, ["/dump.gz"])

    def test_existing_zip_is_extracted_again_if_csvs_are_missing(self):
        self.run_main("--only", "usda")
        (self.raw / "usda_branded" / "food.csv").unlink()
        Handler.seen_paths.clear()
        self.assertEqual(self.run_main("--only", "usda"), 0)
        self.assertEqual(Handler.seen_paths, [])
        self.assertTrue((self.raw / "usda_branded" / "food.csv").exists())

    def test_skips_file_whose_size_matches_content_length(self):
        self.run_main("--only", "off")
        Handler.seen_paths.clear()
        self.assertEqual(self.run_main("--only", "off"), 0)
        self.assertEqual(Handler.seen_paths, [])  # only a HEAD request

    def test_redownloads_file_whose_size_differs(self):
        dest = self.raw / "off" / "dump.gz"
        dest.parent.mkdir(parents=True)
        dest.write_bytes(b"stale")
        self.assertEqual(self.run_main("--only", "off"), 0)
        self.assertEqual(dest.read_bytes(), PAYLOAD)

    def test_force_redownloads_and_reextracts(self):
        self.run_main()
        (self.raw / "usda_branded" / "food.csv").write_text("FOOD\n")
        Handler.seen_paths.clear()
        self.assertEqual(self.run_main("--force"), 0)
        self.assertEqual(sorted(Handler.seen_paths), ["/dump.gz", "/usda.zip"])
        self.assertEqual((self.raw / "usda_branded" / "food.csv").read_text(), "food\n")

    def test_writes_manifest_with_url_size_sha256_and_time(self):
        import hashlib
        self.assertEqual(self.run_main(), 0)
        manifest = json.loads((self.raw / "manifest.json").read_text())
        off = manifest["off"]
        self.assertEqual(off["url"], f"{self.base}/dump.gz")
        self.assertEqual(off["file"], "off/dump.gz")
        self.assertEqual(off["size"], len(PAYLOAD))
        self.assertEqual(off["sha256"], hashlib.sha256(PAYLOAD).hexdigest())
        self.assertRegex(off["downloaded_at"], r"^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d")
        self.assertEqual(manifest["usda_branded"]["sha256"], hashlib.sha256(ZIP).hexdigest())

    def test_skipped_file_keeps_its_manifest_entry_and_only_group_merges(self):
        self.run_main()
        first = json.loads((self.raw / "manifest.json").read_text())
        self.run_main("--only", "off")
        self.assertEqual(json.loads((self.raw / "manifest.json").read_text()), first)

    def test_file_present_without_manifest_entry_is_hashed_into_manifest(self):
        import hashlib
        dest = self.raw / "off" / "dump.gz"
        dest.parent.mkdir(parents=True)
        dest.write_bytes(PAYLOAD)  # e.g. copied from another checkout
        self.assertEqual(self.run_main("--only", "off"), 0)
        self.assertEqual(Handler.seen_paths, [])
        entry = json.loads((self.raw / "manifest.json").read_text())["off"]
        self.assertEqual(entry["sha256"], hashlib.sha256(PAYLOAD).hexdigest())

    def test_generic_sources_only_with_flag(self):
        cfg = json.loads(self.sources.read_text())
        cfg["usda_foundation"] = {"url": f"{self.base}/usda.zip", "group": "usda", "generic": True,
                                  "extract": ["food.csv"]}
        self.sources.write_text(json.dumps(cfg))
        self.run_main("--only", "usda")
        self.assertFalse((self.raw / "usda_foundation").exists())
        self.assertEqual(self.run_main("--only", "usda", "--with-generic"), 0)
        self.assertTrue((self.raw / "usda_foundation" / "food.csv").exists())

    def test_zip_lacking_listed_files_never_replaces_the_present_one(self):
        # fdc.nal.usda.gov has served a stale, smaller zip under the same URL from one of
        # its backends: a re-download must not clobber the good copy with it.
        dest = self.raw / "usda_branded" / "stale.zip"
        dest.parent.mkdir(parents=True)
        dest.write_bytes(ZIP)
        cfg = json.loads(self.sources.read_text())
        cfg["usda_branded"]["url"] = f"{self.base}/stale.zip"
        self.sources.write_text(json.dumps(cfg))
        self.assertEqual(self.run_main("--only", "usda"), 1)
        self.assertEqual(Handler.seen_paths, ["/stale.zip"] * download.ATTEMPTS)
        self.assertEqual(dest.read_bytes(), ZIP)
        self.assertFalse(dest.with_name("stale.zip.part").exists())

    def test_zip_missing_a_listed_file_is_an_error(self):
        cfg = json.loads(self.sources.read_text())
        cfg["usda_branded"]["extract"].append("food_nutrient.csv")
        self.sources.write_text(json.dumps(cfg))
        self.assertEqual(self.run_main("--only", "usda"), 1)


if __name__ == "__main__":
    unittest.main()
