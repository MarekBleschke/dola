import { expect } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, createRecipe, firstMealTypeId, savePlan } from "./plans";

test("Plans lists the most recently edited plan first and opens every plan's page with days and daily nutrition", async ({ page, request }) => {
  const recipe = await createRecipe(request, "Soup", 2);
  const type = await firstMealTypeId(request);
  const older = await createPlan(request, "Older plan");
  const newer = await createPlan(request, "Newer plan");
  // Saved last, so the most recently edited plan heads the list.
  const cooking = await createPlan(request, "Cooking plan");
  await savePlan(request, { ...cooking, days: [{ label: "Monday", meals: [{ mealTypeId: type, recipeId: recipe, servings: 2 }] }] });
  await page.goto("/plans");
  await expect(page).toHaveURL(/\/plans$/);
  const rows = page.getByRole("list", { name: "Plans", exact: true }).getByRole("listitem");
  await expect(rows.getByRole("link")).toHaveText([/^Cooking plan/, /^Newer plan/, /^Older plan/]);
  const cookingLink = rows.first().getByRole("link");
  await expect(cookingLink).toContainText("1 day");
  await expect(cookingLink).not.toContainText("Daily average");
  await expect(rows.first()).toContainText(/Daily average · [\d,]+ kcal · [\d,]+ g protein · [\d,]+ g fat · [\d,]+ g carbs/);
  for (const row of [rows.nth(1), rows.nth(2)]) {
    await expect(row).toContainText("0 days");
    await expect(row).not.toContainText("Daily average");
  }
  await expect(rows.getByRole("button", { name: "Generate grocery list", exact: true })).toHaveCount(3);
  await rows.first().getByRole("link").click();
  await expect(page).toHaveURL(new RegExp(`/plans/${cooking.id}$`));
  await expect(page.getByRole("button", { name: /1. Soup/ })).toBeVisible();
  await page.getByRole("link", { name: "Plans", exact: true }).click();
  await rows.nth(1).getByRole("link").click();
  await expect(page).toHaveURL(new RegExp(`/plans/${newer.id}$`));
  await expect(page.getByText("Newer plan", { exact: true })).toBeVisible();
  await expect(page.getByText("No recipes in this plan.")).toBeVisible();
  await page.reload();
  await expect(page.getByText("Newer plan", { exact: true })).toBeVisible();
  await page.goto(`/plans/${older.id}/guide`);
  await expect(page.getByText("Older plan", { exact: true })).toBeVisible();
});

test("Plans remains useful after a plan is deleted, and marks no plan", async ({ page, request }) => {
  await page.goto("/plans");
  await expect(page.getByText("No plans yet. Create one to start cooking.")).toBeVisible();
  const kept = await createPlan(request, "Kept plan");
  const gone = await createPlan(request, "Deleted plan");
  await request.delete(`/api/plans/${gone.id}`);
  await page.reload();
  await expect(page.getByText(/current plan/i)).toHaveCount(0);
  await page.getByRole("link", { name: /^Kept plan/ }).click();
  await expect(page).toHaveURL(new RegExp(`/plans/${kept.id}$`));
  await page.goto(`/plans/${gone.id}/guide`);
  await expect(page.getByRole("alert")).toHaveText("Plan not found.");
  await page.getByRole("link", { name: "Plans", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Plans", exact: true })).toBeVisible();
});
