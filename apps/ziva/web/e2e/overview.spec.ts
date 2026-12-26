import { expect } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, createRecipe, firstMealTypeId, savePlan } from "./plans";

test("the root opens Intake and the section menu opens every section", async ({ page, request }) => {
  const current = await createPlan(request, "Cooking plan");
  await request.put("/api/current-plan", { data: { planId: current.id } });
  await createPlan(request, "Future plan");
  await request.post("/api/grocery-lists", { data: { name: "Saturday shop" } });
  await request.post("/api/grocery-lists", { data: { name: "Midweek shop" } });
  await page.goto("/");
  await expect(page).toHaveURL(/\/intake$/);
  const menu = page.getByRole("navigation", { name: "Sections", exact: true });
  await expect(menu.getByRole("link")).toHaveText(["Intake", "Plans", "Recipes", "Groceries", "Foods"]);
  await menu.getByRole("link", { name: "Recipes", exact: true }).click();
  await expect(page).toHaveURL(/\/recipes$/);
  await menu.getByRole("link", { name: "Plans", exact: true }).click();
  await expect(page).toHaveURL(/\/plans$/);
  await menu.getByRole("link", { name: "Groceries", exact: true }).click();
  await expect(page).toHaveURL(/\/groceries$/);
  await expect(page.getByText("Saturday shop")).toBeVisible();
  await menu.getByRole("link", { name: "Foods", exact: true }).click();
  await expect(page).toHaveURL(/\/food-library$/);
});

test("Plans pins the current plan and opens every plan's page with days and daily nutrition", async ({ page, request }) => {
  const recipe = await createRecipe(request, "Soup", 2);
  const type = await firstMealTypeId(request);
  const current = await createPlan(request, "Current cooking");
  await savePlan(request, { ...current, days: [{ label: "Monday", meals: [{ mealTypeId: type, recipeId: recipe, servings: 2 }] }] });
  await request.put("/api/current-plan", { data: { planId: current.id } });
  const older = await createPlan(request, "Older plan");
  const newer = await createPlan(request, "Newer plan");
  await page.goto("/plans");
  await expect(page).toHaveURL(/\/plans$/);
  const rows = page.getByRole("list", { name: "Plans", exact: true }).getByRole("listitem");
  await expect(rows.getByRole("link")).toHaveText([/^Current cooking/, /^Newer plan/, /^Older plan/]);
  await expect(rows.first()).toContainText("Current plan");
  const currentLink = rows.first().getByRole("link");
  await expect(currentLink).toContainText("1 day");
  await expect(currentLink).not.toContainText("Daily average");
  await expect(rows.first()).toContainText(/Daily average · [\d,]+ kcal · [\d,]+ g protein · [\d,]+ g fat · [\d,]+ g carbs/);
  for (const row of [rows.nth(1), rows.nth(2)]) {
    await expect(row).toContainText("0 days");
    await expect(row).not.toContainText("Daily average");
  }
  await expect(rows.getByRole("button", { name: "Generate grocery list", exact: true })).toHaveCount(3);
  await rows.first().getByRole("link").click();
  await expect(page).toHaveURL(new RegExp(`/plans/${current.id}$`));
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

test("Plans remains useful with no current plan, including after deletion", async ({ page, request }) => {
  await page.goto("/plans");
  await expect(page.getByText("No plans yet. Create one to start cooking.")).toBeVisible();
  const kept = await createPlan(request, "Kept plan");
  const current = await createPlan(request, "Deleted plan");
  await request.put("/api/current-plan", { data: { planId: current.id } });
  await request.delete(`/api/plans/${current.id}`);
  await page.reload();
  await expect(page.getByText("No current plan. Open any plan to cook from it.")).toBeVisible();
  await page.getByRole("link", { name: /^Kept plan/ }).click();
  await expect(page).toHaveURL(new RegExp(`/plans/${kept.id}$`));
  await page.goto(`/plans/${current.id}/guide`);
  await expect(page.getByRole("alert")).toHaveText("Plan not found.");
  await page.getByRole("link", { name: "Plans", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Plans", exact: true })).toBeVisible();
});
