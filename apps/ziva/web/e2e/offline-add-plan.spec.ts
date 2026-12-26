import { expect, type APIRequestContext } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan } from "./plans";

async function planWith(request: APIRequestContext, name: string, recipe: { name: string; ingredients: { name: string; amount: number; unit: string }[] }) {
  const saved = await (await request.post("/api/recipes", { data: { name: recipe.name, servings: 1, ingredients: recipe.ingredients } })).json() as { id: number };
  const plan = await createPlan(request, name);
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: saved.id, servings: 1 }] }] });
  return { plan, recipeId: saved.id };
}

type Item = { name: string; amount?: number; unit?: string; checked: boolean; shares: { recipeName: string; planName: string; amount: number }[] };
async function serverItems(request: APIRequestContext, id: number): Promise<Item[]> {
  return (await (await request.get(`/api/grocery-lists/${id}`)).json()).items;
}

test("a plan added offline lands on the server as the device showed it, even after the plan changed", async ({ page, context, request }) => {
  const { plan, recipeId } = await planWith(request, "Trip plan", { name: "Porridge", ingredients: [{ name: "Milk", amount: 300, unit: "ml" }, { name: "Oats", amount: 80, unit: "g" }] });
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Trip shop" } })).json() as { id: number };
  await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "200ml milk" } });
  const [milkItem] = await serverItems(request, list.id) as (Item & { id: number })[];
  await request.put(`/api/grocery-lists/${list.id}/checks`, { data: { checks: [{ id: milkItem?.id, checked: true }] } });
  // Loading the grocery lists saves every plan's view on the device.
  await page.goto("/groceries");
  await expect.poll(() => page.evaluate(async (url) => !!(await caches.match(url)), `/api/plans/${plan.id}/view`)).toBe(true);
  await page.getByRole("link", { name: /Trip shop/ }).click();
  const milk = page.getByRole("checkbox", { name: "milk in the cart", exact: true });
  await expect(milk).toBeChecked();

  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Add a plan", exact: true }).click();
  await page.getByRole("dialog", { name: "Add a plan" }).getByRole("button", { name: /Trip plan/ }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  // Merged with the milk already there, which goes back to the items to buy.
  const items = page.getByRole("list", { name: "Grocery items" });
  await expect(milk).not.toBeChecked();
  await expect(items.getByRole("listitem").filter({ hasText: "milk" })).toContainText("500 ml");
  await expect(items.getByRole("listitem").filter({ hasText: "milk" }).getByRole("img", { name: "Not saved" })).toBeVisible();
  await expect(items.getByRole("listitem").filter({ hasText: "oats" })).toContainText("80 g");
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("1 change waiting");
  await page.getByRole("tab", { name: "By recipe" }).click();
  await expect(page.getByRole("list", { name: "Porridge grocery items" })).toContainText("300 ml of 500 ml");
  await page.getByRole("checkbox", { name: "oats in the cart" }).click();
  await page.reload();
  await expect(page.getByRole("checkbox", { name: "oats in the cart" })).toBeChecked();

  // The plan changes on the Mac before the device reconnects.
  const recipe = await (await request.get(`/api/recipes/${recipeId}`)).json();
  expect((await request.put(`/api/recipes/${recipeId}`, { data: { revision: recipe.revision, name: recipe.name, servings: recipe.servings, tags: recipe.tags, macroOverride: recipe.macroOverride ?? undefined, description: recipe.description, ingredients: [{ name: "Milk", amount: 999, unit: "ml" }] } })).status()).toBe(200);

  await context.setOffline(false);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  const saved = await serverItems(request, list.id);
  expect(saved.map((item) => [item.name, item.amount, item.unit, item.checked])).toEqual([["milk", 500, "ml", false], ["oats", 80, "g", true]]);
  expect(saved[0]?.shares).toEqual([{ recipeName: "Porridge", planName: "Trip plan", amount: 300 }]);
  await expect(page.getByRole("img", { name: "Not saved" })).toHaveCount(0);
});

test("an item a plan added offline brought in can be edited and moved before it is saved, and the server gets those changes", async ({ page, context, request }) => {
  await planWith(request, "Oat plan", { name: "Porridge", ingredients: [{ name: "Oats", amount: 80, unit: "g" }] });
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Oat shop" } })).json() as { id: number };
  await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "bread" } });
  await page.goto("/groceries");
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await page.getByRole("link", { name: /Oat shop/ }).click();
  await page.getByRole("tab", { name: "Custom" }).click();
  await expect(page.getByRole("checkbox", { name: "bread in the cart" })).toBeVisible();

  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Add a plan", exact: true }).click();
  await page.getByRole("dialog", { name: "Add a plan" }).getByRole("button", { name: /Oat plan/ }).click();
  const rows = page.getByRole("list", { name: "Grocery items" }).getByRole("listitem");
  await expect(rows).toHaveText([/bread/, /80 g\s*oats/]);
  await page.getByRole("button", { name: "Edit amount for oats" }).click();
  await page.getByRole("textbox", { name: "Amount" }).fill("100");
  await page.getByRole("button", { name: "Done" }).click();
  await page.getByRole("button", { name: "Select items" }).click();
  await page.getByRole("button", { name: "Select oats" }).click();
  await page.getByRole("toolbar", { name: "Selection" }).getByRole("button", { name: "Top" }).click();
  await page.getByRole("button", { name: "Done", exact: true }).click();
  await expect(rows).toHaveText([/100 g\s*oats/, /bread/]);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("3 changes waiting");

  await context.setOffline(false);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved", { timeout: 15_000 });
  expect((await serverItems(request, list.id)).map((item) => [item.name, item.amount, item.unit])).toEqual([["oats", 100, "g"], ["bread", undefined, undefined]]);
  await expect(rows).toHaveText([/100 g\s*oats/, /bread/]);
});

test("offline, a plan the device never saved shows as unavailable in the plan picker, with the reason", async ({ page, context, request }) => {
  await planWith(request, "Saved plan", { name: "Toast", ingredients: [{ name: "Bread", amount: 1, unit: "pcs" }] });
  const { plan: unsaved } = await planWith(request, "Unsaved plan", { name: "Soup", ingredients: [{ name: "Leek", amount: 2, unit: "pcs" }] });
  await context.route(`**/api/plans/${unsaved.id}/view`, (route) => route.abort());
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Picker shop" } })).json() as { id: number };
  await page.goto("/groceries");
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await page.getByRole("link", { name: /Picker shop/ }).click();
  await expect(page.getByRole("heading", { name: "Picker shop" })).toBeVisible();

  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Add a plan", exact: true }).click();
  const picker = page.getByRole("dialog", { name: "Add a plan" });
  await expect(picker.getByRole("button", { name: /Unsaved plan/ })).toBeDisabled();
  await expect(picker.getByRole("listitem").filter({ hasText: "Unsaved plan" })).toContainText("Not saved on this device. Adding it needs the server.");
  await expect(picker.getByRole("button", { name: /Saved plan/ }).first()).toBeEnabled();
  await picker.getByRole("button", { name: /^Saved plan/ }).click();
  await expect(page.getByRole("checkbox", { name: "bread in the cart" })).toBeVisible();
  expect(list.id).toBeGreaterThan(0);
});
