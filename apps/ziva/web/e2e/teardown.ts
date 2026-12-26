import { rmSync } from "node:fs";

export default function teardown() {
  const dir = process.env.ZIVA_E2E_DIR;
  if (dir) rmSync(dir, { recursive: true, force: true });
}
