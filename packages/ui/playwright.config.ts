import { defineConfig, devices } from "@playwright/test";

// Workers load this file again, so the port chosen by the first load is kept in
// the environment they inherit.
process.env.UI_E2E_PORT ??= String(20000 + (process.pid % 20000));
const url = `http://127.0.0.1:${process.env.UI_E2E_PORT}`;

export default defineConfig({
  testDir: "e2e",
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  fullyParallel: true,
  // Half of the processors, the default, leaves the rest idle: a test mostly waits.
  workers: "100%",
  use: { baseURL: url, ...devices["Pixel 7"] },
  webServer: {
    // A production build, as apps ship: it rewrites styles for older browsers.
    command: `npx vite build && npx vite preview --host 127.0.0.1 --port ${process.env.UI_E2E_PORT} --strictPort`,
    url,
    reuseExistingServer: false,
  },
});
