import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan } from "./plans";

type Item = { id: number; name: string; amount?: number; unit?: string };
async function serverItems(request: APIRequestContext, id: number): Promise<Item[]> {
  return (await (await request.get(`/api/grocery-lists/${id}`)).json()).items;
}
const fields = (items: Item[]) => items.map((item) => [item.name, item.amount, item.unit]);
async function listWith(request: APIRequestContext, name: string, text: string) {
  const created = await (await request.post("/api/grocery-lists", { data: { name } })).json();
  return await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text } })).json() as { id: number; items: Item[] };
}
async function rename(page: Page, from: string, to: string) {
  await page.getByRole("button", { name: from, exact: true }).click();
  const name = page.getByRole("textbox", { name: "Name", exact: true });
  await name.fill(to);
  await name.press("Enter");
}
async function advanceUntil(page: Page, check: () => Promise<unknown> | unknown) {
  await expect(async () => {
    await page.clock.runFor(1_000);
    await check();
  }).toPass({ intervals: [20], timeout: 15_000 });
}
const notSaved = (page: Page) => page.getByRole("img", { name: "Not saved" });

test("an item edited offline shows at once as not saved, survives a reload and is saved on reconnect, keeping a change made elsewhere to another field", async ({ page, context, request }) => {
  const list = await listWith(request, "Offline edit", "1l milk\nBread");
  const milk = list.items.find((item) => item.name === "milk") ?? { id: 0 };
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("checkbox", { name: "milk in the cart" })).toBeVisible();
  await page.evaluate(() => navigator.serviceWorker.ready);
  await context.setOffline(true);
  const strip = page.getByRole("status", { name: "Offline status" });
  await expect(strip).toBeVisible();
  await expect(page.getByText("needs the server. You can still", { exact: false })).toHaveCount(0);
  await rename(page, "milk", "oat milk");
  await expect(page.getByRole("button", { name: "oat milk", exact: true })).toBeVisible();
  await expect(notSaved(page)).toHaveCount(1);
  await expect(strip).toContainText("1 change waiting");
  await page.reload();
  await expect(page.getByRole("button", { name: "oat milk", exact: true })).toBeVisible();
  await expect(notSaved(page)).toHaveCount(1);
  // Meanwhile the amount changes on the Mac.
  expect((await request.post(`/api/grocery-lists/${list.id}/item-changes`, { data: { key: "mac-amount", itemId: milk.id, name: "milk", amount: 2, unit: "l" } })).ok()).toBe(true);
  await context.setOffline(false);
  await expect.poll(async () => fields(await serverItems(request, list.id))).toEqual([["oat milk", 2, "l"], ["Bread", undefined, undefined]]);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  await expect(notSaved(page)).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Edit amount for oat milk" })).toContainText("2");
});

test("an edit whose reply is lost is sent again and applied once", async ({ page, context, request }) => {
  const list = await listWith(request, "Lost edit", "milk\nBread");
  const milk = list.items.find((item) => item.name === "milk") ?? { id: 0 };
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("checkbox", { name: "milk in the cart" })).toBeVisible();
  let writes = 0;
  let applied = false;
  await context.route(`**/api/grocery-lists/${list.id}/item-changes`, async (route) => {
    writes++;
    if (writes > 1) { await route.continue(); return; }
    // The server applies the edit, but the device never hears back.
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    applied = true;
    await route.abort();
  });
  await rename(page, "milk", "oat milk");
  await expect.poll(() => applied).toBe(true);
  // A later rename on the Mac must not be undone when the device sends the edit again.
  expect((await request.post(`/api/grocery-lists/${list.id}/item-changes`, { data: { key: "mac-rename", itemId: milk.id, name: "soy milk" } })).ok()).toBe(true);
  await advanceUntil(page, () => expect(writes).toBeGreaterThan(1));
  await expect.poll(async () => fields(await serverItems(request, list.id))).toEqual([["soy milk", undefined, undefined], ["Bread", undefined, undefined]]);
  await advanceUntil(page, () => expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved", { timeout: 50 }));
  await expect(page.getByRole("button", { name: "soy milk", exact: true })).toBeVisible();
});

test("an edit the server refuses shows its reason and the server's value until dismissed", async ({ page, context, request }) => {
  const list = await listWith(request, "Refused edit", "200g flour");
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("button", { name: "Edit amount for flour" })).toContainText("200");
  await page.evaluate(() => navigator.serviceWorker.ready);
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  // Offline the flour's amount is cleared; meanwhile a plan needing flour is added on the Mac.
  await page.getByRole("button", { name: "Edit amount for flour" }).click();
  const amount = page.getByRole("textbox", { name: "Amount", exact: true });
  await amount.fill("");
  await amount.press("Enter");
  await expect(page.getByRole("button", { name: "Edit amount for flour" })).toHaveCount(0);
  await expect(notSaved(page)).toHaveCount(1);
  const recipe = await (await request.post("/api/recipes", { data: { name: "Bread", servings: 1, ingredients: [{ name: "flour", amount: 300, unit: "g" }] } })).json();
  const plan = await createPlan(request, "Baking");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: recipe.id, servings: 1 }] }] });
  expect((await request.post(`/api/grocery-lists/${list.id}/plan-items`, { data: { key: "mac-plan", items: [{ name: "flour", amount: 300, unit: "g", shares: [{ recipeName: "Bread", planName: "Baking", amount: 300 }] }] } })).ok()).toBe(true);
  expect(fields(await serverItems(request, list.id))).toEqual([["flour", 500, "g"]]);
  await context.setOffline(false);
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(sync).toHaveText("1 change not saved");
  await expect(page.getByText("Not saved: Use a name and an amount greater than zero; recipe items need an amount.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Edit amount for flour" })).toContainText("500");
  await expect(notSaved(page)).toHaveCount(0);
  await page.getByRole("button", { name: "Dismiss the change to flour that was not saved" }).click();
  await expect(page.getByText(/^Not saved:/)).toHaveCount(0);
  await expect(sync).toHaveText("Everything is saved");
  expect(fields(await serverItems(request, list.id))).toEqual([["flour", 500, "g"]]);
});

test("a rename offline that matches another item shows two rows until the server merges them", async ({ page, context, request }) => {
  const list = await listWith(request, "Merging", "Apples\nPears");
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("checkbox", { name: "Pears in the cart" })).toBeVisible();
  await page.evaluate(() => navigator.serviceWorker.ready);
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await rename(page, "Pears", "apples");
  const apples = page.getByRole("checkbox", { name: /^apples in the cart$/i });
  await expect(apples).toHaveCount(2);
  await context.setOffline(false);
  await expect.poll(async () => (await serverItems(request, list.id)).map((item) => item.name)).toEqual(["Apples"]);
  await expect(apples).toHaveCount(1);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
});
