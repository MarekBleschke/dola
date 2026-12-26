import { expect, test } from "@playwright/test";

test("an unknown Host is forbidden on the app and the API", async ({ request }) => {
  for (const path of ["/", "/api/openapi.json"]) {
    const response = await request.get(path, { headers: { Host: "rebound.example" } });

    expect(response.status()).toBe(403);
    expect(await response.json()).toMatchObject({ detail: "host not allowed" });
  }
});

test("a Tailscale Host reaches the app", async ({ request }) => {
  const response = await request.get("/", { headers: { Host: "station.tailnet.ts.net" } });

  expect(response.status()).toBe(200);
});

test("a cross-site write is forbidden on the app and the API", async ({ request }) => {
  for (const path of ["/", "/api/openapi.json"]) {
    const response = await request.post(path, { headers: { "Sec-Fetch-Site": "cross-site" } });

    expect(response.status()).toBe(403);
    expect(await response.json()).toMatchObject({ detail: "cross-origin request rejected" });
  }
});
