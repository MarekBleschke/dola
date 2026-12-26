import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

type Item = { id: number; name: string; amount?: number };
async function serverItems(request: APIRequestContext, id: number): Promise<Item[]> {
  return (await (await request.get(`/api/grocery-lists/${id}`)).json()).items;
}
const shownOrder = (page: Page) => page.getByRole("list", { name: "Grocery items" }).getByRole("listitem").evaluateAll(rows => rows.map(row =>
  row.querySelector("[role=checkbox]")?.getAttribute("aria-label")?.replace(/ in the cart$/, "")
  ?? row.querySelector("[aria-pressed]")?.getAttribute("aria-label")?.replace(/^Select /, "")));

// Lifts a row by its handle with the keyboard, moves it down through the given places
// one at a time (each step announced before the next) and drops
// it. Right after the lift the sensor can ignore an arrow, so an unanswered
// arrow is pressed again.
async function moveDown(page: Page, name: string, places: number[]) {
  await page.getByRole("button", { name: `Reorder ${name}` }).focus();
  await page.keyboard.press("Space");
  for (const place of places) {
    await expect(async () => {
      await page.keyboard.press("ArrowDown");
      await expect(page.getByText(new RegExp(`place ${place} of`))).toBeAttached({ timeout: 1000 });
    }).toPass({ timeout: 10_000 });
  }
  await page.keyboard.press("Space");
}

test("an item quick added offline is edited as typed, dragged and moved with saved items, and the server gets it with that text in that place", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Market" } })).json() as { id: number };
  expect((await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "apples\nbread\ncheese" } })).ok()).toBeTruthy();
  await page.goto(`/groceries/${list.id}`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await page.getByRole("tab", { name: "Custom" }).click();
  await expect.poll(() => shownOrder(page)).toEqual(["apples", "bread", "cheese"]);

  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await page.getByRole("textbox", { name: "Quick add" }).fill("2 fig");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  // It sits at the top of the Custom order like any new item, not saved yet.
  await expect.poll(() => shownOrder(page)).toEqual(["2 fig", "apples", "bread", "cheese"]);
  await expect(page.getByRole("listitem").filter({ hasText: "2 fig" }).getByRole("img", { name: "Not saved" })).toBeVisible();

  // It opens as one field holding what was typed.
  await page.getByRole("button", { name: "2 fig", exact: true }).click();
  await expect(page.getByRole("textbox", { name: "Amount" })).toHaveCount(0);
  await page.getByRole("textbox", { name: "Item" }).fill("3 figs");
  await page.getByRole("button", { name: "Done" }).click();
  await expect.poll(() => shownOrder(page)).toEqual(["3 figs", "apples", "bread", "cheese"]);

  // Dragged down below bread.
  await moveDown(page, "3 figs", [2, 3]);
  await expect.poll(() => shownOrder(page)).toEqual(["apples", "bread", "3 figs", "cheese"]);
  // Selected with apples and sent to the bottom together.
  await page.getByRole("button", { name: "Select items" }).click();
  await page.getByRole("button", { name: "Select 3 figs" }).click();
  await page.getByRole("button", { name: "Select apples" }).click();
  await page.getByRole("toolbar", { name: "Selection" }).getByRole("button", { name: "Bottom" }).click();
  await expect.poll(() => shownOrder(page)).toEqual(["bread", "cheese", "apples", "3 figs"]);
  await page.getByRole("button", { name: "Done", exact: true }).click();
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(sync).toHaveText("3 changes waiting");

  await page.reload();
  await page.getByRole("tab", { name: "Custom" }).click();
  await expect.poll(() => shownOrder(page)).toEqual(["bread", "cheese", "apples", "3 figs"]);
  await context.setOffline(false);
  await expect(sync).toHaveText("Everything is saved", { timeout: 15_000 });
  expect((await serverItems(request, list.id)).map(item => [item.name, item.amount])).toEqual([["bread", undefined], ["cheese", undefined], ["apples", undefined], ["figs", 3]]);
  await expect.poll(() => shownOrder(page)).toEqual(["bread", "cheese", "apples", "figs"]);
  await expect(page.getByRole("img", { name: "Not saved" })).toHaveCount(0);
});

test("replay sends a retyped waiting add, skips one withdrawn before dispatch, and keeps eligible changes", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Waiting adds" } })).json() as { id: number };
  expect((await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "bread" } })).ok()).toBeTruthy();
  await page.goto(`/groceries/${list.id}`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  // The list must have loaded before going offline, or there's nothing to add to.
  await expect(page.getByRole("checkbox", { name: "bread in the cart" })).toBeVisible();
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await page.getByRole("textbox", { name: "Quick add" }).fill("1 apple");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await page.getByRole("textbox", { name: "Quick add" }).fill("2 pear");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await page.getByRole("checkbox", { name: "bread in the cart" }).click();
  await expect(page.getByRole("button", { name: "1 apple", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "2 pear", exact: true })).toBeVisible();

  const writes: { path: string; body: unknown }[] = [];
  let releaseRead!: () => void;
  let markReadStarted!: () => void;
  const readGate = new Promise<void>(resolve => { releaseRead = resolve; });
  const readStarted = new Promise<void>(resolve => { markReadStarted = resolve; });
  await context.route(`**/api/grocery-lists/${list.id}`, async route => {
    markReadStarted();
    await readGate;
    await route.continue();
  });
  await context.route(`**/api/grocery-lists/${list.id}/**`, async route => {
    const request = route.request();
    if (request.method() !== "GET") writes.push({ path: new URL(request.url()).pathname, body: request.postDataJSON() });
    await route.continue();
  });
  try {
    await context.setOffline(false);
    await readStarted;
    await page.getByRole("button", { name: "1 apple", exact: true }).click();
    await page.getByRole("textbox", { name: "Item" }).fill("3 apples");
    await page.getByRole("button", { name: "Done" }).click();
    await page.getByRole("button", { name: "2 pear", exact: true }).click();
    await page.getByRole("button", { name: "Remove", exact: true }).click();
  } finally {
    releaseRead();
  }

  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  expect(writes.filter(write => write.path.endsWith("/items"))).toHaveLength(1);
  expect(writes.find(write => write.path.endsWith("/items"))?.body).toMatchObject({ text: "3 apples" });
  expect(writes.some(write => JSON.stringify(write.body).includes("pear"))).toBe(false);
  expect(writes.some(write => write.path.endsWith("/checks"))).toBe(true);
  expect((await serverItems(request, list.id)).map(item => item.name).sort()).toEqual(["apples", "bread"]);
  await expect(page.getByRole("button", { name: "apples", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "pear", exact: true })).toHaveCount(0);
});

test("edits and moves made during a waiting add survive its acknowledgement and use the saved item id", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Add in flight" } })).json() as { id: number };
  expect((await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "bread\ncheese" } })).ok()).toBeTruthy();
  await page.goto(`/groceries/${list.id}`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  // The list must have loaded before going offline, or there's nothing to add to.
  await expect(page.getByRole("checkbox", { name: "bread in the cart" })).toBeVisible();
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await page.getByRole("textbox", { name: "Quick add" }).fill("1 fig");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await expect(page.getByRole("button", { name: "1 fig", exact: true })).toBeVisible();

  let releaseWrite!: () => void;
  let markWriteReached!: () => void;
  const writeGate = new Promise<void>(resolve => { releaseWrite = resolve; });
  const writeReached = new Promise<void>(resolve => { markWriteReached = resolve; });
  const bodies: { path: string; body: unknown }[] = [];
  await context.route(`**/api/grocery-lists/${list.id}/**`, async route => {
    const request = route.request();
    if (request.method() !== "GET") bodies.push({ path: new URL(request.url()).pathname, body: request.postDataJSON() });
    if (request.method() === "POST" && new URL(request.url()).pathname.endsWith("/items")) {
      const response = await route.fetch();
      markWriteReached();
      await writeGate;
      await route.fulfill({ response });
    } else await route.continue();
  });
  await context.setOffline(false);
  await writeReached;
  try {
    await page.getByRole("button", { name: "1 fig", exact: true }).click();
    await page.getByRole("textbox", { name: "Item" }).fill("2 figs");
    await page.getByRole("button", { name: "Done" }).click();
    await page.getByRole("button", { name: "Select items" }).click();
    await page.getByRole("button", { name: "Select 2 figs" }).click();
    await page.getByRole("toolbar", { name: "Selection" }).getByRole("button", { name: "Bottom" }).click();
    await expect.poll(() => shownOrder(page)).toEqual(["bread", "cheese", "2 figs"]);
  } finally {
    releaseWrite();
  }

  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  await expect.poll(async () => (await serverItems(request, list.id)).map(item => [item.name, item.amount])).toEqual([["bread", undefined], ["cheese", undefined], ["figs", 2]]);
  const figs = (await serverItems(request, list.id)).find(item => item.name === "figs");
  expect(figs).toBeDefined();
  const edit = bodies.find(entry => entry.path.endsWith("/item-changes"));
  expect(edit?.body).toMatchObject({ itemId: figs?.id, text: "2 figs" });
  const move = bodies.find(entry => entry.path.endsWith("/moves"));
  expect(move?.body).toMatchObject({ items: [{ id: figs?.id }] });
  await expect.poll(() => shownOrder(page)).toEqual(["bread", "cheese", "figs"]);
  await expect(page.getByRole("img", { name: "Not saved" })).toHaveCount(0);
});
