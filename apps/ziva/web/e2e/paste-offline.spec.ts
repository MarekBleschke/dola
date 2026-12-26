import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

type Item = { name: string; amount?: number; unit?: string; checked: boolean; shares: unknown[] };
async function serverItems(request: APIRequestContext, id: number): Promise<Item[]> {
  return (await (await request.get(`/api/grocery-lists/${id}`)).json()).items;
}
// Moves the installed clock on a second at a time until the check passes, so a
// test waits for the device's next ask without waiting the interval out.
async function advanceUntil(page: Page, check: () => Promise<unknown>) {
  await expect(async () => {
    await page.clock.runFor(1_000);
    await check();
  }).toPass({ intervals: [20], timeout: 20_000 });
}
const settled = { timeout: 50 };

test("a list pasted offline waits on the device line by line across a reload, then each line is added by hand once", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Pasted shop" } })).json() as { id: number };
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await expect(page.getByText("Your list is empty.")).toBeVisible();
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();

  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Paste a list" }).click();
  const sheet = page.getByRole("dialog", { name: "Paste a list" });
  await sheet.getByRole("textbox", { name: "List text" }).fill("- 500ml milk\n1. eggs\n\n[ ] dish soap");
  await sheet.getByRole("button", { name: "Preview" }).click();
  // Offline the sheet shows the lines as typed, with their list markers removed.
  await expect(sheet.getByRole("list", { name: "Items to add" }).getByRole("listitem")).toHaveText(["500ml milk", "eggs", "dish soap"]);
  await sheet.getByRole("button", { name: "Add 3 items" }).click();
  await expect(sheet).toHaveCount(0);

  const sync = page.getByRole("status", { name: "Sync status" });
  // Each line is an item as typed, not saved yet, sorted A–Z among the rest.
  const waiting = page.getByRole("listitem").filter({ has: page.getByRole("img", { name: "Not saved" }) });
  await expect(waiting).toHaveText([/^500ml milk/, /^dish soap/, /^eggs/]);
  await expect(sync).toHaveText("3 changes waiting");
  await page.reload();
  await expect(waiting).toHaveText([/^500ml milk/, /^dish soap/, /^eggs/]);
  await expect(sync).toHaveText("3 changes waiting");

  // The first add reaches the server but its reply is lost, so it is sent again.
  let adds = 0;
  await context.route(`**/api/grocery-lists/${list.id}/items`, async (route) => {
    adds++;
    if (adds > 1) { await route.continue(); return; }
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    await route.abort();
  });
  await context.setOffline(false);
  await advanceUntil(page, async () => {
    await expect(sync).toHaveText("Everything is saved", settled);
  });
  expect(adds).toBe(4);
  expect((await serverItems(request, list.id)).map((item) => [item.name, item.amount, item.unit, item.shares]).sort()).toEqual([
    ["dish soap", undefined, undefined, []],
    ["eggs", undefined, undefined, []],
    ["milk", 500, "ml", []],
  ]);
  await expect(waiting).toHaveCount(0);
  await expect(page.getByText("3 of 3 to buy")).toBeVisible();
});

test("pasting more than 50 lines is refused offline with the same reason as online", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Long paste" } })).json() as { id: number };
  const text = Array.from({ length: 51 }, (_, index) => `item ${index + 1}`).join("\n");
  const reason = "At most 50 grocery items can be added at once.";
  await page.goto(`/groceries/${list.id}`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  const sheet = page.getByRole("dialog", { name: "Paste a list" });
  const pasteList = async () => {
    await page.getByRole("button", { name: "List actions" }).click();
    await page.getByRole("button", { name: "Paste a list" }).click();
    await sheet.getByRole("textbox", { name: "List text" }).fill(text);
    await sheet.getByRole("button", { name: "Preview" }).click();
  };
  await pasteList();
  await expect(sheet.getByRole("alert")).toHaveText(reason);
  await sheet.getByRole("button", { name: "Cancel" }).click();

  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await pasteList();
  await expect(sheet.getByRole("alert")).toHaveText(reason);
  await expect(sheet.getByRole("list", { name: "Items to add" })).toHaveCount(0);
  await sheet.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
});
