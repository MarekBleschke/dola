import { expect } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan } from "./plans";

test("create a grocery list from a plan, with the most recently edited plan offered first and its counts", async ({ page, request }) => {
  await createPlan(request, "Earlier plan");
  const recipe = await request.post("/api/recipes", { data: { name: "Breakfast", servings: 1, ingredients: [{ name: "Milk", amount: 200, unit: "ml" }] } });
  const recipeID = (await recipe.json() as { id: number }).id;
  // Saved last, so it heads the picker.
  const other = await createPlan(request, "Next shop");
  await savePlan(request, { ...other, days: [{ label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: recipeID, servings: 1 }] }] });
  await page.goto("/groceries");
  await page.getByRole("button", { name: "New list", exact: true }).click();
  await expect(page.getByRole("button", { name: /Next shop/ })).toHaveCount(0);
  await page.getByRole("button", { name: "From a plan", exact: true }).click();
  const picker = page.getByRole("dialog", { name: "From which plan?" });
  const plans = picker.getByRole("list", { name: "Plans" }).getByRole("button");
  await expect(plans).toHaveCount(2);
  await expect(plans.first()).toHaveAccessibleName("Next shop");
  await expect(plans.first()).toHaveAccessibleDescription("1 day · 1 recipe · 1 warning");
  await expect(plans.nth(1)).toHaveAccessibleName("Earlier plan");
  await picker.getByRole("button", { name: /Next shop/ }).click();
  await expect(page).toHaveURL(/\/groceries\/\d+$/);
  await expect(page.getByRole("heading", { name: "Next shop" })).toBeVisible();
  await expect(page.getByRole("list", { name: "Grocery items" })).toContainText("200 ml");
  await page.reload();
  await expect(page.getByRole("list", { name: "Grocery items" })).toContainText("milk");
});
