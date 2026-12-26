import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { VitePWA } from "vite-plugin-pwa";
import { defineConfig } from "vitest/config";

export default defineConfig({
  define: {
    __ZIVA_VERSION__: JSON.stringify(process.env.ZIVA_VERSION || "dev"),
    // Names this build, so that reads saved by another build are discarded. The
    // version can't: every unstamped build is "dev".
    __BUILD_ID__: JSON.stringify(Date.now().toString(36)),
  },
  plugins: [react(), tailwindcss(), VitePWA({
    strategies: "injectManifest",
    srcDir: "src",
    filename: "sw.ts",
    injectRegister: false,
    injectManifest: { globPatterns: ["**/*.{js,css,html,png,wasm}"] },
    manifest: {
      name: "ziva",
      short_name: "ziva",
      description: "Your current meal prep plan, guide and grocery list.",
      start_url: "/",
      scope: "/",
      display: "standalone",
      theme_color: "#171717",
      background_color: "#ffffff",
      icons: [
        { src: "/icon-192.png", sizes: "192x192", type: "image/png", purpose: "any" },
        { src: "/icon-512.png", sizes: "512x512", type: "image/png", purpose: "any" },
      ],
    },
  })],
  // The UI library is linked from packages/. It must use this app's copies of these,
  // even when its own development packages are installed beside it.
  resolve: { dedupe: ["react", "react-dom", "@base-ui/react", "@dnd-kit/core", "@dnd-kit/sortable"] },
  test: {
    // A test file that needs a page starts with "// @vitest-environment jsdom", which is slow to set up.
    environment: "node",
    // A page of its own for every file, as with the default pool, but set up in half the time.
    pool: "vmThreads",
    include: ["src/**/*.test.{ts,tsx}"],
    setupFiles: ["src/test-setup.ts"],
  },
});
