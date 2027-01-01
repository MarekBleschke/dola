import { expect, type APIRequestContext, type Locator } from "@playwright/test";
import { dragByHandle } from "./drag";
import { test } from "./own-server";
import { createPlan, createRecipe, firstMealTypeId, holdSaves, savePlan } from "./plans";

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

// The guide on a plan page also sets the cook order: its rows are dragged into it.

async function cookingPlan(request: APIRequestContext) {
  const apple = await createRecipe(request, "Apple soup", 1);
  const bread = await createRecipe(request, "Bread", 1);
  const curry = await createRecipe(request, "Curry", 1);
  const mealTypeId = await firstMealTypeId(request);
  const plan = await createPlan(request, "Cooking");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [apple, bread, curry].map(recipeId => ({ recipeId, servings: 1, mealTypeId })) }] });
  return plan.id;
}

test.describe("touch cook order in the guide", () => {
  test.use({ hasTouch: true });
  test("touch dragging starts from the handle, persists and is disabled offline", async ({ page, request, context }) => {
    const id = await cookingPlan(request);
    await page.goto(`/plans/${id}`);
    const rows = page.getByRole("list", { name: "Recipes in cook order", exact: true }).getByRole("listitem");
    await expect(rows).toHaveText(["1. Apple soup1 serving", "2. Bread1 serving", "3. Curry1 serving"]);
    const session = await context.newCDPSession(page);
    async function touchDrag(source: Locator, target: Locator) {
      const from = await source.boundingBox();
      const to = await target.boundingBox();
      if (!from || !to) throw new Error("Touch targets must be visible");
      const x = from.x + from.width / 2;
      await session.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y: from.y + from.height / 2 }] });
      await session.send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: [{ x, y: to.y + to.height / 2 }] });
      await session.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
    }
    await touchDrag(rows.last().getByText("3. Curry", { exact: true }), rows.first());
    await expect(rows).toHaveText(["1. Apple soup1 serving", "2. Bread1 serving", "3. Curry1 serving"]);
    const handle = page.getByRole("button", { name: "Move Curry", exact: true });
    await expect(handle).toHaveCSS("touch-action", "none");
    const saved = page.waitForResponse(response => response.url().endsWith(`/api/plans/${id}`) && response.request().method() === "PUT");
    await touchDrag(handle, page.getByRole("button", { name: "Move Apple soup", exact: true }));
    await expect(rows).toHaveText(["1. Curry1 serving", "2. Apple soup1 serving", "3. Bread1 serving"]);
    expect((await saved).ok()).toBeTruthy();
    await page.reload();
    await expect(rows).toHaveText(["1. Curry1 serving", "2. Apple soup1 serving", "3. Bread1 serving"]);
    await context.setOffline(true);
    await expect(handle).toBeDisabled();
    await expect(page.getByRole("main").getByText("Editing needs the server.", { exact: true })).toBeVisible();
  });
});

test("a failed cook order save reports the conflict and restores the saved order", async ({ page, request }) => {
  const id = await cookingPlan(request);
  await page.goto(`/plans/${id}`);
  const rows = page.getByRole("list", { name: "Recipes in cook order", exact: true }).getByRole("listitem");
  await expect(rows).toHaveText(["1. Apple soup1 serving", "2. Bread1 serving", "3. Curry1 serving"]);
  const current = await (await request.get(`/api/plans/${id}`)).json();
  await savePlan(request, { ...current, name: "Changed elsewhere" });
  await dragByHandle(page, page.getByRole("button", { name: "Move Curry", exact: true }), page.getByRole("button", { name: "Move Apple soup", exact: true }));
  await expect(page.getByRole("alert")).toContainText("This plan changed somewhere else");
  await expect(rows).toHaveText(["1. Apple soup1 serving", "2. Bread1 serving", "3. Curry1 serving"]);
  await expect(page.getByRole("heading", { name: "Changed elsewhere", exact: true })).toBeVisible();
  await page.reload();
  await expect(rows).toHaveText(["1. Apple soup1 serving", "2. Bread1 serving", "3. Curry1 serving"]);
});

test("removing a recipe's last meal takes it off the cook order, and adding it again puts it last", async ({ page, request }) => {
  const mealTypeId = await firstMealTypeId(request);
  const bread = await createRecipe(request, "Bread", 1);
  const apple = await createRecipe(request, "Apple soup", 1);
  const curry = await createRecipe(request, "Curry", 1);
  const plan = await savePlan(request, {
    ...(await createPlan(request, "Cooking")),
    days: [{ label: "Monday", meals: [apple, bread, apple, curry].map(recipeId => ({ recipeId, servings: 1, mealTypeId })) }],
    cookOrder: [bread, apple, curry],
  });
  const cookOrder = async () => (await (await request.get(`/api/plans/${plan.id}`)).json()).cookOrder;
  await page.goto(`/plans/${plan.id}`);
  const tab = (name: string) => page.getByRole("tab", { name, exact: true }).click();
  const rows = page.getByRole("list", { name: "Recipes in cook order", exact: true }).getByRole("listitem");
  async function removeApple() {
    await tab("Days");
    await page.getByText("Monday", { exact: true }).click();
    await page.getByRole("button", { name: "Edit Apple soup", exact: true }).first().click();
    await page.getByRole("button", { name: "Remove meal", exact: true }).click();
    await page.getByRole("group", { name: "Remove meal?" }).getByRole("button", { name: "Remove", exact: true }).click();
    await expect(page.getByRole("dialog")).toBeHidden();
    await tab("Guide");
  }

  await removeApple();
  await expect(rows).toHaveText(["1. Bread1 serving", "2. Apple soup1 serving", "3. Curry1 serving"]);
  expect(await cookOrder()).toEqual([bread, apple, curry]);
  await removeApple();
  await expect(rows).toHaveText(["1. Bread1 serving", "2. Curry1 serving"]);
  expect(await cookOrder()).toEqual([bread, curry]);

  await tab("Days");
  await page.getByText("Monday", { exact: true }).click();
  await page.getByRole("button", { name: "Add meal", exact: true }).click();
  await page.getByRole("button", { name: "Change recipe", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: /^Apple soup/ }).click();
  await page.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await tab("Guide");
  await expect(rows).toHaveText(["1. Bread1 serving", "2. Curry1 serving", "3. Apple soup1 serving"]);
});

test("a day still being saved and repeated drags keep the latest cook order", async ({ page, request }) => {
  const id = await cookingPlan(request);
  await page.goto(`/plans/${id}`);
  const release = await holdSaves(page, id);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByRole("button", { name: "Add day", exact: true }).click();
  await page.getByRole("tab", { name: "Guide", exact: true }).click();
  const rows = page.getByRole("list", { name: "Recipes in cook order", exact: true }).getByRole("listitem");
  const handle = (name: string) => page.getByRole("button", { name: `Move ${name}`, exact: true });
  await expect(rows).toHaveText(["1. Apple soup1 serving", "2. Bread1 serving", "3. Curry1 serving"]);
  await dragByHandle(page, handle("Curry"), handle("Apple soup"));
  await expect(rows).toHaveText(["1. Curry1 serving", "2. Apple soup1 serving", "3. Bread1 serving"]);
  await dragByHandle(page, handle("Bread"), handle("Curry"));
  await expect(rows).toHaveText(["1. Bread1 serving", "2. Curry1 serving", "3. Apple soup1 serving"]);
  release();
  await expect.poll(async () => {
    const { days, cookOrder } = await (await request.get(`/api/plans/${id}`)).json();
    return [days.length, cookOrder.length];
  }).toEqual([2, 3]);
  await expect(rows).toHaveText(["1. Bread1 serving", "2. Curry1 serving", "3. Apple soup1 serving"]);
  await page.reload();
  await expect(rows).toHaveText(["1. Bread1 serving", "2. Curry1 serving", "3. Apple soup1 serving"]);
});

test("a plan with no recipes has an empty cook order", async ({ page, request }) => {
  const plan = await createPlan(request, "Empty");
  await page.goto(`/plans/${plan.id}`);
  await expect(page.getByRole("tabpanel", { name: "Guide" })).toContainText("No recipes in this plan.");
});

test("a cook order reopened during its save shows the last drag, and the next drag keeps it", async ({ page, request }) => {
  const id = await cookingPlan(request);
  await page.goto(`/plans/${id}`);
  const release = await holdSaves(page, id);
  const guide = page.getByRole("tab", { name: "Guide", exact: true });
  await guide.click();
  const rows = page.getByRole("list", { name: "Recipes in cook order", exact: true }).getByRole("listitem");
  const handle = (name: string) => page.getByRole("button", { name: `Move ${name}`, exact: true });
  await dragByHandle(page, handle("Curry"), handle("Apple soup"));
  await expect(rows).toHaveText(["1. Curry1 serving", "2. Apple soup1 serving", "3. Bread1 serving"]);
  // The drag sensor briefly suppresses clicks after drop.
  const macros = page.getByRole("tab", { name: "Macros", exact: true });
  await expect(async () => {
    await macros.click();
    await expect(macros).toHaveAttribute("aria-selected", "true", { timeout: 200 });
  }).toPass();
  await guide.click();
  await expect(rows).toHaveText(["1. Curry1 serving", "2. Apple soup1 serving", "3. Bread1 serving"]);
  await dragByHandle(page, handle("Bread"), handle("Curry"));
  await expect(rows).toHaveText(["1. Bread1 serving", "2. Curry1 serving", "3. Apple soup1 serving"]);
  release();
  const stored = async () => (await (await request.get(`/api/plans/${id}/view`)).json()).guide.recipes.map((recipe: { name: string }) => recipe.name);
  await expect.poll(stored).toEqual(["Bread", "Curry", "Apple soup"]);
  await expect(rows).toHaveText(["1. Bread1 serving", "2. Curry1 serving", "3. Apple soup1 serving"]);
});

test("lifting a recipe closes what is open on it", async ({ page, request }) => {
  const id = await cookingPlan(request);
  await page.goto(`/plans/${id}`);
  const open = page.getByRole("button", { name: "2. Bread", exact: true });
  await open.click();
  await expect(open).toHaveAttribute("aria-expanded", "true");
  await dragByHandle(page, page.getByRole("button", { name: "Move Bread", exact: true }), page.getByRole("button", { name: "Move Apple soup", exact: true }));
  await expect(page.getByRole("list", { name: "Recipes in cook order", exact: true }).getByRole("listitem"))
    .toHaveText(["1. Bread1 serving", "2. Apple soup1 serving", "3. Curry1 serving"]);
  await expect(page.getByRole("button", { name: "1. Bread", exact: true })).toHaveAttribute("aria-expanded", "false");
});
