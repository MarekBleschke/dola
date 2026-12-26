import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import { VitePWA } from "vite-plugin-pwa";

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    VitePWA({
      registerType: "autoUpdate",
      workbox: {
        globPatterns: ["**/*.{html,js,css,png}"],
        navigateFallbackDenylist: [/^\/api(?:\/|$)/],
      },
      manifest: {
        name: "Mera",
        short_name: "Mera",
        lang: "pl",
        description: "Domowy budżet",
        start_url: "/",
        display: "standalone",
        // One colour for both themes: a manifest can't follow the system.
        theme_color: "#171717",
        background_color: "#171717",
        icons: [
          { src: "/icon-192.png", sizes: "192x192", type: "image/png" },
          { src: "/icon-512.png", sizes: "512x512", type: "image/png" },
        ],
      },
    }),
  ],
  // The UI library is linked from packages/. It must use this app's copies of these,
  // even when its own development packages are installed beside it.
  resolve: { dedupe: ["react", "react-dom", "@base-ui/react", "@dnd-kit/core", "@dnd-kit/sortable"] },
});
