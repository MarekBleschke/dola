import { expect, type APIRequestContext, type BrowserContext, type Page } from "@playwright/test";
import { test } from "./own-server";

// Every kind of waiting change can be refused by the server (ADR 0006). A
// refused change shows with the server's reason until it is dismissed, is
// never sent again and doesn't hold up the changes after it.

const reason = "The server refused this change.";
// The server refuses the requests that match, as it refuses a change it can't
// apply (a 422), and counts them.
async function refuse(context: BrowserContext, url: string, method: string) {
  const refused: string[] = [];
  await context.route(url, (route) => {
    if (route.request().method() !== method) return route.fallback();
    refused.push(method);
    return route.fulfill({ status: 422, contentType: "application/problem+json", body: JSON.stringify({ status: 422, detail: reason }) });
  });
  return refused;
}
async function listWith(request: APIRequestContext, name: string, text: string): Promise<number> {
  const list = await (await request.post("/api/grocery-lists", { data: { name } })).json() as { id: number };
  expect((await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text } })).ok()).toBe(true);
  return list.id;
}
async function serverList(request: APIRequestContext, id: number) {
  const list = await (await request.get(`/api/grocery-lists/${id}`)).json() as { name: string; items: { name: string; checked: boolean }[] };
  return { name: list.name, items: list.items.map((item) => [item.name, item.checked]).sort() };
}
async function openOnline(page: Page, path: string) {
  await page.goto(path);
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
}
async function goOffline(page: Page, context: BrowserContext) {
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
}
async function swipeAway(page: Page, name: string) {
  const row = page.getByRole("checkbox", { name: `${name} in the cart` }).locator("..");
  const box = await row.boundingBox();
  if (!box) throw new Error(`missing ${name} row`);
  await page.mouse.move(box.x + box.width - 20, box.y + 25);
  await page.mouse.down();
  await page.mouse.move(box.x + 10, box.y + 25, { steps: 10 });
  await page.mouse.up();
}
async function renameList(page: Page, name: string) {
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Rename", exact: true }).click();
  const sheet = page.getByRole("dialog", { name: "Rename list" });
  await sheet.getByRole("textbox", { name: "List name" }).fill(name);
  await sheet.getByRole("button", { name: "Save name" }).click();
}

test("refused checks, removals and renames show with the reason and the server's values until dismissed, and hold up nothing", async ({ page, context, request }) => {
  const id = await listWith(request, "Weekend", "Apples\nBread");
  await openOnline(page, `/groceries/${id}`);
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeVisible();
  await goOffline(page, context);
  await swipeAway(page, "Bread");
  await expect(page.getByRole("checkbox", { name: "Bread in the cart" })).toHaveCount(0);
  await page.getByRole("checkbox", { name: "Apples in the cart" }).click();
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeChecked();
  await renameList(page, "Trip");
  await expect(page.getByRole("heading", { name: "Trip" })).toBeVisible();
  // A change made after the refused ones still reaches the server.
  await page.getByRole("textbox", { name: "Quick add" }).fill("Cheese");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(sync).toHaveText("4 changes waiting");
  const checks = await refuse(context, `**/api/grocery-lists/${id}/checks`, "PUT");
  const removals = await refuse(context, `**/api/grocery-lists/${id}/items/*`, "DELETE");
  const renames = await refuse(context, `**/api/grocery-lists/${id}`, "PATCH");
  await context.setOffline(false);
  await expect(sync).toHaveText("3 changes not saved", { timeout: 15000 });
  expect(await serverList(request, id)).toEqual({ name: "Weekend", items: [["Apples", false], ["Bread", false], ["Cheese", false]] });
  // Each shows the server's value with the reason: Apples unchecked, Bread back, the old name.
  await expect(page.getByRole("heading", { name: "Weekend" })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).not.toBeChecked();
  await expect(page.getByRole("checkbox", { name: "Bread in the cart" })).toBeVisible();
  await expect(page.getByRole("listitem").filter({ hasText: /Not saved:/ })).toHaveText([/Apples.*Not saved: The server refused this change\./, /Bread.*Not saved: The server refused this change\./]);
  const onList = page.getByRole("list", { name: "Changes not saved" });
  await expect(onList).toHaveText(`Renaming the list to Trip was not saved: ${reason}`);
  // A reload keeps the refusals and sends none of them again.
  await page.reload();
  await expect(sync).toHaveText("3 changes not saved");
  await expect(onList).toContainText("Renaming the list to Trip");
  expect([checks.length, removals.length, renames.length]).toEqual([1, 1, 1]);
  await page.getByRole("button", { name: "Dismiss the change to Apples that was not saved" }).click();
  await page.getByRole("button", { name: "Dismiss the change to Bread that was not saved" }).click();
  await onList.getByRole("button", { name: "Dismiss: Renaming the list to Trip" }).click();
  await expect(sync).toHaveText("Everything is saved");
  await expect(page.getByText(/not saved/)).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Weekend" })).toBeVisible();
});

test("a refused delete shows the list again, with the reason, until dismissed", async ({ page, context, request }) => {
  const id = await listWith(request, "Corner shop", "Apples");
  await openOnline(page, `/groceries/${id}`);
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeVisible();
  await goOffline(page, context);
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Delete list" }).click();
  await page.getByRole("dialog", { name: "Delete list?" }).getByRole("button", { name: "Confirm delete" }).click();
  await expect(page.getByRole("link", { name: /Corner shop/ })).toHaveCount(0);
  await refuse(context, `**/api/grocery-lists/${id}*`, "DELETE");
  await context.setOffline(false);
  await expect(page.getByRole("link", { name: /Corner shop/ })).toBeVisible({ timeout: 15000 });
  await page.getByRole("link", { name: /Corner shop/ }).click();
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("1 change not saved");
  await expect(page.getByRole("list", { name: "Changes not saved" })).toContainText(`Deleting the list was not saved: ${reason}`);
  await page.getByRole("button", { name: "Dismiss: Deleting the list" }).click();
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  expect((await request.get(`/api/grocery-lists/${id}`)).ok()).toBe(true);
});

test("a list whose creation was refused stays on the device with its changes and the reason, and dismissing forgets it", async ({ page, context, request }) => {
  await openOnline(page, "/groceries");
  await goOffline(page, context);
  await page.getByRole("button", { name: "New list", exact: true }).click();
  await page.getByRole("button", { name: "Empty list", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Groceries", exact: true })).toBeVisible();
  await page.getByRole("textbox", { name: "Quick add" }).fill("Eggs");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  const creations = await refuse(context, "**/api/grocery-lists", "POST");
  await context.setOffline(false);
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(sync).toHaveText("1 change waiting · 1 change not saved", { timeout: 15000 });
  await expect(page.getByRole("list", { name: "Changes not saved" })).toContainText(`Creating the list was not saved: ${reason}`);
  await expect(page.getByRole("checkbox", { name: "Eggs in the cart" })).toBeVisible();
  // Its changes are kept, not discarded as for a list deleted elsewhere, and
  // the creation isn't sent again, also after a reload.
  await page.reload();
  await expect(page.getByRole("checkbox", { name: "Eggs in the cart" })).toBeVisible();
  await expect(sync).toHaveText("1 change waiting · 1 change not saved");
  expect(creations).toHaveLength(1);
  await page.getByRole("button", { name: "Dismiss: Creating the list" }).click();
  await expect(page).toHaveURL(/\/groceries$/);
  await expect(page.getByRole("region", { name: "Saved grocery lists" }).getByRole("link")).toHaveCount(0);
  expect(await (await request.get("/api/grocery-lists")).json()).toEqual([]);
});
