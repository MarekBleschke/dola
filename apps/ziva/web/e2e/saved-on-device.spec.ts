import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";
import type { GroceryList } from "../src/groceries/groceryLists";

const savedAt = (page: Page) => page.getByText(/^Saved on this device/).locator("time");
// The time the service worker stamped on the copy of the list it keeps: the last
// read of that list that reached the server.
const cachedAt = (page: Page, id: number) => page.evaluate(async (url) => (await caches.match(url))?.headers.get("X-Ziva-Fetched-At") ?? null, `/api/grocery-lists/${id}`);

test("a list's page shows when the list was last saved on the device, and online each read moves it on", async ({ page }) => {
  const list = await (await page.request.post("/api/grocery-lists", { data: { name: "Corner shop" } })).json() as { id: number };
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  // The service worker answers this read, so its copy carries the time it was saved.
  await page.reload();
  await expect(page.getByText(/^Saved on this device \d{1,2}:\d{2}/)).toBeVisible();
  const first = Date.parse(await savedAt(page).getAttribute("datetime") ?? "");
  expect(first).not.toBeNaN();
  // The page reads the list again every two seconds while online, which saves it
  // again. Moving the page's clock brings that read on now.
  await expect(async () => {
    await page.clock.runFor(1_000);
    expect(Date.parse(await savedAt(page).getAttribute("datetime") ?? "")).toBeGreaterThan(first);
  }).toPass({ intervals: [50], timeout: 5_000 });
});

test("offline, a list's page keeps the time of the last read that reached the server, beside the strip's last load", async ({ page, context }) => {
  const list = await (await page.request.post("/api/grocery-lists", { data: { name: "Corner shop" } })).json() as { id: number };
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await expect(page.getByText(/^Saved on this device/)).toBeVisible();

  await context.setOffline(true);
  const offlineFrom = Date.now();
  await page.reload();
  await expect(page.getByRole("status", { name: "Offline status" })).toContainText(/Offline · Last loaded \d{1,2}:\d{2}/);
  const saved = await cachedAt(page, list.id) ?? "";
  expect(Date.parse(saved)).toBeLessThanOrEqual(offlineFrom);
  await expect(savedAt(page)).toHaveAttribute("datetime", saved);
  await expect(page.getByText(/^Saved on this device \d{1,2}:\d{2}/)).toBeVisible();
  // Reads answered from the device's copy while offline leave the time as it was.
  // The page asks again less and less often; moving its clock brings two reads on
  // now. A read starts only once the one before it has been taken in.
  let reads = 0;
  page.on("request", (request) => { if (new URL(request.url()).pathname === `/api/grocery-lists/${list.id}`) reads++; });
  await expect(async () => {
    await page.clock.runFor(1_000);
    expect(reads).toBeGreaterThanOrEqual(2);
  }).toPass({ intervals: [50], timeout: 5_000 });
  expect(await savedAt(page).getAttribute("datetime")).toBe(saved);
});

test.describe("with no service worker", () => {
  test.use({ serviceWorkers: "block" });

  test("a list's page shows the time its read reached the server", async ({ page }) => {
    const list = await (await page.request.post("/api/grocery-lists", { data: { name: "Corner shop" } })).json() as { id: number };
    await page.clock.install();
    await page.goto(`/groceries/${list.id}`);
    // Times are the page's, whose clock is moved through the wait below.
    const now = () => page.evaluate(() => Date.now());
    const before = await now();
    // The page waits up to five seconds for a service worker before reading.
    await page.clock.fastForward(5_000);
    await expect(page.getByText(/^Saved on this device \d{1,2}:\d{2}/)).toBeVisible();
    const saved = Date.parse(await savedAt(page).getAttribute("datetime") ?? "");
    expect(saved).toBeGreaterThanOrEqual(before);
    expect(saved).toBeLessThanOrEqual(await now());
  });

  for (const lateReply of ["a version one nanosecond older", "the same version with an older saved time"] as const) {
    test(`a server reply carrying ${lateReply} leaves the newer list and saved time in place`, async ({ page, request }) => {
      const list = await (await request.post("/api/grocery-lists", { data: { name: "Quick shop" } })).json() as { id: number };
      const path = `/api/grocery-lists/${list.id}`;
      const added = await request.post(`${path}/items`, { data: { text: "Apples" } });
      const unchecked = await added.json() as GroceryList;
      const checks = unchecked.items.map(({ id }) => ({ id, checked: true }));
      expect((await request.put(`${path}/checks`, { data: { checks } })).ok()).toBe(true);
      const checked = await (await request.get(path)).json() as GroceryList;
      const version = "2026-11-14T10:00:00.000000002Z";
      const firstSavedAt = "2026-11-14T11:00:00.000Z";
      let reads = 0;
      await page.route(`**${path}`, async (route) => {
        reads++;
        if (reads === 1) {
          await route.fulfill({ json: { ...checked, version }, headers: { "X-Ziva-Fetched-At": firstSavedAt } });
        } else if (reads === 2) {
          if (lateReply === "a version one nanosecond older") {
            await route.fulfill({ json: { ...unchecked, version: "2026-11-14T10:00:00.000000001Z" } });
          } else {
            await route.fulfill({ json: { ...checked, version }, headers: { "X-Ziva-Fetched-At": "2026-11-14T10:00:00.000Z" } });
          }
        } else {
          await route.abort();
        }
      });
      await page.clock.install();
      await page.goto(`/groceries/${list.id}`);
      await page.clock.fastForward(5_000);
      const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
      await expect(apples).toBeChecked();
      await expect(savedAt(page)).toHaveAttribute("datetime", firstSavedAt);

      // The following retry starts once the older answer has been handled.
      await expect(async () => {
        await page.clock.runFor(1_000);
        expect(reads).toBeGreaterThanOrEqual(3);
      }).toPass({ intervals: [50], timeout: 5_000 });
      await expect(apples).toBeChecked();
      await expect(savedAt(page)).toHaveAttribute("datetime", firstSavedAt);
    });
  }
});
