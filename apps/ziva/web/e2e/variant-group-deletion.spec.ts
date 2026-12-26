import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan, zeroMacros, type PlanDocument } from "./plans";

// The Owsianka group with two variants, the banana one planned twice, and a
// recipe outside the group planned once.
async function groupedWeek(request: APIRequestContext) {
  const created = await request.post("/api/variant-groups", { data: { name: "Owsianka" } });
  expect(created.status()).toBe(201);
  const group = (await created.json()) as { id: number };
  const recipe = async (name: string, variantGroupId: number | null) => {
    const response = await request.post("/api/recipes", { data: { name, servings: 1, macroOverride: zeroMacros, variantGroupId } });
    expect(response.status()).toBe(201);
    return ((await response.json()) as { id: number }).id;
  };
  const banana = await recipe("Owsianka z bananem", group.id);
  await recipe("Owsianka z jabłkiem", group.id);
  const dal = await recipe("Dal", null);
  const mealTypeId = await firstMealTypeId(request);
  const plan = await createPlan(request, "Week");
  const meal = (recipeId: number) => ({ mealTypeId, recipeId, servings: 1 });
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [meal(banana)] }, { label: "Tuesday", meals: [meal(banana), meal(dal)] }] });
  return plan.id;
}

async function openDeleteDialog(page: Page) {
  await page.goto("/recipes");
  await page.getByRole("list", { name: "Recipes", exact: true }).getByRole("button", { name: /^Owsianka/ }).click();
  await page.getByRole("button", { name: "Delete group" }).click();
  const dialog = page.getByRole("dialog", { name: "Delete Owsianka?" });
  await expect(dialog).toContainText("2 recipes");
  await expect(dialog).toContainText("2 plan meals become placeholders");
  return dialog;
}

async function plannedMeals(request: APIRequestContext, planId: number) {
  const plan = (await (await request.get(`/api/plans/${planId}`)).json()) as PlanDocument;
  return plan.days.flatMap((day) => day.meals.map((meal) => meal.recipeId === null ? `placeholder ${meal.placeholderName}` : `recipe ${meal.recipeId}`));
}

test("deletes a variant group, keeping its recipes as stand-alone recipes", async ({ page, request }) => {
  const planId = await groupedWeek(request);
  const before = await plannedMeals(request, planId);

  const dialog = await openDeleteDialog(page);
  await dialog.getByRole("button", { name: "Ungroup", exact: true }).click();

  const library = page.getByRole("list", { name: "Recipes", exact: true });
  await expect(library.getByRole("button", { name: /^Owsianka/ })).toHaveCount(0);
  await expect(library.getByRole("link")).toHaveText([/Dal/, /Owsianka z bananem/, /Owsianka z jabłkiem/]);
  expect(await plannedMeals(request, planId)).toEqual(before);
});

test("deletes a variant group with its recipes, leaving placeholders in their plan meals", async ({ page, request }) => {
  const planId = await groupedWeek(request);

  const dialog = await openDeleteDialog(page);
  await dialog.getByRole("button", { name: "Delete recipes" }).click();

  const library = page.getByRole("list", { name: "Recipes", exact: true });
  await expect(library.getByRole("button", { name: /^Owsianka/ })).toHaveCount(0);
  await expect(library.getByRole("link")).toHaveText([/Dal/]);
  const meals = await plannedMeals(request, planId);
  expect(meals.slice(0, 2)).toEqual(["placeholder Owsianka z bananem", "placeholder Owsianka z bananem"]);
  expect(meals[2]).toMatch(/^recipe /);
});

test("deletes an empty variant group without asking about recipes", async ({ page, request }) => {
  await request.post("/api/variant-groups", { data: { name: "Huel" } });

  await page.goto("/recipes");
  await page.getByRole("list", { name: "Recipes", exact: true }).getByRole("button", { name: /^Huel/ }).click();
  await page.getByRole("button", { name: "Delete group" }).click();
  const dialog = page.getByRole("dialog", { name: "Delete Huel?" });
  await expect(dialog.getByRole("button", { name: "Ungroup", exact: true })).toHaveCount(0);
  await dialog.getByRole("button", { name: "Delete group" }).click();

  await expect(page.getByRole("button", { name: /^Huel/ })).toHaveCount(0);
});
