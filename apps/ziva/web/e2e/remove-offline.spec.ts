import { expect, type APIRequestContext, type BrowserContext, type Page } from "@playwright/test";
import { test } from "./own-server";

async function listWith(request: APIRequestContext, text: string): Promise<number> {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Removals" } })).json() as { id: number };
  expect((await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text } })).ok()).toBe(true);
  return list.id;
}
async function serverNames(request: APIRequestContext, id: number) {
  return ((await (await request.get(`/api/grocery-lists/${id}`)).json()).items as { name: string }[]).map((item) => item.name).sort();
}
// A long left swipe removes the row.
async function swipeAway(page: Page, name: string) {
  const row = page.getByRole("checkbox", { name: `${name} in the cart` }).locator("..");
  const box = await row.boundingBox();
  if (!box) throw new Error(`missing ${name} row`);
  await page.mouse.move(box.x + box.width - 20, box.y + 25);
  await page.mouse.down();
  await page.mouse.move(box.x + 10, box.y + 25, { steps: 10 });
  await page.mouse.up();
}
async function removeFromEditor(page: Page, name: string) {
  await page.getByRole("button", { name, exact: true }).click();
  await page.getByRole("button", { name: "Remove", exact: true }).click();
}
// Records the grocery writes the page sends to the server for one list.
async function recordWrites(context: BrowserContext, id: number) {
  const writes: string[] = [];
  await context.route(`**/api/grocery-lists/${id}/**`, (route) => {
    const request = route.request();
    if (request.method() !== "GET") writes.push(`${request.method()} ${new URL(request.url()).pathname.split("/").slice(4, 5).join("/")}`);
    return route.continue();
  });
  return writes;
}
async function goOffline(page: Page, context: BrowserContext) {
  await page.evaluate(() => navigator.serviceWorker.ready);
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
}

test("an item removed offline stays gone across a reload and is removed on reconnect", async ({ page, context, request }) => {
  const id = await listWith(request, "Apples\nBread");
  await page.goto(`/groceries/${id}`);
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeVisible();
  await goOffline(page, context);
  await swipeAway(page, "Apples");
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toHaveCount(0);
  await expect(page.getByText("1 of 1 to buy")).toBeVisible();
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("1 change waiting");
  await expect(page.getByRole("button", { name: "Undo", exact: true })).toBeEnabled();
  await page.reload();
  await expect(page.getByRole("checkbox", { name: "Bread in the cart" })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toHaveCount(0);
  expect(await serverNames(request, id)).toEqual(["Apples", "Bread"]);
  await context.setOffline(false);
  await expect.poll(() => serverNames(request, id)).toEqual(["Bread"]);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toHaveCount(0);
});

test("Undo offline withdraws a waiting removal, so the server never sees it", async ({ page, context, request }) => {
  const id = await listWith(request, "Apples\nBread");
  const writes = await recordWrites(context, id);
  await page.goto(`/groceries/${id}`);
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeVisible();
  await goOffline(page, context);
  await swipeAway(page, "Apples");
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toHaveCount(0);
  await page.getByRole("button", { name: "Undo", exact: true }).click();
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeVisible();
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  // A check after the Undo shows the sync has reached the server.
  await page.getByRole("checkbox", { name: "Bread in the cart" }).click();
  await context.setOffline(false);
  await expect.poll(async () => ((await (await request.get(`/api/grocery-lists/${id}`)).json()).items as { name: string; checked: boolean }[]).find((item) => item.name === "Bread")?.checked).toBe(true);
  expect(writes).toEqual(["PUT checks"]);
  expect(await serverNames(request, id)).toEqual(["Apples", "Bread"]);
});

test("Undo withdraws a removal while replay is reading the grocery list", async ({ page, context, request }) => {
  const id = await listWith(request, "Apples\nBread");
  const writes = await recordWrites(context, id);
  await page.goto(`/groceries/${id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  await expect(apples).toBeVisible();

  let reads = 0;
  const read = Promise.withResolvers<undefined>();
  await context.route(`**/api/grocery-lists/${id}`, async (route) => {
    reads++;
    await read.promise;
    await route.continue();
  });
  try {
    await removeFromEditor(page, "Apples");
    await expect(apples).toHaveCount(0);
    await expect.poll(() => reads).toBeGreaterThan(0);
    await page.getByRole("button", { name: "Undo", exact: true }).click();
    await expect(apples).toBeVisible();
    await page.getByRole("checkbox", { name: "Bread in the cart" }).click();
    expect(writes).toEqual([]);
  } finally { read.resolve(undefined); }

  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  expect(writes).toEqual(["PUT checks"]);
  expect(await serverNames(request, id)).toEqual(["Apples", "Bread"]);
  await expect(apples).toBeVisible();
});

test("replay restores the recorded order of a folded check when its first check is replaced", async ({ page, context, request }) => {
  const id = await listWith(request, "Apples\nBread\nCheese");
  const path = `/api/grocery-lists/${id}`;
  const savedItems = async () => (await (await request.get(path)).json()).items as { name: string; id: number; checked: boolean }[];
  const ids = new Map((await savedItems()).map((item) => [item.name, item.id]));
  await page.goto(`/groceries/${id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  const cheese = page.getByRole("checkbox", { name: "Cheese in the cart" });
  await expect(apples).toBeVisible();
  await goOffline(page, context);
  await apples.click();
  await removeFromEditor(page, "Bread");
  await cheese.click();
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(sync).toHaveText("3 changes waiting");

  const readStarted = Promise.withResolvers<undefined>();
  const releaseRead = Promise.withResolvers<undefined>();
  const writes: unknown[] = [];
  const requests: string[] = [];
  await context.route(`**${path}**`, async (route) => {
    const sent = route.request();
    if (new URL(sent.url()).pathname === path && sent.method() === "GET") {
      readStarted.resolve(undefined);
      await releaseRead.promise;
    }
    if (sent.method() === "DELETE") writes.push({ removed: Number(new URL(sent.url()).pathname.split("/").at(-1)) });
    if (sent.method() === "PUT") {
      const { checks } = sent.postDataJSON() as { checks: { id: number; checked: boolean }[] };
      writes.push(checks.map(({ id, checked }) => ({ id, checked })));
    }
    requests.push(sent.method());
    await route.continue();
  });
  try {
    await context.setOffline(false);
    await readStarted.promise;
    await apples.click();
    await expect(apples).not.toBeChecked();
  } finally { releaseRead.resolve(undefined); }

  await expect(sync).toHaveText("Everything is saved", { timeout: 15_000 });
  expect(writes).toEqual([
    { removed: ids.get("Bread") },
    [{ id: ids.get("Cheese"), checked: true }],
    [{ id: ids.get("Apples"), checked: false }],
  ]);
  const firstCheck = requests.indexOf("PUT");
  expect(requests.slice(firstCheck + 1, requests.lastIndexOf("PUT"))).toContain("GET");
  expect((await savedItems()).map(({ name, checked }) => [name, checked])).toEqual([["Apples", false], ["Cheese", true]]);
  await expect(cheese).toBeChecked();
  await expect(page.getByRole("checkbox", { name: "Bread in the cart" })).toHaveCount(0);
});

test("Undo skips a later removal while an earlier write is held", async ({ page, context, request }) => {
  const id = await listWith(request, "Apples\nBread");
  const writes = await recordWrites(context, id);
  await page.goto(`/groceries/${id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  const bread = page.getByRole("checkbox", { name: "Bread in the cart" });
  await expect(apples).toBeVisible();
  await goOffline(page, context);
  await bread.click();
  await expect(bread).toBeChecked();
  await removeFromEditor(page, "Apples");
  await expect(apples).toHaveCount(0);
  await page.getByRole("textbox", { name: "Quick add" }).fill("Carrots");
  await page.getByRole("button", { name: "Add", exact: true }).click();

  let checks = 0;
  const write = Promise.withResolvers<undefined>();
  await context.route(`**/api/grocery-lists/${id}/checks`, async (route) => {
    checks++;
    await write.promise;
    await route.fallback();
  });
  const sync = page.getByRole("status", { name: "Sync status" });
  try {
    await expect(sync).toHaveText("3 changes waiting");
    await context.setOffline(false);
    await expect.poll(() => checks).toBe(1);
    await page.getByRole("button", { name: "Undo", exact: true }).click();
    await expect(apples).toBeVisible();
    await expect(sync).toHaveText("2 changes waiting");
    expect(writes).toEqual([]);
  } finally { write.resolve(undefined); }

  await expect(sync).toHaveText("Everything is saved");
  expect(writes).toEqual(["PUT checks", "POST items"]);
  expect(await serverNames(request, id)).toEqual(["Apples", "Bread", "Carrots"]);
  await expect(apples).toBeVisible();
  await expect(bread).toBeChecked();
  await expect(page.getByRole("checkbox", { name: "Carrots in the cart" })).toBeVisible();
});

test("Undo after dispatch restores the item immediately and survives a lost reply and reload", async ({ page, context, request }) => {
  const id = await listWith(request, "Apples\nBread");
  await page.goto(`/groceries/${id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(apples).toBeVisible();

  const removalKeys: (string | null)[] = [];
  const undos: { removal: string; key: string }[] = [];
  const reply = Promise.withResolvers<undefined>();
  await context.route(`**/api/grocery-lists/${id}/items/*`, async (route) => {
    removalKeys.push(new URL(route.request().url()).searchParams.get("key"));
    if (removalKeys.length > 1) { await route.continue(); return; }
    // Apply the removal on the server, but hold its reply until the device goes offline.
    expect((await route.fetch()).ok()).toBe(true);
    await reply.promise;
    await route.abort();
  });
  await context.route(`**/api/grocery-lists/${id}/undo`, async (route) => {
    undos.push(route.request().postDataJSON());
    await route.continue();
  });
  try {
    await removeFromEditor(page, "Apples");
    await expect(apples).toHaveCount(0);
    await expect.poll(() => serverNames(request, id)).toEqual(["Bread"]);
    await page.getByRole("button", { name: "Undo", exact: true }).click();
    await expect(apples).toBeVisible();
    await expect(sync).toHaveText("2 changes waiting");
    expect(undos).toEqual([]);
    await goOffline(page, context);
  } finally { reply.resolve(undefined); }

  await page.reload();
  await expect(apples).toBeVisible();
  await expect(sync).toHaveText("2 changes waiting");
  expect(await serverNames(request, id)).toEqual(["Bread"]);
  await context.setOffline(false);
  await expect(sync).toHaveText("Everything is saved");
  expect(removalKeys).toEqual([expect.any(String), removalKeys[0]]);
  expect(undos).toEqual([{ removal: removalKeys[0], key: expect.any(String) }]);
  expect(await serverNames(request, id)).toEqual(["Apples", "Bread"]);
  await expect(apples).toBeVisible();
});

test("Undo after the removal was sent restores the item through the server's undo", async ({ page, request }) => {
  const id = await listWith(request, "Apples\nBread");
  await page.goto(`/groceries/${id}`);
  await page.getByRole("checkbox", { name: "Apples in the cart" }).click();
  await expect.poll(async () => ((await (await request.get(`/api/grocery-lists/${id}`)).json()).items as { checked: boolean }[]).filter((item) => item.checked).length).toBe(1);
  await swipeAway(page, "Apples");
  await expect.poll(() => serverNames(request, id)).toEqual(["Bread"]);
  await page.getByRole("button", { name: "Undo", exact: true }).click();
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeChecked();
  await expect.poll(() => serverNames(request, id)).toEqual(["Apples", "Bread"]);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  await page.reload();
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeChecked();
});

test("Undo offline of a removal already sent shows the item at once and undoes it on reconnect", async ({ page, context, request }) => {
  const id = await listWith(request, "Apples\nBread");
  await page.goto(`/groceries/${id}`);
  await swipeAway(page, "Apples");
  await expect.poll(() => serverNames(request, id)).toEqual(["Bread"]);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  await goOffline(page, context);
  await page.getByRole("button", { name: "Undo", exact: true }).click();
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeVisible();
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("1 change waiting");
  await context.setOffline(false);
  await expect.poll(() => serverNames(request, id)).toEqual(["Apples", "Bread"]);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
});
