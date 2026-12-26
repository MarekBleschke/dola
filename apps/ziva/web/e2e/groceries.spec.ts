import { expect, type APIRequestContext } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan, type PlanDocument } from "./plans";

async function shoppingPlan(request: APIRequestContext) {
  const recipes: number[] = [];
  for (const data of [
    { name: "Soup", servings: 2, ingredients: [{ name: "CARROTS", amount: 1, unit: "kg" }, { name: "Milk", amount: 1, unit: "L" }, { name: "Salt", amount: 1, unit: "tsp" }] },
    { name: "Salad", servings: 1, ingredients: [{ name: "carrots", amount: 250, unit: "g" }, { name: "milk", amount: 100, unit: "ml" }, { name: "Salt", amount: 1, unit: "tbsp" }, { name: "Salt", amount: 1, unit: "G" }] },
  ]) {
    const response = await request.post("/api/recipes", { data });
    expect(response.status()).toBe(201);
    recipes.push((await response.json() as { id: number }).id);
  }
  const [soup, salad] = recipes;
  if (soup === undefined || salad === undefined) throw new Error("Expected both shopping recipes");
  const type = await firstMealTypeId(request);
  const plan = await createPlan(request, "Shopping now");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [
    { mealTypeId: type, recipeId: soup, servings: 1 },
    { mealTypeId: type, recipeId: soup, servings: 1 },
    { mealTypeId: type, recipeId: salad, servings: 1 },
    { mealTypeId: type, recipeId: null, placeholderName: "Takeaway", servings: 1 },
  ] }] });
  await request.put("/api/current-plan", { data: { planId: plan.id } });
  await createPlan(request, "Future shopping");
  return (await request.get(`/api/plans/${plan.id}`)).json() as Promise<PlanDocument>;
}

test("saved lists can be created empty, renamed and deleted", async ({ page }) => {
  await page.goto("/groceries");
  await page.getByRole("button", { name: "New list", exact: true }).click();
  await page.getByRole("button", { name: "From a plan", exact: true }).click();
  await expect(page.getByText("No plans yet. You can create an empty list instead.")).toBeVisible();
  await page.getByRole("button", { name: "Back", exact: true }).click();
  await page.getByRole("button", { name: "Empty list", exact: true }).click();
  await expect(page).toHaveURL(/\/groceries\/\d+$/);
  await expect(page.getByRole("heading", { name: "Groceries", exact: true })).toBeVisible();
  await expect(page.getByText("Your list is empty.")).toBeVisible();
  await page.getByRole("button", { name: "List actions" }).click();
  await expect(page.getByRole("button", { name: "Delete list", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: /Export|Things/ })).toHaveCount(0);
  await page.getByRole("button", { name: "Rename", exact: true }).click();
  await page.getByRole("textbox", { name: "List name" }).fill("Sunday shop");
  await page.getByRole("button", { name: "Save name" }).click();
  await expect(page.getByRole("heading", { name: "Sunday shop" })).toBeVisible();
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries", exact: true }).click();
  await expect(page.getByRole("link", { name: /Sunday shop/ })).toContainText("0 of 0 to buy");
  await page.getByRole("link", { name: /Sunday shop/ }).click();
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Delete list", exact: true }).click();
  await page.getByRole("button", { name: "Keep list" }).click();
  await expect(page.getByRole("heading", { name: "Sunday shop" })).toBeVisible();
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Delete list", exact: true }).click();
  await page.getByRole("button", { name: "Confirm delete" }).click();
  await expect(page).toHaveURL(/\/groceries$/);
  await expect(page.getByText("No grocery lists yet.")).toBeVisible();
});

test("tapping outside a grocery popup keeps the draft open", async ({ page, request }) => {
  const { id } = await (await request.post("/api/grocery-lists", { data: { name: "Market" } })).json() as { id: number };
  await page.goto(`/groceries/${id}`);
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Rename", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Rename list" });
  await dialog.getByRole("textbox", { name: "List name" }).fill("Saturday market");
  await page.touchscreen.tap(10, 10);
  await expect(dialog.getByRole("textbox", { name: "List name" })).toHaveValue("Saturday market");
  await dialog.getByRole("button", { name: "Save name" }).click();
  await expect(page.getByRole("heading", { name: "Saturday market" })).toBeVisible();
  await expect(page.getByRole("button", { name: "List actions" })).toBeFocused();
});

test("generated lists keep their copied groceries after source changes", async ({ page, request }) => {
  const plan = await shoppingPlan(request);
  await page.goto("/groceries");
  await page.getByRole("button", { name: "New list", exact: true }).click();
  await page.getByRole("button", { name: "From a plan", exact: true }).click();
  await page.getByRole("button", { name: /Shopping now/ }).click();
  await expect(page.getByRole("heading", { name: "Shopping now" })).toBeVisible();
  // The list is created on the device, then leads to the server's id once saved.
  await expect(page).toHaveURL(/\/groceries\/\d+$/);
  const url = page.url();
  const rows = page.getByRole("list", { name: "Grocery items" }).getByRole("listitem");
  await expect(rows).toHaveCount(5);
  await expect(rows.first()).toContainText("carrots");
  await expect(rows.first()).toContainText("1.25 kg");
  await savePlan(request, { ...plan, name: "Changed plan", days: [] });
  await request.delete(`/api/plans/${plan.id}`);
  await page.reload();
  await expect(page).toHaveURL(url);
  await expect(page.getByRole("heading", { name: "Shopping now" })).toBeVisible();
  await expect(rows).toHaveCount(5);
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries", exact: true }).click();
  await expect(page.getByRole("link", { name: /Shopping now/ })).toContainText("5 of 5 to buy");
});
