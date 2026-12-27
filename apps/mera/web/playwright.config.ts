import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { defineConfig, devices } from "@playwright/test";

process.env.MERA_E2E_PORT ??= String(20000 + (process.pid % 20000));
process.env.MERA_E2E_DIR ??= mkdtempSync(join(tmpdir(), "mera-e2e-"));

const address = `127.0.0.1:${process.env.MERA_E2E_PORT}`;
const url = `http://${address}`;

export default defineConfig({
  testDir: "./e2e",
  globalTeardown: "./e2e/teardown.ts",
  forbidOnly: !!process.env.CI,
  // GitHub's slow machines fail tests at random. Locally a failure always shows.
  retries: process.env.CI ? 2 : 0,
  // Half of the processors, the default, leaves the rest idle: a test mostly waits.
  workers: "100%",
  use: { baseURL: url },
  // Every test runs at phone size. The screens hardly differ on a computer, so there only
  // the tests with a tag run: @desktop is for what a mouse could change and for each
  // screen's main use, and @desktop-only for what the phone doesn't run at all.
  projects: [
    { name: "desktop", grep: /@desktop/, use: { ...devices["Desktop Chrome"] } },
    { name: "phone", grepInvert: /@desktop-only/, use: { ...devices["iPhone 13"], defaultBrowserType: "chromium" } },
  ],
  webServer: {
    cwd: fileURLToPath(new URL("..", import.meta.url)),
    command: "./bin/mera",
    env: { MERA_ADDR: address, MERA_DB: join(process.env.MERA_E2E_DIR, "mera.db") },
    url: `${url}/api/openapi.json`,
    reuseExistingServer: false,
  },
});
