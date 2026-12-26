import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { defineConfig, devices } from "@playwright/test";

// Workers load this file again, so the port and directory chosen by the first
// load are kept in the environment they inherit.
process.env.ZIVA_E2E_PORT ??= String(20000 + (process.pid % 20000));
process.env.ZIVA_E2E_DIR ??= mkdtempSync(join(tmpdir(), "ziva-e2e-"));

const url = `http://127.0.0.1:${process.env.ZIVA_E2E_PORT}`;

export default defineConfig({
  testDir: "e2e",
  globalTeardown: "./e2e/teardown.ts",
  forbidOnly: !!process.env.CI,
  // GitHub's slow machines fail tests at random. Locally a failure always shows.
  retries: process.env.CI ? 2 : 0,
  // Tests on the shared server tell their data apart by unique names, so they
  // need not run in file order.
  fullyParallel: true,
  // Half of the processors, the default, leaves the rest idle: a test mostly waits.
  workers: "100%",
  // Names the slowest spec files after every run; the default only names files over 15s.
  reportSlowTests: { max: 10, threshold: 5_000 },
  // No traces: recording one makes every test a fifth slower. The README says how to get one.
  use: { baseURL: url },
  // Every spec runs at phone size, in Chromium, as that is the only browser
  // installed. Specs named *.wide.spec.ts run on a computer instead, with a mouse
  // and keyboard.
  projects: [
    { name: "phone", testIgnore: /\.wide\.spec\.ts$/, use: { ...devices["Pixel 7"] } },
    { name: "wide", testMatch: /\.wide\.spec\.ts$/, use: { ...devices["Desktop Chrome"] } },
  ],
  webServer: {
    command: `../bin/ziva --addr 127.0.0.1:${process.env.ZIVA_E2E_PORT}`,
    env: { ZIVA_DB: join(process.env.ZIVA_E2E_DIR, "ziva.db") },
    url: `${url}/api/openapi.json`,
    reuseExistingServer: false,
  },
});
