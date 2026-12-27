import { violations } from "./axe";
import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { createPlan, savePlan, type PlanDocument } from "./plans";
import { test } from "./own-server";

// Saturday 5 December 2026, in the device's own time zone.
const today = new Date(2026, 11, 5, 9, 30);

test.use({ locale: "en-US" });

// The seeded meal types of a fresh database.
const lunch = 2;
const dinner = 3;
const snack = 4;

// Prep week, the current plan: chili for lunch and a placeholder snack on
// Monday, and chili for dinner on Tuesday. An older plan is listed after it.
async function prepWeek(request: APIRequestContext) {
  const created = await request.post("/api/recipes", { data: { name: "Chili con carne", servings: 4, macroOverride: { calories: 500, protein: 30, carbs: 40, fat: 20 } } });
  const { id: chili } = (await created.json()) as { id: number };
  const plan = await createPlan(request, "Prep week");
  await savePlan(request, {
    ...plan,
    days: [
      { label: "Mon", meals: [
        { mealTypeId: lunch, recipeId: chili, servings: 1.5 },
        { mealTypeId: snack, recipeId: null, placeholderName: "Eat out", servings: 1 },
      ] },
      { label: "Tue", meals: [{ mealTypeId: dinner, recipeId: chili, servings: 2 }] },
    ],
  });
  await request.put("/api/current-plan", { data: { planId: plan.id } });
  // Edited last, so only being current puts Prep week first.
  const older = await createPlan(request, "Older plan");
  await savePlan(request, { ...older, days: [{ label: "", meals: [] }] });
  return plan.id;
}

function mealType(page: Page, name: string) {
  return page.getByRole("region", { name });
}

async function openCopySheet(page: Page) {
  await page.getByRole("button", { name: "Add plan" }).click();
  const sheet = page.getByRole("dialog", { name: "Add plan" });
  const plans = sheet.getByRole("list", { name: "Plans" }).getByRole("listitem");
  await expect(plans.first()).toContainText("Current plan");
  await expect(plans.first()).toContainText("Prep week");
  await expect(plans.nth(1)).toContainText("Older plan");
  await plans.first().getByRole("button", { name: "Prep week" }).click();
  return sheet;
}

test("one plan day is copied onto a chosen date, as entries that show the plan's name", async ({ page, request }) => {
  await prepWeek(request);
  await page.clock.setFixedTime(today);
  await page.goto("/intake");

  const sheet = await openCopySheet(page);
  // The whole plan comes first and is chosen; one day is the other choice.
  await expect(sheet.getByRole("group", { name: "What to add" }).getByRole("button")).toHaveCount(2);
  await expect(sheet.getByRole("group", { name: "What to add" }).getByRole("button").first()).toHaveAccessibleName("The whole plan (2 days)");
  await expect(sheet.getByRole("button", { name: "The whole plan (2 days)" })).toHaveAttribute("aria-pressed", "true");
  await sheet.getByRole("button", { name: "One day" }).click();
  await sheet.getByRole("combobox", { name: "Plan day" }).click();
  await page.getByRole("option", { name: "Day 2 · Tue" }).click();
  await expect(sheet.getByLabel("Onto date")).toHaveValue("2026-12-05");
  await sheet.getByLabel("Onto date").fill("2026-12-06");
  expect(await violations(page, "[role=dialog]")).toEqual([]);
  await sheet.getByRole("button", { name: "Add day" }).click();
  await expect(sheet).toBeHidden();

  // The day it went onto opens, with the plan's meal in the same meal type.
  await expect(page).toHaveURL(/\/intake\/2026-12-06$/);
  await expect(page.getByRole("heading", { name: "Sunday, December 6, 2026" })).toBeVisible();
  const entry = mealType(page, "Dinner").getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Chili con carne/ }) });
  await expect(entry).toHaveText("Chili con carne2 servings · 1000 kcal · P 60 · F 40 · C 80 · From Prep week");
  await expect(mealType(page, "Day totals")).toContainText("1,000 kcal");

  // Today got nothing.
  await page.getByRole("link", { name: "Today", exact: true }).click();
  await expect(page).toHaveURL(/\/intake$/);
  await expect(mealType(page, "Day totals")).toContainText("0 kcal");
});

test("a whole plan is copied onto consecutive dates, and a copied placeholder waits for its kcal", async ({ page, request }) => {
  await prepWeek(request);
  await page.clock.setFixedTime(today);
  await page.goto("/intake");

  const sheet = await openCopySheet(page);
  await sheet.getByLabel("Start date").fill("2026-12-07");
  await expect(sheet.getByText("Day 1 goes onto Monday, December 7, 2026, and the last day onto Tuesday, December 8, 2026.")).toBeVisible();
  await sheet.getByRole("button", { name: "Add plan" }).click();
  await expect(sheet).toBeHidden();

  await expect(page).toHaveURL(/\/intake\/2026-12-07$/);
  await expect(mealType(page, "Lunch").getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Chili con carne/ }) }))
    .toHaveText("Chili con carne1.5 servings · 750 kcal · P 45 · F 30 · C 60 · From Prep week");
  const placeholder = mealType(page, "Snack").getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Eat out/ }) });
  await expect(placeholder).toHaveText("Eat outNeeds kcal: adds nothing · From Prep week");
  await expect(mealType(page, "Day totals")).toContainText("750 kcal");

  // Fill in what the placeholder was.
  await placeholder.getByRole("button").click();
  const edit = page.getByRole("dialog", { name: "Edit entry" });
  await expect(edit.getByText("Eat out has no kcal yet, so it adds nothing. Type its kcal.")).toBeVisible();
  await expect(edit.getByLabel("Name")).toHaveValue("Eat out");
  await expect(edit.getByLabel("Calories (kcal)")).toHaveValue("");
  await expect(edit.getByLabel("Calories (kcal)")).toBeFocused();
  await edit.getByLabel("Calories (kcal)").fill("650");
  await edit.getByRole("button", { name: "Save entry" }).click();
  await expect(edit).toBeHidden();
  await expect(placeholder).toHaveText("Eat out650 kcal · P 0 · F 0 · C 0 · From Prep week");
  await expect(mealType(page, "Day totals")).toContainText("1,400 kcal");

  // Day 2 went onto the next date.
  await page.getByRole("link", { name: /^Tue/ }).click();
  await expect(page).toHaveURL(/\/intake\/2026-12-08$/);
  await expect(mealType(page, "Dinner").getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Chili con carne/ }) })).toContainText("2 servings · 1000 kcal");
  await expect(mealType(page, "Lunch").getByRole("list")).toBeHidden();
});

test("copying onto a day that already has entries adds to them", async ({ page, request }) => {
  await prepWeek(request);
  await request.post("/api/intake-days/2026-12-05/entries", { data: { mealTypeId: lunch, name: "Soup", calories: 200 } });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  await expect(mealType(page, "Lunch").getByRole("button", { name: /^Soup/ })).toBeVisible();

  const sheet = await openCopySheet(page);
  await sheet.getByRole("button", { name: "One day" }).click();
  await expect(sheet.getByRole("combobox", { name: "Plan day" })).toHaveText("Day 1 · Mon");
  await sheet.getByRole("button", { name: "Add day" }).click();
  await expect(sheet).toBeHidden();

  await expect(page).toHaveURL(/\/intake$/);
  const entries = mealType(page, "Lunch").getByRole("list", { name: "Lunch entries" }).getByRole("listitem");
  await expect(entries).toHaveCount(2);
  await expect(entries.nth(0)).toContainText("Soup");
  await expect(entries.nth(1)).toContainText("Chili con carne");
  await expect(mealType(page, "Day totals")).toContainText("950 kcal");
});

test("the chosen plan day is copied wherever it is by then, and one that is gone gives way to the plan's days now", async ({ page, request }) => {
  const id = await prepWeek(request);
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  const sheet = await openCopySheet(page);
  await sheet.getByRole("button", { name: "One day" }).click();
  await sheet.getByRole("combobox", { name: "Plan day" }).click();
  await page.getByRole("option", { name: "Day 2 · Tue" }).click();

  const read = async (): Promise<PlanDocument> => (await request.get(`/api/plans/${id}`)).json();
  const plan = await read();
  await savePlan(request, { ...plan, days: [{ label: "Rest", meals: [] }, ...plan.days.slice(0, 1)] });
  await sheet.getByRole("button", { name: "Add day" }).click();
  await expect(sheet.getByText("Choose a day of the plan.")).toBeVisible();
  await sheet.getByRole("combobox", { name: "Plan day" }).click();
  await page.getByRole("option", { name: "Day 2 · Mon" }).click();

  // Mon goes first again after it was chosen.
  const moved = await read();
  await savePlan(request, { ...moved, days: moved.days.toReversed() });
  await sheet.getByRole("button", { name: "Add day" }).click();
  await expect(sheet).toBeHidden();
  await expect(mealType(page, "Lunch").getByRole("button", { name: /^Chili con carne/ })).toBeVisible();
});
