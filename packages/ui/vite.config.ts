import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

// The catalogue. The library itself has no build: apps compile its source.
export default defineConfig({
  root: "catalogue",
  plugins: [react(), tailwindcss()],
  build: { outDir: "../dist", emptyOutDir: true },
  server: {
    host: "127.0.0.1",
    strictPort: true,
    // A phone asks for the host's Tailscale name.
    allowedHosts: [".ts.net"],
  },
  test: {
    root: import.meta.dirname,
    environment: "jsdom",
    // A page of its own for every file, as with the default pool, but set up in half the time.
    pool: "vmThreads",
    include: ["src/**/*.test.tsx", "lint/**/*.test.js"],
    setupFiles: ["src/test-setup.ts"],
  },
});
