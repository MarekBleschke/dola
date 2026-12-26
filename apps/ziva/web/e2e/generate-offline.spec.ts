import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan } from "./plans";

async function planWith(request: APIRequestContext, name: string, recipe: { name: string; ingredients: { name: string; amount: number; unit: string }[] }) {
  const saved = await (await request.post("/api/recipes", { data: { name: recipe.name, servings: 1, ingredients: recipe.ingredients } })).json() as { id: number };
  const plan = await createPlan(request, name);
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: saved.id, servings: 1 }] }] });
  return plan;
}

type ServerList = { id: number; name: string; items: { name: string; amount?: number; unit?: string; shares: { recipeName: string; planName: string; amount: number }[] }[] };
async function serverLists(request: APIRequestContext): Promise<ServerList[]> {
  const summaries = await (await request.get("/api/grocery-lists")).json() as { id: number }[];
  return Promise.all(summaries.map(async ({ id }) => (await request.get(`/api/grocery-lists/${id}`)).json() as Promise<ServerList>));
}
const contents = (lists: ServerList[]) => lists.map((list) => [list.name, list.items.map((item) => [item.name, item.amount, item.unit])]).sort();

// Loads the grocery lists online once the service worker is in charge, which
// saves every plan's view on the device, then opens the plan's page.
async function savedOnDevice(page: Page, planId: number) {
  await page.goto("/groceries");
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await expect.poll(() => page.evaluate(async (url) => !!(await caches.match(url)), `/api/plans/${planId}/view`)).toBe(true);
  await page.goto(`/plans/${planId}`);
  await expect(page.getByRole("button", { name: "Plan actions", exact: true })).toBeVisible();
}
async function goOffline(page: Page, context: { setOffline: (offline: boolean) => Promise<void> }) {
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
}
async function generateFromPlanPage(page: Page) {
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name: "Generate grocery list", exact: true }).click();
  const sheet = page.getByRole("dialog", { name: "Generate grocery list" });
  await expect(sheet.getByText("Generating a grocery list needs the server.")).toHaveCount(0);
  return sheet;
}

test("offline, New list on a plan's page opens a new list holding the plan's items, and the server holds them on reconnect", async ({ page, context, request }) => {
  const plan = await planWith(request, "Camping plan", { name: "Porridge", ingredients: [{ name: "Milk", amount: 300, unit: "ml" }, { name: "Oats", amount: 80, unit: "g" }] });
  await savedOnDevice(page, plan.id);
  await goOffline(page, context);
  const sheet = await generateFromPlanPage(page);
  await sheet.getByRole("button", { name: "New list", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Camping plan", exact: true })).toBeVisible();
  await expect(page.getByText("Not saved yet")).toBeVisible();
  const items = page.getByRole("list", { name: "Grocery items" });
  await expect(items.getByRole("listitem").filter({ hasText: "milk" })).toContainText("300 ml");
  await expect(items.getByRole("listitem").filter({ hasText: "oats" })).toContainText("80 g");
  await page.getByRole("tab", { name: "By recipe" }).click();
  await expect(page.getByRole("list", { name: "Porridge grocery items" })).toContainText("milk");

  await context.setOffline(false);
  await expect(page).toHaveURL(/\/groceries\/\d+$/, { timeout: 15_000 });
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  const saved = await serverLists(request);
  expect(contents(saved)).toEqual([["Camping plan", [["milk", 300, "ml"], ["oats", 80, "g"]]]]);
  expect(saved[0]?.items[0]?.shares).toEqual([{ recipeName: "Porridge", planName: "Camping plan", amount: 300 }]);
});

test("offline, Add to existing list on a plan's page merges into that list, a list not saved yet included", async ({ page, context, request }) => {
  const plan = await planWith(request, "Breakfast plan", { name: "Cereal", ingredients: [{ name: "Milk", amount: 200, unit: "ml" }] });
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Saturday shop" } })).json() as { id: number };
  await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "100ml milk" } });
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("heading", { name: "Saturday shop" })).toBeVisible();
  // A list created on the device and not saved yet is offered too; its creation
  // can't reach the server.
  await context.route("**/api/grocery-lists", (route) => route.request().method() === "POST" ? route.abort() : route.continue());
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries", exact: true }).click();
  await page.getByRole("button", { name: "New list", exact: true }).click();
  await page.getByRole("button", { name: "Empty list", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Groceries", exact: true })).toBeVisible();
  await savedOnDevice(page, plan.id);
  await goOffline(page, context);
  await context.unroute("**/api/grocery-lists");

  let sheet = await generateFromPlanPage(page);
  await sheet.getByRole("button", { name: "Add to existing list", exact: true }).click();
  await expect(sheet.getByRole("button", { name: "Groceries", exact: true })).toBeEnabled();
  await sheet.getByRole("button", { name: "Saturday shop", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/groceries/${list.id}$`));
  const items = page.getByRole("list", { name: "Grocery items" });
  await expect(items.getByRole("listitem").filter({ hasText: "milk" })).toContainText("300 ml");
  await expect(items.getByRole("listitem")).toHaveCount(1);

  await page.goBack();
  sheet = await generateFromPlanPage(page);
  await sheet.getByRole("button", { name: "Add to existing list", exact: true }).click();
  await sheet.getByRole("button", { name: "Groceries", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Groceries", exact: true })).toBeVisible();
  await expect(items.getByRole("listitem").filter({ hasText: "milk" })).toContainText("200 ml");

  await context.setOffline(false);
  await expect(page).toHaveURL(/\/groceries\/\d+$/, { timeout: 15_000 });
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  expect(contents(await serverLists(request))).toEqual([["Groceries", [["milk", 200, "ml"]]], ["Saturday shop", [["milk", 300, "ml"]]]]);
});

test("offline, a plan's page never opened online shows the device's copy of the plan, and New list and Add to existing list work from it", async ({ page, context, request }) => {
  const plan = await planWith(request, "Hiking plan", { name: "Trail mix", ingredients: [{ name: "Nuts", amount: 100, unit: "g" }] });
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Base camp" } })).json() as { id: number };
  // Only the grocery lists were loaded online, which saved the plan's view.
  await page.goto("/groceries");
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await expect.poll(() => page.evaluate(async (url) => !!(await caches.match(url)), `/api/plans/${plan.id}/view`)).toBe(true);
  await expect(page.getByRole("link", { name: /Base camp/ })).toBeVisible();
  await goOffline(page, context);
  await page.goto(`/plans/${plan.id}`);
  await expect(page.getByRole("heading", { name: "Hiking plan", exact: true })).toBeVisible();
  await expect(page.getByText("Couldn't load this plan.")).toHaveCount(0);
  await page.getByRole("button", { name: "Generate grocery list", exact: true }).click();
  let sheet = page.getByRole("dialog", { name: "Generate grocery list" });
  await sheet.getByRole("button", { name: "Add to existing list", exact: true }).click();
  await sheet.getByRole("button", { name: "Base camp", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/groceries/${list.id}$`));
  await expect(page.getByRole("list", { name: "Grocery items" }).getByRole("listitem").filter({ hasText: "nuts" })).toContainText("100 g");
  await page.goBack();
  await page.getByRole("button", { name: "Generate grocery list", exact: true }).click();
  sheet = page.getByRole("dialog", { name: "Generate grocery list" });
  await sheet.getByRole("button", { name: "New list", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Hiking plan", exact: true })).toBeVisible();
  await expect(page.getByText("Not saved yet")).toBeVisible();

  await context.setOffline(false);
  await expect(page).toHaveURL(/\/groceries\/\d+$/, { timeout: 15_000 });
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  await expect.poll(async () => contents(await serverLists(request))).toEqual([["Base camp", [["nuts", 100, "g"]]], ["Hiking plan", [["nuts", 100, "g"]]]]);
});

test("offline, From a plan in the list picker opens a new list holding the plan's items", async ({ page, context, request }) => {
  const plan = await planWith(request, "Picnic plan", { name: "Sandwich", ingredients: [{ name: "Bread", amount: 2, unit: "pcs" }] });
  await savedOnDevice(page, plan.id);
  await page.goto("/groceries");
  await page.waitForLoadState("networkidle");
  await goOffline(page, context);
  await page.getByRole("button", { name: "New list", exact: true }).click();
  await expect(page.getByText("Creating a list from a plan needs the server.")).toHaveCount(0);
  await page.getByRole("button", { name: "From a plan", exact: true }).click();
  await page.getByRole("dialog", { name: "From which plan?" }).getByRole("button", { name: /Picnic plan/ }).click();
  await expect(page.getByRole("heading", { name: "Picnic plan", exact: true })).toBeVisible();
  await expect(page.getByText("Not saved yet")).toBeVisible();
  await expect(page.getByRole("list", { name: "Grocery items" }).getByRole("listitem").filter({ hasText: "bread" })).toContainText("2 pcs");

  await context.setOffline(false);
  await expect(page).toHaveURL(/\/groceries\/\d+$/, { timeout: 15_000 });
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  expect(contents(await serverLists(request))).toEqual([["Picnic plan", [["bread", 2, "pcs"]]]]);
});
