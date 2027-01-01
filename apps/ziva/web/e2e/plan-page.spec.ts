import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, createRecipe, firstMealTypeId, holdSaves, savePlan, type PlanDocument } from "./plans";
import { installRetryClock, untilRetriesGiveUp } from "./retries";

test("offline plan authoring is disabled with an explanation", async ({ page, request, context }) => {
  const plan = await createPlan(request, "Offline plan");
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await expect(page.getByRole("button", { name: "Rename", exact: true })).toBeEnabled();
  await context.setOffline(true);
  for (const name of ["Rename", "Duplicate", "Delete"]) {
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

test("a plan opens without any mark on it, and deleting it from its page leaves the others listed", async ({ page, request }) => {
  const first = await createPlan(request, "First");
  await createPlan(request, "Second");
  await page.goto(`/plans/${first.id}`);
  await expect(heading(page, "First")).toBeVisible();
  await expect(page.getByText(/current plan/i)).toHaveCount(0);

  await planAction(page, "Delete");
  await page.getByRole("dialog").getByRole("button", { name: "Delete plan", exact: true }).click();
  const rows = page.getByRole("list", { name: "Plans", exact: true }).getByRole("listitem");
  await expect(rows).toHaveText([/^Second/]);
  const plans: { name: string }[] = await (await request.get("/api/plans")).json();
  expect(plans.map(({ name }) => name)).toEqual(["Second"]);
});

test("a plan says so when it can't be duplicated or deleted, and stays as it was", async ({ page, request }) => {
  const plan = await createPlan(request, "Week");
  const refuse = { status: 500, contentType: "application/problem+json", body: `{"detail":"Out of disk"}` };
  await page.route("**/api/plans/*/duplicate", (route) => route.fulfill(refuse));
  await page.route(`**/api/plans/${plan.id}`, (route) => route.request().method() === "DELETE" ? route.fulfill(refuse) : route.continue());
  await page.goto(`/plans/${plan.id}`);
  const sheet = page.getByRole("dialog");
  await planAction(page, "Duplicate");
  await expect(sheet.getByRole("alert")).toHaveText("Out of disk");
  await expect(sheet.getByRole("button", { name: "Duplicate", exact: true })).toBeEnabled();
  await sheet.getByRole("button", { name: "Cancel", exact: true }).click();
  await planAction(page, "Delete");
  await sheet.getByRole("button", { name: "Delete plan", exact: true }).click();
  await expect(sheet.getByRole("alert")).toHaveText("Out of disk");
  await sheet.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(heading(page, "Week")).toBeVisible();
});

test("a duplicate has the plan's days, meals and cook order, and is renamed on its own", async ({ page, request }) => {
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
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name: "Duplicate", exact: true }).dblclick();
  await expect(heading(page, "Week 45 (copy)")).toBeVisible();
  // The rows' own buttons: the grips beside them are named "Move ...".
  await expect(page.getByRole("list", { name: "Recipes in cook order" }).getByRole("button", { name: /^\d+\. / })).toHaveText([/^1\. Stew/, /^2\. Soup/]);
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
