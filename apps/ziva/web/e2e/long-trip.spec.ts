import { expect } from "@playwright/test";
import { test } from "./own-server";
import { createPlan } from "./plans";

const day = 24 * 60 * 60 * 1000;

test("after a new build and more than a week offline, an unopened list still shows the date it was saved", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Trip shop" } })).json() as { id: number };
  await page.clock.install();
  await page.goto("/");
  await page.evaluate(() => navigator.serviceWorker.ready);
  // The app shell reads every list, so its copy carries the time it was saved.
  await page.reload();
  await expect(page).toHaveURL(/\/intake$/);
  await expect(page.getByRole("navigation", { name: "Sections" })).toBeVisible();
  await expect.poll(() => page.evaluate(async (url) => (await caches.match(url))?.headers.get("X-Ziva-Fetched-At") ?? null, `/api/grocery-lists/${list.id}`)).not.toBeNull();
  const savedAt = await page.evaluate(async (url) => (await caches.match(url))?.headers.get("X-Ziva-Fetched-At") ?? "", `/api/grocery-lists/${list.id}`);

  await context.setOffline(true);
  // Give the device's persisted copy time to save, then make the worker unable
  // to answer the detail. Simulate starting a different build on the trip.
  await page.clock.runFor(1_000);
  await page.evaluate(async (url) => (await caches.open("ziva-grocery-lists-v1")).delete(url), `/api/grocery-lists/${list.id}`);
  await page.addInitScript(() => {
    const key = "ziva-query-cache-v1";
    const stored = localStorage.getItem(key);
    if (stored) localStorage.setItem(key, JSON.stringify({ ...JSON.parse(stored), buster: "trip-start-build" }));
  });
  await page.clock.setSystemTime(Date.now() + 10 * day);
  await page.reload();
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" }).click();
  await page.getByRole("link", { name: /Trip shop/ }).click();
  await expect(page.getByRole("heading", { name: "Trip shop" })).toBeVisible();
  // A time from an earlier day shows its date too.
  const shown = page.getByText(/^Saved on this device/).locator("time");
  await expect(shown).toHaveAttribute("datetime", savedAt);
  await expect(shown).toContainText(await page.evaluate((at) => new Date(at).toLocaleString(undefined, { day: "numeric", month: "short" }), savedAt));
});

test("opening the app online makes every plan's view readable offline, without opening it", async ({ page, context, request }) => {
  const plans = [await createPlan(request, "Trip week"), await createPlan(request, "Home week")];
  const opened: string[] = [];
  page.on("request", (request) => { if (request.isNavigationRequest()) opened.push(new URL(request.url()).pathname); });
  await page.goto("/");
  await expect(page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" })).toBeVisible();
  for (const plan of plans) {
    await expect.poll(() => page.evaluate(async (url) => !!(await caches.match(url)), `/api/plans/${plan.id}/view`)).toBe(true);
  }

  await context.setOffline(true);
  for (const plan of plans) {
    await page.goto(`/plans/${plan.id}/guide`);
    await expect(page.getByRole("heading", { name: "Prep guide" })).toBeVisible();
    await expect(page.getByText(plan.name, { exact: true })).toBeVisible();
  }
  expect(opened.filter((path) => path.startsWith("/plans"))).toEqual(plans.map((plan) => `/plans/${plan.id}/guide`));
});
