import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

type Item = { id: number; name: string };
async function serverItems(request: APIRequestContext, id: number): Promise<Item[]> {
  return (await (await request.get(`/api/grocery-lists/${id}`)).json()).items;
}
const serverOrder = async (request: APIRequestContext, id: number) => (await serverItems(request, id)).map(item => item.name);
const shownOrder = (page: Page) => page.getByRole("list", { name: "Grocery items" }).getByRole("listitem").evaluateAll(rows => rows.map(row =>
  row.querySelector("[role=checkbox]")?.getAttribute("aria-label")?.replace(/ in the cart$/, "")
  ?? row.querySelector("[aria-pressed]")?.getAttribute("aria-label")?.replace(/^Select /, "")));
const toolbar = (page: Page) => page.getByRole("toolbar", { name: "Selection" });

// Lifts a row by its handle with the keyboard, moves it up over `steps` rows
// one at a time (each step announced before the next) and drops it. Right
// after the lift, while the page is still settling, the sensor can ignore an
// arrow, so an unanswered arrow is pressed again; an ignored arrow moves nothing.
async function moveUp(page: Page, name: string, places: number[]) {
  await page.getByRole("button", { name: `Reorder ${name}` }).focus();
  await page.keyboard.press("Space");
  for (const place of places) {
    await expect(async () => {
      await page.keyboard.press("ArrowUp");
      await expect(page.getByText(new RegExp(`place ${place} of`))).toBeAttached({ timeout: 1000 });
    }).toPass({ timeout: 10_000 });
  }
  await page.keyboard.press("Space");
}

test("rows and a selection moved offline land where the device put them, and an item added elsewhere keeps its place", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Route through the shop" } })).json() as { id: number };
  expect((await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "apples\nbread\ncheese\ndates\neggs" } })).ok()).toBeTruthy();
  await page.goto(`/groceries/${list.id}`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await page.getByRole("tab", { name: "Custom" }).click();
  await expect.poll(() => shownOrder(page)).toEqual(["apples", "bread", "cheese", "dates", "eggs"]);

  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await expect(page.getByText("Reordering needs the server.")).toHaveCount(0);
  // Eggs is dragged up to just after bread.
  await moveUp(page, "eggs", [4, 3]);
  await expect.poll(() => shownOrder(page)).toEqual(["apples", "bread", "eggs", "cheese", "dates"]);
  // Apples and dates are picked and sent to the bottom together.
  await page.getByRole("button", { name: "Select items", exact: true }).click();
  await page.getByRole("button", { name: "Select apples" }).click();
  await page.getByRole("button", { name: "Select dates" }).click();
  await toolbar(page).getByRole("button", { name: "Bottom" }).click();
  await expect.poll(() => shownOrder(page)).toEqual(["bread", "eggs", "cheese", "apples", "dates"]);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("2 changes waiting");

  // The moves are kept on the device.
  await page.reload();
  await page.getByRole("tab", { name: "Custom" }).click();
  await expect.poll(() => shownOrder(page)).toEqual(["bread", "eggs", "cheese", "apples", "dates"]);
  expect(await serverOrder(request, list.id)).toEqual(["apples", "bread", "cheese", "dates", "eggs"]);

  // Meanwhile figs is added on the Mac, at the top.
  expect((await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "figs" } })).ok()).toBeTruthy();
  await context.setOffline(false);
  await expect.poll(() => serverOrder(request, list.id)).toEqual(["figs", "bread", "eggs", "cheese", "apples", "dates"]);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  await expect.poll(() => shownOrder(page)).toEqual(["figs", "bread", "eggs", "cheese", "apples", "dates"]);
});

test("a move whose reply was lost is applied once", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Weak signal" } })).json() as { id: number };
  expect((await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "apples\nbread\ncheese" } })).ok()).toBeTruthy();
  const originalIds = (await serverItems(request, list.id)).map(item => item.id);
  let lost = false;
  await context.route(`**/api/grocery-lists/${list.id}/moves`, async route => {
    if (lost) return route.continue();
    lost = true;
    await route.fetch();
    // Moved elsewhere after the server applied the device's move: sending it again must not undo this.
    expect((await request.post(`/api/grocery-lists/${list.id}/moves`, { data: { key: "elsewhere", ids: originalIds, place: "top" } })).ok()).toBeTruthy();
    await route.abort();
  });
  await page.goto(`/groceries/${list.id}`);
  await page.getByRole("tab", { name: "Custom" }).click();
  await expect.poll(() => shownOrder(page)).toEqual(["apples", "bread", "cheese"]);
  await moveUp(page, "cheese", [2, 1]);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved", { timeout: 20_000 });
  expect(lost).toBe(true);
  expect(await serverOrder(request, list.id)).toEqual(["apples", "bread", "cheese"]);
});
