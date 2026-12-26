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
  use: { baseURL: url },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"] } },
    { name: "phone", use: { ...devices["iPhone 13"], defaultBrowserType: "chromium" } },
  ],
  webServer: {
    cwd: fileURLToPath(new URL("..", import.meta.url)),
    command: "./bin/mera",
    env: { MERA_ADDR: address, MERA_DB: join(process.env.MERA_E2E_DIR, "mera.db") },
    url: `${url}/api/openapi.json`,
    reuseExistingServer: false,
  },
});
