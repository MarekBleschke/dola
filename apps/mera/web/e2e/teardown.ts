import { rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, resolve } from "node:path";

export default function teardown() {
  const dir = process.env.MERA_E2E_DIR;
  if (dir && dirname(resolve(dir)) === resolve(tmpdir()) && /^mera-e2e-[\w]{6}$/.test(basename(dir))) {
    rmSync(dir, { force: true, recursive: true });
  }
}
