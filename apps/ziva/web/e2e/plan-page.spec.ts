import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, createRecipe, firstMealTypeId, holdSaves, savePlan, type PlanDocument } from "./plans";
import { installRetryClock, untilRetriesGiveUp } from "./retries";

test("a plan opens its guide, days accordion and cook order", async ({ page, request }) => {
  const recipe = await (await request.post("/api/recipes", { data: { name: "Soup", servings: 2 } })).json();
  const plan = await createPlan(request, "Weekend");
  await savePlan(request, { ...plan, days: [{ label: "Saturday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: recipe.id, servings: 1.5 }] }] });
  await page.goto("/plans");
  await page.getByRole("link", { name: /Weekend/ }).click();
  await expect(page).toHaveURL(new RegExp(`/plans/${plan.id}$`));
  await expect(page.getByRole("tab", { name: "Guide", exact: true })).toHaveAttribute("aria-selected", "true");
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Saturday", { exact: true }).click();
  await expect(page.getByRole("list", { name: "Meals on Saturday" })).toContainText("Soup");
  await expect(page.getByRole("list", { name: "Meals on Saturday" })).toContainText("1.5 servings");
  await page.getByRole("tab", { name: "Cook order", exact: true }).click();
  await expect(page.getByRole("list", { name: "Cook order", exact: true })).toContainText("Soup");
});

test("new plans ask for a name and offer current, rename, duplicate, generate and delete", async ({ page }) => {
  await page.goto("/plans");
  await page.getByRole("button", { name: "New plan", exact: true }).click();
  await page.getByRole("textbox", { name: "Plan name", exact: true }).fill("Sunday cooking");
  await page.getByRole("button", { name: "Create plan", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sunday cooking", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name: "Make current", exact: true }).click();
  await expect(page.getByText("Current plan", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name: "Rename", exact: true }).click();
  await page.getByRole("textbox", { name: "Plan name", exact: true }).fill("Sunday meals");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sunday meals", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name: "Duplicate", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sunday meals (copy)", exact: true })).toBeVisible();
  const copyUrl = page.url();
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name: "Generate grocery list", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "New list", exact: true }).click();
  await expect(page).toHaveURL(/\/groceries\/\d+$/);
  await page.goto(copyUrl);
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name: "Delete", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Delete plan", exact: true }).click();
  await expect(page).toHaveURL(/\/plans$/);
  await expect(page.getByRole("link", { name: /Sunday meals \(copy\)/ })).toHaveCount(0);
});

test("a stale rename is reported and preserves the latest plan", async ({ page, request }) => {
  const plan = await createPlan(request, "Original name");
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name: "Rename", exact: true }).click();
  await page.getByRole("textbox", { name: "Plan name", exact: true }).fill("Device name");
  await savePlan(request, { ...plan, name: "Other device name" });
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("dialog").getByRole("alert")).toContainText("This plan changed somewhere else");
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Other device name", exact: true })).toBeVisible();
});

test("offline plan authoring is disabled with an explanation", async ({ page, request, context }) => {
  const plan = await createPlan(request, "Offline plan");
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await expect(page.getByRole("button", { name: "Rename", exact: true })).toBeEnabled();
  await context.setOffline(true);
  for (const name of ["Make current", "Rename", "Duplicate", "Delete"]) {
    await expect(page.getByRole("button", { name, exact: true })).toBeDisabled();
  }
  // Generating a grocery list works offline, from the device's copy of the plan.
  await expect(page.getByRole("button", { name: "Generate grocery list", exact: true })).toBeEnabled();
  await expect(page.getByRole("dialog")).toContainText("Editing needs the server.");
  await context.setOffline(false);
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  await page.goto("/plans");
  await expect(page.getByRole("button", { name: "New plan", exact: true })).toBeEnabled();
  await context.setOffline(true);
  await expect(page.getByRole("button", { name: "New plan", exact: true })).toBeDisabled();
});

async function planAction(page: Page, name: string) {
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name, exact: true }).click();
}

const heading = (page: Page, name: string) => page.getByRole("heading", { name, exact: true });
const currentPlanId = async (request: APIRequestContext) => (await (await request.get("/api/current-plan")).json()).planId;

test("making a plan current takes the mark off the one that had it, and deleting it leaves none current", async ({ page, request }) => {
  const first = await createPlan(request, "First");
  const second = await createPlan(request, "Second");
  await request.put("/api/current-plan", { data: { planId: second.id } });
  const mark = page.getByText("Current plan", { exact: true });
  await page.goto(`/plans/${first.id}`);
  await expect(heading(page, "First")).toBeVisible();
  await expect(mark).toHaveCount(0);
  await planAction(page, "Make current");
  await expect(mark).toBeVisible();
  expect(await currentPlanId(request)).toBe(first.id);

  await page.getByRole("link", { name: "Plans", exact: true }).click();
  const rows = page.getByRole("list", { name: "Plans", exact: true }).getByRole("listitem");
  await expect(rows).toHaveText([/First.*Current plan/, /^Second/]);
  await rows.last().getByRole("link").click();
  await expect(heading(page, "Second")).toBeVisible();
  await expect(mark).toHaveCount(0);

  await page.goto(`/plans/${first.id}`);
  await planAction(page, "Delete");
  await page.getByRole("dialog").getByRole("button", { name: "Delete plan", exact: true }).click();
  await expect(page.getByText("No current plan. Open any plan to cook from it.")).toBeVisible();
  await expect(rows).toHaveText([/^Second/]);
  expect(await currentPlanId(request)).toBeNull();
});

test("a plan says so when it can't be made current, duplicated or deleted, and stays as it was", async ({ page, request }) => {
  const plan = await createPlan(request, "Week");
  const refuse = { status: 500, contentType: "application/problem+json", body: `{"detail":"Out of disk"}` };
  await page.route("**/api/current-plan", (route) => route.request().method() === "PUT" ? route.fulfill(refuse) : route.continue());
  await page.route("**/api/plans/*/duplicate", (route) => route.fulfill(refuse));
  await page.route(`**/api/plans/${plan.id}`, (route) => route.request().method() === "DELETE" ? route.fulfill(refuse) : route.continue());
  await page.goto(`/plans/${plan.id}`);
  const sheet = page.getByRole("dialog");
  for (const action of ["Make current", "Duplicate"]) {
    await planAction(page, action);
    await expect(sheet.getByRole("alert")).toHaveText("Out of disk");
    await expect(sheet.getByRole("button", { name: action, exact: true })).toBeEnabled();
    await sheet.getByRole("button", { name: "Cancel", exact: true }).click();
  }
  await planAction(page, "Delete");
  await sheet.getByRole("button", { name: "Delete plan", exact: true }).click();
  await expect(sheet.getByRole("alert")).toHaveText("Out of disk");
  await sheet.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(heading(page, "Week")).toBeVisible();
  await expect(page.getByText("Current plan", { exact: true })).toHaveCount(0);
});

test("a duplicate has the plan's days, meals and cook order, isn't current and is renamed on its own", async ({ page, request }) => {
  const mealTypeId = await firstMealTypeId(request);
  const soup = await createRecipe(request, "Soup", 2);
  const stew = await createRecipe(request, "Stew", 3);
  const plan = await savePlan(request, {
    ...(await createPlan(request, "Week 45")),
    days: [
      { label: "Monday", meals: [{ mealTypeId, recipeId: soup, servings: 2 }] },
      { label: "Tuesday", meals: [{ mealTypeId, recipeId: stew, servings: 3 }, { mealTypeId, recipeId: null, placeholderName: "Toast", servings: 1.5 }] },
    ],
    cookOrder: [stew, soup],
  });
  await request.put("/api/current-plan", { data: { planId: plan.id } });
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name: "Duplicate", exact: true }).dblclick();
  await expect(heading(page, "Week 45 (copy)")).toBeVisible();
  await expect(page.getByText("Current plan", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("list", { name: "Recipes in cook order" }).getByRole("button")).toHaveText([/^1\. Stew/, /^2\. Soup/]);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Tuesday", { exact: true }).click();
  await expect(page.getByRole("list", { name: "Meals on Tuesday" }).getByRole("listitem")).toHaveText([/Stew/, /Toast/]);

  await planAction(page, "Rename");
  await page.getByRole("textbox", { name: "Plan name", exact: true }).fill("Week 46");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(heading(page, "Week 46")).toBeVisible();
  // One copy, from a double tap.
  const plans: { name: string }[] = await (await request.get("/api/plans")).json();
  expect(plans.map(({ name }) => name).sort()).toEqual(["Week 45", "Week 46"]);
});

test("duplicating waits for a change still being saved, so the copy has it", async ({ page, request }) => {
  const plan = await createPlan(request, "Week 45");
  const release = await holdSaves(page, plan.id);
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByRole("button", { name: "Add day", exact: true }).click();
  await planAction(page, "Duplicate");
  release();
  await expect(heading(page, "Week 45 (copy)")).toBeVisible();
  const copy: PlanDocument = await (await request.get(`/api/plans/${new URL(page.url()).pathname.split("/").at(-1)}`)).json();
  expect(copy.days.map(({ label }) => label)).toEqual(["Monday"]);
});

test("a plan needs a name, can be renamed again and again, and is kept when its deletion is cancelled", async ({ page }) => {
  await page.goto("/plans");
  await page.getByRole("button", { name: "New plan", exact: true }).click();
  const name = page.getByRole("textbox", { name: "Plan name", exact: true });
  await name.fill("   ");
  await expect(page.getByRole("button", { name: "Create plan", exact: true })).toBeDisabled();
  await name.fill("Week");
  await page.getByRole("button", { name: "Create plan", exact: true }).click();
  await expect(heading(page, "Week")).toBeVisible();
  for (const next of ["Once", "Twice"]) {
    await planAction(page, "Rename");
    await name.fill("  ");
    await expect(page.getByRole("button", { name: "Save", exact: true })).toBeDisabled();
    await name.fill(next);
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(heading(page, next)).toBeVisible();
    await expect(page.getByRole("alert")).toHaveCount(0);
  }
  await planAction(page, "Delete");
  await page.getByRole("dialog").getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.reload();
  await expect(heading(page, "Twice")).toBeVisible();
});

test("a plan deleted elsewhere says it doesn't exist, when opened and when changed", async ({ page, request }) => {
  const plan = await createPlan(request, "Gone");
  await page.goto(`/plans/${plan.id}`);
  await planAction(page, "Rename");
  await page.getByRole("textbox", { name: "Plan name", exact: true }).fill("Too late");
  await request.delete(`/api/plans/${plan.id}`);
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(heading(page, "Plan not found")).toBeVisible();
  await page.reload();
  await expect(heading(page, "Plan not found")).toBeVisible();
});

// The service worker reads these too, so its requests are failed as well.
for (const [what, path, message] of [
  ["the current plan", "**/api/current-plan", "Couldn't load the current plan."],
  ["the prep guide", "**/api/plans/*/view", "Couldn't load the prep guide."],
] as const) {
  test(`a plan says so when ${what} can't be loaded`, async ({ page, context, request }) => {
    const plan = await createPlan(request, "Week");
    await context.route(path, (route) => route.abort());
    await installRetryClock(page);
    await page.goto(`/plans/${plan.id}`);
    await untilRetriesGiveUp(page, page.getByRole("alert"), message);
    await expect(heading(page, "Week")).toBeVisible();
  });
}

test("Plans says so when the plans can't be loaded", async ({ page, context }) => {
  await context.route("**/api/plans", (route) => route.abort());
  await installRetryClock(page);
  await page.goto("/plans");
  await untilRetriesGiveUp(page, page.getByRole("alert"), "Couldn't load plans.");
});

test("the guide's warnings follow the plan as it is edited", async ({ page, request }) => {
  const mealTypeId = await firstMealTypeId(request);
  const stew = await createRecipe(request, "Stew", 4);
  const plan = await savePlan(request, { ...(await createPlan(request, "Week")), days: [{ label: "Monday", meals: [{ mealTypeId, recipeId: stew, servings: 4 }] }] });
  await page.goto(`/plans/${plan.id}`);
  const row = page.getByRole("list", { name: "Recipes in cook order" }).getByRole("listitem");
  await expect(row).toHaveText("1. Stew4 servings");
  await expect(page.getByRole("list", { name: "Plan warnings" })).toHaveCount(0);

  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Monday", { exact: true }).click();
  const sheet = page.getByRole("dialog");
  await page.getByRole("button", { name: "Edit Stew", exact: true }).click();
  await sheet.getByLabel("Servings").fill("3");
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(sheet).toBeHidden();
  await page.getByRole("button", { name: "Add meal", exact: true }).click();
  await sheet.getByLabel("Placeholder name").fill("Takeaway");
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(sheet).toBeHidden();

  await page.getByRole("tab", { name: "Guide", exact: true }).click();
  await expect(row).toHaveText("1. Stew3 servings Leftovers");
  await expect(page.getByRole("list", { name: "Plan warnings" })).toHaveText('placeholder meal "Takeaway" has no recipe');
  await row.getByRole("button", { name: "1. Stew", exact: true }).click();
  await expect(page.getByRole("list", { name: "Warnings for Stew" })).toContainText("total servings (3) is not a multiple of the recipe's servings (4)");
});
