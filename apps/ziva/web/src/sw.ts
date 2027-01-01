/// <reference lib="webworker" />
import { clientsClaim } from "workbox-core";
import { cleanupOutdatedCaches, createHandlerBoundToURL, precacheAndRoute } from "workbox-precaching";
import { NavigationRoute, registerRoute } from "workbox-routing";
import { NetworkFirst } from "workbox-strategies";
import type { WorkboxPlugin } from "workbox-core";

declare const self: ServiceWorkerGlobalScope & { __WB_MANIFEST: { url: string; revision: string | null }[] };

self.skipWaiting();
clientsClaim();
cleanupOutdatedCaches();
// cleanupOutdatedCaches only covers the precache, and an earlier build read the
// current plan's view to see whether the server was there. A device that
// installed it would keep that bucket for ever.
self.addEventListener("activate", (event) => event.waitUntil(caches.delete("ziva-current-plan-v1")));
precacheAndRoute(self.__WB_MANIFEST);
registerRoute(new NavigationRoute(createHandlerBoundToURL("index.html"), { denylist: [/^\/api\//] }));

function withHeader(response: Response, name: string, value: string) {
  const headers = new Headers(response.headers);
  headers.set(name, value);
  return new Response(response.body, { status: response.status, statusText: response.statusText, headers });
}

const freshness: WorkboxPlugin = {
  fetchDidSucceed: async ({ response }) => withHeader(response, "X-Ziva-Fetched-At", new Date().toISOString()),
  cachedResponseWillBeUsed: async ({ cachedResponse }) => cachedResponse
    ? withHeader(cachedResponse, "X-Ziva-From-Cache", "true")
    : undefined,
  cacheWillUpdate: async ({ response }) => response.status === 200 ? response : null,
};

// The reachability probe. Its cached answer is what tells the device that the
// server is unreachable, and carries the time the server last answered.
registerRoute(
  ({ url }) => url.origin === self.location.origin && url.pathname === "/api/health",
  new NetworkFirst({ cacheName: "ziva-health-v1", networkTimeoutSeconds: 3, plugins: [freshness] }),
  "GET",
);

// Both entry points read every document behind the lists, so unopened lists remain available.
registerRoute(
  ({ url }) => url.origin === self.location.origin && /^\/api\/grocery-lists(?:\/\d+)?$/.test(url.pathname),
  new NetworkFirst({ cacheName: "ziva-grocery-lists-v1", networkTimeoutSeconds: 3, plugins: [freshness] }),
  "GET",
);

// Every plan's view is read behind the grocery lists, so any plan can be added to a list offline.
registerRoute(
  ({ url }) => url.origin === self.location.origin && /^\/api\/plans\/\d+\/view$/.test(url.pathname),
  new NetworkFirst({ cacheName: "ziva-plan-views-v1", networkTimeoutSeconds: 3, plugins: [freshness] }),
  "GET",
);

// Every recipe's groceries are read there too, so any recipe can be added to a list offline.
registerRoute(
  ({ url }) => url.origin === self.location.origin && url.pathname === "/api/recipe-groceries",
  new NetworkFirst({ cacheName: "ziva-recipe-groceries-v1", networkTimeoutSeconds: 3, plugins: [freshness] }),
  "GET",
);
