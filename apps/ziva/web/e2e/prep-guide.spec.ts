import { expect } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, createRecipe, firstMealTypeId, savePlan } from "./plans";

test("a plan's numbered recipes follow cook order and open one at a time", async ({ page, request }) => {
  const apple = await createRecipe(request, "Apple oats", 1);
  const soup = await createRecipe(request, "Soup", 2);
  const type = await firstMealTypeId(request);
  const plan = await createPlan(request, "Cooking plan");
  await savePlan(request, { ...plan, cookOrder: [soup], days: [
    { label: "Monday", meals: [{ mealTypeId: type, recipeId: apple, servings: 1 }] },
    { label: "Tuesday", meals: [{ mealTypeId: type, recipeId: soup, servings: 1.5 }] },
    { label: "Wednesday", meals: [{ mealTypeId: type, recipeId: soup, servings: 1 }] },
  ] });
  await page.goto(`/plans/${plan.id}/guide`);
  await expect(page.getByText("Cooking plan", { exact: true })).toBeVisible();
  const rows = page.getByRole("list", { name: "Recipes in cook order" }).getByRole("listitem");
  await expect(rows).toHaveText(["1. Soup2.5 servings Leftovers", "2. Apple oats1 serving"]);
  const openSoup = page.getByRole("button", { name: "1. Soup", exact: true });
  const openOats = page.getByRole("button", { name: "2. Apple oats", exact: true });
  await expect(openSoup).toHaveAttribute("aria-expanded", "false");
  await openSoup.click();
  await expect(openSoup).toHaveAttribute("aria-expanded", "true");
  await openOats.click();
  await expect(openSoup).toHaveAttribute("aria-expanded", "false");
  await expect(openOats).toHaveAttribute("aria-expanded", "true");
  await openOats.click();
  await expect(openOats).toHaveAttribute("aria-expanded", "false");
  await page.getByRole("link", { name: "Plans", exact: true }).click();
  await expect(page).toHaveURL(/\/plans$/);
});

test("a plan’s open batch shows its warnings, foldable scaled ingredients and Markdown description", async ({ page, request }) => {
  const response = await request.post("/api/recipes", { data: { name: "Soup", servings: 2, ingredients: [
    { name: "Carrots", amount: 1000, unit: "g" }, { name: "Salt", amount: 0.25 },
  ], description: "## Cook gently\n\nStir **slowly**.\n\n- Simmer\n- Serve" } });
  expect(response.status()).toBe(201);
  const recipe: { id: number } = await response.json();
  const type = await firstMealTypeId(request);
  const plan = await createPlan(request, "Batch plan");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: type, recipeId: recipe.id, servings: 3 }] }] });
  await page.goto(`/plans/${plan.id}/guide`);
  const soup = page.getByRole("button", { name: /1\. Soup/ });
  await expect(page.getByRole("heading", { name: "Cook gently" })).toHaveCount(0);
  await soup.click();
  await expect(page.getByRole("list", { name: "Warnings for Soup" })).toContainText("total servings (3) is not a multiple");
  const ingredients = page.getByRole("list", { name: "Ingredients for Soup" });
  await expect(ingredients).toBeHidden();
  await page.getByText("Ingredients for 3 servings", { exact: true }).click();
  await expect(ingredients).toHaveText("1.5 kg Carrots0.38 Salt");
  await page.getByText("Ingredients for 3 servings", { exact: true }).click();
  await expect(ingredients).toBeHidden();
  await expect(page.getByRole("heading", { name: "Cook gently" })).toBeVisible();
  await expect(page.locator("strong")).toHaveText("slowly");
  await expect(page.getByRole("listitem").filter({ hasText: /^Simmer$/ })).toBeVisible();
});

test("the guide keeps placeholder warnings visible even with no recipes", async ({ page, request }) => {
  const plan = await createPlan(request, "Placeholder plan");
  const type = await firstMealTypeId(request);
  await savePlan(request, { ...plan, days: [{ label: "Friday", meals: [{ mealTypeId: type, recipeId: null, placeholderName: "Takeaway", servings: 1 }] }] });
  await page.goto(`/plans/${plan.id}/guide`);
  await expect(page.getByRole("list", { name: "Plan warnings" })).toContainText("Takeaway");
  await expect(page.getByText("No recipes in this plan.")).toBeVisible();
});

// A guide is only ever reached through the plan it belongs to.
test("the bare guide address leads nowhere, so no guide opens without a plan", async ({ page, request }) => {
  const plan = await createPlan(request, "Cooking plan");
  await page.goto("/guide");
  await expect(page).toHaveURL(/\/intake$/);
  await expect(page.getByRole("heading", { name: "Intake", exact: true })).toBeVisible();
  await expect(page.getByText("Cooking plan", { exact: true })).toHaveCount(0);
  await page.goto(`/plans/${plan.id}/guide`);
  await expect(page.getByText("Cooking plan", { exact: true })).toBeVisible();
});
