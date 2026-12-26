import { expect, type Locator, type APIRequestContext } from "@playwright/test";
import { dragByHandle } from "./drag";
import { test } from "./own-server";
import { createPlan, createRecipe, firstMealTypeId, holdSaves, savePlan } from "./plans";

async function setup(request: APIRequestContext) {
  const apple = await createRecipe(request, "Apple soup", 1);
  const bread = await createRecipe(request, "Bread", 1);
  const curry = await createRecipe(request, "Curry", 1);
  const mealTypeId = await firstMealTypeId(request);
  const plan = await createPlan(request, "Cooking");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [apple, bread, curry].map(recipeId => ({ recipeId, servings: 1, mealTypeId })) }] });
  return plan.id;
}

test("handle drag saves cook order for the guide", async ({ page, request }) => {
  const id = await setup(request);
  await page.goto(`/plans/${id}`);
  await page.getByRole("tab", { name: "Cook order", exact: true }).click();
  const rows = page.getByRole("list", { name: "Cook order", exact: true }).getByRole("listitem");
  await expect(rows).toHaveText(["1. Apple soup", "2. Bread", "3. Curry"]);
  const saved = page.waitForResponse(response => response.url().endsWith(`/api/plans/${id}`) && response.request().method() === "PUT");
  await dragByHandle(page, page.getByRole("button", { name: "Move Curry", exact: true }), page.getByRole("button", { name: "Move Apple soup", exact: true }));
  await expect(rows).toHaveText(["1. Curry", "2. Apple soup", "3. Bread"]);
  expect((await saved).ok()).toBeTruthy();
  // The drag sensor briefly suppresses clicks after drop.
  await expect(async () => {
    const tab = page.getByRole("tab", { name: "Guide", exact: true });
    await tab.click();
    await expect(tab).toHaveAttribute("aria-selected", "true", { timeout: 200 });
  }).toPass();
  const guide = page.getByRole("list", { name: "Recipes in cook order" });
  await expect(guide.getByRole("listitem").first()).toHaveText("1. Curry1 serving");
  await page.reload();
  await expect(guide.getByRole("listitem").first()).toHaveText("1. Curry1 serving");
});

test.describe("touch cook order", () => {
  test.use({ hasTouch: true });
  test("touch dragging starts from the handle, persists and is disabled offline", async ({ page, request, context }) => {
    const id = await setup(request);
    await page.goto(`/plans/${id}`);
    await page.getByRole("tab", { name: "Cook order", exact: true }).click();
    const rows = page.getByRole("list", { name: "Cook order", exact: true }).getByRole("listitem");
    await expect(rows).toHaveText(["1. Apple soup", "2. Bread", "3. Curry"]);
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
    await expect(rows).toHaveText(["1. Apple soup", "2. Bread", "3. Curry"]);
    const handle = page.getByRole("button", { name: "Move Curry", exact: true });
    await expect(handle).toHaveCSS("touch-action", "none");
    const saved = page.waitForResponse(response => response.url().endsWith(`/api/plans/${id}`) && response.request().method() === "PUT");
    await touchDrag(handle, page.getByRole("button", { name: "Move Apple soup", exact: true }));
    await expect(rows).toHaveText(["1. Curry", "2. Apple soup", "3. Bread"]);
    expect((await saved).ok()).toBeTruthy();
    await page.reload();
    await page.getByRole("tab", { name: "Cook order", exact: true }).click();
    await expect(rows).toHaveText(["1. Curry", "2. Apple soup", "3. Bread"]);
    await context.setOffline(true);
    await expect(handle).toBeDisabled();
    await expect(page.getByRole("main").getByText("Editing needs the server.", { exact: true })).toBeVisible();
  });
});

test("a failed cook order save reports the conflict and restores the saved order", async ({ page, request }) => {
  const id = await setup(request);
  await page.goto(`/plans/${id}`);
  await page.getByRole("tab", { name: "Cook order", exact: true }).click();
  const rows = page.getByRole("list", { name: "Cook order", exact: true }).getByRole("listitem");
  await expect(rows).toHaveText(["1. Apple soup", "2. Bread", "3. Curry"]);
  const current = await (await request.get(`/api/plans/${id}`)).json();
  await savePlan(request, { ...current, name: "Changed elsewhere" });
  await dragByHandle(page, page.getByRole("button", { name: "Move Curry", exact: true }), page.getByRole("button", { name: "Move Apple soup", exact: true }));
  await expect(page.getByRole("alert")).toContainText("This plan changed somewhere else");
  await expect(rows).toHaveText(["1. Apple soup", "2. Bread", "3. Curry"]);
  await expect(page.getByRole("heading", { name: "Changed elsewhere", exact: true })).toBeVisible();
  await page.reload();
  await page.getByRole("tab", { name: "Cook order", exact: true }).click();
  await expect(rows).toHaveText(["1. Apple soup", "2. Bread", "3. Curry"]);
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
  const rows = page.getByRole("list", { name: "Cook order", exact: true }).getByRole("listitem");
  async function removeApple() {
    await tab("Days");
    await page.getByText("Monday", { exact: true }).click();
    await page.getByRole("button", { name: "Edit Apple soup", exact: true }).first().click();
    await page.getByRole("button", { name: "Remove meal", exact: true }).click();
    await page.getByRole("group", { name: "Remove meal?" }).getByRole("button", { name: "Remove", exact: true }).click();
    await expect(page.getByRole("dialog")).toBeHidden();
    await tab("Cook order");
  }

  await removeApple();
  await expect(rows).toHaveText(["1. Bread", "2. Apple soup", "3. Curry"]);
  expect(await cookOrder()).toEqual([bread, apple, curry]);
  await removeApple();
  await expect(rows).toHaveText(["1. Bread", "2. Curry"]);
  expect(await cookOrder()).toEqual([bread, curry]);

  await tab("Days");
  await page.getByText("Monday", { exact: true }).click();
  await page.getByRole("button", { name: "Add meal", exact: true }).click();
  await page.getByRole("button", { name: "Change recipe", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: /^Apple soup/ }).click();
  await page.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await tab("Cook order");
  await expect(rows).toHaveText(["1. Bread", "2. Curry", "3. Apple soup"]);
});

test("a day still being saved and repeated drags keep the latest cook order", async ({ page, request }) => {
  const id = await setup(request);
  await page.goto(`/plans/${id}`);
  const release = await holdSaves(page, id);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByRole("button", { name: "Add day", exact: true }).click();
  await page.getByRole("tab", { name: "Cook order", exact: true }).click();
  const rows = page.getByRole("list", { name: "Cook order", exact: true }).getByRole("listitem");
  const handle = (name: string) => page.getByRole("button", { name: `Move ${name}`, exact: true });
  await expect(rows).toHaveText(["1. Apple soup", "2. Bread", "3. Curry"]);
  await dragByHandle(page, handle("Curry"), handle("Apple soup"));
  await expect(rows).toHaveText(["1. Curry", "2. Apple soup", "3. Bread"]);
  await dragByHandle(page, handle("Bread"), handle("Curry"));
  await expect(rows).toHaveText(["1. Bread", "2. Curry", "3. Apple soup"]);
  release();
  await expect.poll(async () => {
    const { days, cookOrder } = await (await request.get(`/api/plans/${id}`)).json();
    return [days.length, cookOrder.length];
  }).toEqual([2, 3]);
  await expect(rows).toHaveText(["1. Bread", "2. Curry", "3. Apple soup"]);
  await page.reload();
  await page.getByRole("tab", { name: "Cook order", exact: true }).click();
  await expect(rows).toHaveText(["1. Bread", "2. Curry", "3. Apple soup"]);
});

test("a plan with no recipes has an empty cook order", async ({ page, request }) => {
  const plan = await createPlan(request, "Empty");
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Cook order", exact: true }).click();
  await expect(page.getByRole("tabpanel", { name: "Cook order" })).toContainText("No recipes in this plan.");
});

test("a cook order reopened during its save shows the last drag, and the next drag keeps it", async ({ page, request }) => {
  const id = await setup(request);
  await page.goto(`/plans/${id}`);
  const release = await holdSaves(page, id);
  const cookOrder = page.getByRole("tab", { name: "Cook order", exact: true });
  await cookOrder.click();
  const rows = page.getByRole("list", { name: "Cook order", exact: true }).getByRole("listitem");
  const handle = (name: string) => page.getByRole("button", { name: `Move ${name}`, exact: true });
  await dragByHandle(page, handle("Curry"), handle("Apple soup"));
  await expect(rows).toHaveText(["1. Curry", "2. Apple soup", "3. Bread"]);
  // The drag sensor briefly suppresses clicks after drop.
  const macros = page.getByRole("tab", { name: "Macros", exact: true });
  await expect(async () => {
    await macros.click();
    await expect(macros).toHaveAttribute("aria-selected", "true", { timeout: 200 });
  }).toPass();
  await cookOrder.click();
  await expect(rows).toHaveText(["1. Curry", "2. Apple soup", "3. Bread"]);
  await dragByHandle(page, handle("Bread"), handle("Curry"));
  await expect(rows).toHaveText(["1. Bread", "2. Curry", "3. Apple soup"]);
  release();
  const stored = async () => (await (await request.get(`/api/plans/${id}/view`)).json()).guide.recipes.map((recipe: { name: string }) => recipe.name);
  await expect.poll(stored).toEqual(["Bread", "Curry", "Apple soup"]);
  await expect(rows).toHaveText(["1. Bread", "2. Curry", "3. Apple soup"]);
});
