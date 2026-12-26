import { expect, type APIRequestContext } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan, uniqueName } from "./plans";

async function createGroup(request: APIRequestContext, name: string) {
  const response = await request.post("/api/variant-groups", { data: { name } });
  expect(response.status()).toBe(201);
  return (await response.json()) as { id: number; name: string };
}

async function createVariant(request: APIRequestContext, name: string, groupId: number, calories: number, protein: number) {
  const response = await request.post("/api/recipes", {
    data: { name, servings: 2, variantGroupId: groupId, macroOverride: { calories, protein, carbs: 50, fat: 10 }, ingredients: [{ name: "Oats", amount: 100, unit: "g" }] },
  });
  expect(response.status()).toBe(201);
  return (await response.json()) as { id: number };
}

test("a plan meal picks a variant from its collapsed group, and a variant-name search opens the group on it", async ({ page, request }) => {
  const group = await createGroup(request, uniqueName("Owsianka"));
  const single = await createGroup(request, uniqueName("Shake"));
  // Named apart from their group, so a search for the group's name matches it alone.
  const oats = uniqueName("Oats");
  await createVariant(request, `${oats} z jabłkiem`, group.id, 380, 18);
  await createVariant(request, `${oats} z bananem`, group.id, 450, 22);
  const huel = uniqueName("Huel");
  await createVariant(request, huel, single.id, 300, 30);
  const plan = await createPlan(request, uniqueName("Variants"));
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [] }] });

  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Monday", { exact: true }).click();
  await page.getByRole("button", { name: "Add meal", exact: true }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("button", { name: "Change recipe", exact: true }).click();
  const search = sheet.getByRole("searchbox", { name: "Search recipes" });
  const recipes = sheet.getByRole("list", { name: "Recipes" });

  await search.fill(group.name);
  const row = recipes.getByRole("button", { name: new RegExp(`^${group.name}`) }).first();
  await expect(recipes.locator(":scope > li")).toHaveCount(1);
  await expect(row).toHaveAttribute("aria-expanded", "false");
  await expect(row).toHaveAccessibleDescription(/2 variants/);
  await expect(row).toHaveAccessibleDescription(/380–450 kcal · P/);
  await row.click();
  const variants = sheet.getByRole("list", { name: `Variants of ${group.name}` });
  await expect(variants.getByRole("button")).toHaveText([/z jabłkiem/, /z bananem/]);
  await expect(variants.getByRole("button", { name: /z jabłkiem/ })).toHaveAccessibleDescription(/380 kcal · P 18/);
  await expect(variants.getByRole("button", { name: /z bananem/ })).toHaveAccessibleDescription(/450 kcal · P 22/);
  await expect(variants.locator("[data-highlighted]")).toHaveCount(0);

  await search.fill(`${oats} z banan`);
  await expect(row).toHaveAttribute("aria-expanded", "true");
  const banana = variants.getByRole("button", { name: /z bananem/ });
  await expect(variants.getByRole("button")).toHaveCount(1);
  await expect(banana).toHaveAttribute("data-highlighted", "");
  await banana.click();
  await expect(sheet.getByRole("button", { name: "Change recipe", exact: true })).toHaveText(`${oats} z bananem`);

  await sheet.getByRole("button", { name: "Change recipe", exact: true }).click();
  await search.fill(single.name);
  await recipes.getByRole("button", { name: new RegExp(`^${single.name}`) }).click();
  await expect(sheet.getByRole("button", { name: "Change recipe", exact: true })).toHaveText(huel);
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(sheet).toBeHidden();
  await expect(page.getByRole("list", { name: "Meals on Monday" })).toContainText(huel);
  await expect.poll(async () => (await (await request.get(`/api/plans/${plan.id}`)).json()).days[0].meals.length).toBe(1);
});

test("a grocery list adds a variant picked from its group", async ({ page, request }) => {
  const group = await createGroup(request, uniqueName("Porridge"));
  const oats = uniqueName("Oats");
  await createVariant(request, `${oats} plain`, group.id, 300, 10);
  await createVariant(request, `${oats} protein`, group.id, 420, 35);
  const list = (await (await request.post("/api/grocery-lists", { data: { name: uniqueName("Shop") } })).json()) as { id: number };

  await page.goto(`/groceries/${list.id}`);
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Add a recipe", exact: true }).click();
  const sheet = page.getByRole("dialog", { name: "Add a recipe" });
  await sheet.getByRole("searchbox", { name: "Search recipes" }).fill(group.name);
  const row = sheet.getByRole("button", { name: new RegExp(`^${group.name}`) }).first();
  await expect(row).toHaveAccessibleDescription(/2 variants/);
  await expect(row).toHaveAccessibleDescription(/300–420 kcal · P/);
  await row.click();
  await sheet.getByRole("list", { name: `Variants of ${group.name}` }).getByRole("button", { name: new RegExp(`^${oats} protein`) }).click();
  await expect(sheet.getByText(`${oats} protein`, { exact: true })).toBeVisible();
  await sheet.getByRole("button", { name: "Add to list" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByRole("list", { name: "Grocery items" })).toContainText("oats");
});

test("a plan meal switches to a sibling variant, keeping its type and servings, and the plan macros follow", async ({ page, request }) => {
  const group = await createGroup(request, uniqueName("Pasta"));
  const pasta = uniqueName("Pasta");
  const light = await createVariant(request, `${pasta} light`, group.id, 400, 20);
  await createVariant(request, `${pasta} protein`, group.id, 600, 45);
  const type = await firstMealTypeId(request);
  const plan = await createPlan(request, uniqueName("Switch"));
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: type, recipeId: light.id, servings: 1.5 }] }] });

  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Monday", { exact: true }).click();
  await page.getByRole("list", { name: "Meals on Monday" }).getByRole("button").first().click();
  const sheet = page.getByRole("dialog");
  const siblings = sheet.getByRole("list", { name: "Sibling variants" });
  await expect(siblings.getByRole("listitem")).toHaveText([/protein.*600 kcal · P 45 /]);
  await siblings.getByRole("button", { name: /protein/ }).click();
  await expect(sheet).toBeHidden();

  await expect.poll(async () => (await (await request.get(`/api/plans/${plan.id}`)).json()).days[0].meals[0]).toMatchObject({ mealTypeId: type, servings: 1.5 });
  const saved = (await (await request.get(`/api/plans/${plan.id}`)).json()).days[0].meals[0];
  expect(saved.recipeId).not.toBe(light.id);
  await page.goto("/plans");
  await expect(page.getByRole("list", { name: "Plans", exact: true }).getByRole("listitem").filter({ hasText: plan.name })).toContainText("900 kcal");
});

test("switching to a sibling variant changes only the recipe, leaving unsaved edits on the sheet unsaved", async ({ page, request }) => {
  const group = await createGroup(request, uniqueName("Curry"));
  const curry = uniqueName("Curry");
  const mild = await createVariant(request, `${curry} mild`, group.id, 400, 20);
  const hot = await createVariant(request, `${curry} hot`, group.id, 500, 25);
  const types: { id: number; name: string }[] = await (await request.get("/api/meal-types")).json();
  const [type, otherType] = types;
  if (!type || !otherType) throw new Error("the seeded plan needs two meal types");
  const plan = await createPlan(request, uniqueName("Switch"));
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: type.id, recipeId: mild.id, servings: 1.5 }] }] });

  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Monday", { exact: true }).click();
  await page.getByRole("list", { name: "Meals on Monday" }).getByRole("button").first().click();
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Servings").fill("4");
  await sheet.getByRole("combobox", { name: "Meal type", exact: true }).click();
  await page.getByRole("option", { name: otherType.name, exact: true }).click();
  await sheet.getByRole("list", { name: "Sibling variants" }).getByRole("button", { name: /hot/ }).click();
  await expect(sheet).toBeHidden();

  await expect.poll(async () => (await (await request.get(`/api/plans/${plan.id}`)).json()).days[0].meals[0]).toMatchObject({ recipeId: hot.id, mealTypeId: type.id, servings: 1.5 });
});
