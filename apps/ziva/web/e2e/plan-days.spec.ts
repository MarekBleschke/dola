import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { dragByKeyboard, liftOver } from "./drag";
import { test } from "./own-server";
import { createPlan, createRecipe, firstMealTypeId, holdSaves, savePlan, type PlanDocument } from "./plans";

test("meal sheets edit and copy meals and manage days", async ({ page, request }) => {
  const recipe = await (await request.post("/api/recipes", { data: { name: "Soup", servings: 2 } })).json();
  const plan = await createPlan(request, "Device days");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: recipe.id, servings: 1 }] }, { label: "Tuesday", meals: [] }] });
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Monday", { exact: true }).click();
  await page.getByRole("button", { name: "Edit Soup", exact: true }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("button", { name: "Change recipe", exact: true }).click();
  await sheet.getByRole("button", { name: "Use a placeholder", exact: true }).click();
  await sheet.getByLabel("Placeholder name").fill("Lunch out");
  await sheet.getByLabel("Servings").fill("1.5");
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
  await page.getByRole("button", { name: "Edit Lunch out", exact: true }).click();
  await sheet.getByLabel("Tuesday", { exact: true }).check();
  await sheet.getByRole("button", { name: "Copy meal", exact: true }).click();
  await expect(sheet).toBeHidden();
  await page.getByText("Tuesday", { exact: true }).click();
  await expect(page.getByRole("list", { name: "Meals on Tuesday" })).toContainText("Lunch out");
  await page.getByRole("button", { name: "Duplicate Tuesday", exact: true }).click();
  await expect(page.getByText("Tuesday", { exact: true })).toHaveCount(2);
  await page.getByText("Tuesday", { exact: true }).last().click();
  await page.getByRole("button", { name: "Delete Tuesday", exact: true }).last().click();
  await sheet.getByRole("button", { name: "Delete day", exact: true }).click();
  await page.getByRole("button", { name: "Add day", exact: true }).click();
  await expect(page.getByRole("button", { name: "Wednesday", exact: true })).toBeVisible();
  await expect.poll(async () => (await (await request.get(`/api/plans/${plan.id}`)).json()).days.length).toBe(3);
  await page.reload();
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await expect(page.getByRole("button", { name: "Wednesday", exact: true })).toBeVisible();
  for (const day of ["Monday", "Tuesday"]) {
    await page.getByText(day, { exact: true }).click();
    await expect(page.getByRole("list", { name: `Meals on ${day}` }).getByRole("button", { name: "Edit Lunch out", exact: true })).toBeVisible();
  }
  const tuesday = page.getByRole("list", { name: "Meals on Tuesday" });
  await tuesday.getByRole("button", { name: "Edit Lunch out", exact: true }).click();
  const remove = sheet.getByRole("button", { name: "Remove meal", exact: true });
  const confirmation = sheet.getByRole("group", { name: "Remove meal?" });
  await remove.click();
  await confirmation.getByRole("button", { name: "Keep meal" }).click();
  await expect(remove).toBeFocused();
  await remove.click();
  await confirmation.getByRole("button", { name: "Remove", exact: true }).click();
  await expect(sheet).toBeHidden();
  await expect(tuesday.getByRole("listitem")).toHaveCount(0);
});

test("stale day removal stays in its sheet with the latest server plan", async ({ page, request }) => {
  const plan = await createPlan(request, "Stale days");
  const stored = await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [] }] });
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Monday", { exact: true }).click();
  await page.getByRole("button", { name: "Delete Monday", exact: true }).click();
  await savePlan(request, { ...stored, days: [{ label: "Other device day", meals: [] }] });
  await page.getByRole("dialog").getByRole("button", { name: "Delete day", exact: true }).click();
  await expect(page.getByRole("dialog").getByRole("alert")).toContainText("This plan changed somewhere else");
  await page.getByRole("dialog").getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(page.getByText("Other device day", { exact: true })).toBeVisible();
});

test("a stale meal save reports the conflict and editing resumes from the latest meal", async ({ page, request }) => {
  const plan = await createPlan(request, "Stale meal");
  const mealTypeId = await firstMealTypeId(request);
  const stored = await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId, recipeId: null, placeholderName: "Original lunch", servings: 1 }] }] });
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Monday", { exact: true }).click();
  await page.getByRole("button", { name: "Edit Original lunch", exact: true }).click();
  await page.getByLabel("Placeholder name").fill("Device lunch");
  await savePlan(request, { ...stored, days: stored.days.map(day => ({ ...day, meals: day.meals.map(meal => ({ ...meal, placeholderName: "Other lunch", servings: 2 })) })) });
  await page.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(page.getByRole("dialog").getByRole("alert")).toContainText("This plan changed somewhere else");
  await expect(page.getByRole("button", { name: "Save meal", exact: true })).toBeDisabled();
  await page.getByRole("dialog").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.getByRole("button", { name: "Edit Other lunch", exact: true }).click();
  await page.getByLabel("Placeholder name").fill("Device lunch");
  await page.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByRole("list", { name: "Meals on Monday" })).toContainText("Device lunch");
  await page.reload();
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Monday", { exact: true }).click();
  await expect(page.getByRole("list", { name: "Meals on Monday" })).toContainText("Device lunch");
});

test("long meal sheets scroll inside a narrow viewport and disable offline saves", async ({ page, request, context }) => {
  const plan = await createPlan(request, "Long plan");
  const mealTypeId = await firstMealTypeId(request);
  await savePlan(request, { ...plan, days: Array.from({ length: 24 }, (_, index) => ({ label: `Day ${index + 1}`, meals: index === 0 ? [{ mealTypeId, recipeId: null, placeholderName: "Lunch", servings: 1 }] : [] })) });
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Day 1", { exact: true }).click();
  await page.getByRole("button", { name: "Edit Lunch", exact: true }).click();
  const sheet = page.getByRole("dialog");
  const box = await sheet.boundingBox();
  if (!box) throw new Error("meal sheet must be visible");
  expect(box.x).toBeGreaterThanOrEqual(0);
  expect(box.width).toBeLessThanOrEqual(page.viewportSize()?.width ?? 0);
  expect(box.height).toBeLessThanOrEqual(760);
  await expect.poll(() => sheet.evaluate(element => element.scrollHeight > element.clientHeight)).toBe(true);
  await sheet.getByLabel("Day 24", { exact: true }).check();
  await expect(sheet.getByRole("button", { name: "Copy meal", exact: true })).toBeEnabled();
  await context.setOffline(true);
  await expect(sheet.getByRole("button", { name: "Copy meal", exact: true })).toBeDisabled();
  await expect(sheet.getByRole("button", { name: "Save meal", exact: true })).toBeDisabled();
  await context.setOffline(false);
  await sheet.getByRole("button", { name: "Cancel", exact: true }).click();
});

test("a stale plan action refreshes days already open in the editor", async ({ page, request }) => {
  const plan = await createPlan(request, "Before rename");
  const stored = await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [] }] });
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name: "Rename", exact: true }).click();
  await page.getByLabel("Plan name", { exact: true }).fill("Device rename");
  await savePlan(request, { ...stored, days: [{ label: "Other device day", meals: [] }] });
  await page.getByRole("dialog").getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("dialog").getByRole("alert")).toContainText("This plan changed somewhere else");
  await page.getByRole("dialog").getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(page.getByText("Other device day", { exact: true })).toBeVisible();
});

type Day = PlanDocument["days"][number];
type Meal = Day["meals"][number];

async function planWith(request: APIRequestContext, ...days: [label: string, meals?: Meal[]][]) {
  return savePlan(request, { ...(await createPlan(request, "Week")), days: days.map(([label, meals = []]) => ({ label, meals })) });
}

async function storedWithIds(request: APIRequestContext, id: number): Promise<Day[]> {
  return (await (await request.get(`/api/plans/${id}`)).json()).days;
}

const withoutIds = (days: Day[]): Day[] => days.map(({ label, meals }) => ({
  label, meals: meals.map(({ mealTypeId, recipeId, placeholderName, servings }) => ({ mealTypeId, recipeId, placeholderName, servings })),
}));

const storedDays = async (request: APIRequestContext, id: number) => withoutIds(await storedWithIds(request, id));

const storedLabels = async (request: APIRequestContext, id: number) => (await storedDays(request, id)).map(({ label }) => label);

async function openDays(page: Page, id: number) {
  await page.goto(`/plans/${id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await expect(page.getByRole("button", { name: "Add day", exact: true })).toBeVisible();
}

const days = (page: Page) => page.getByRole("list", { name: "Days", exact: true }).locator(":scope > li > div > button[aria-expanded]");
const openDay = (page: Page, label: string) => page.getByRole("button", { name: label, exact: true }).click();
const addDay = (page: Page) => page.getByRole("button", { name: "Add day", exact: true }).click();
const mealsOn = (page: Page, day: string) => page.getByRole("list", { name: `Meals on ${day}` }).getByRole("button");

async function mealTypeIds(request: APIRequestContext) {
  const types: { id: number; name: string }[] = await (await request.get("/api/meal-types")).json();
  return (name: string) => {
    const type = types.find((candidate) => candidate.name === name);
    if (!type) throw new Error(`no meal type is called ${name}`);
    return type.id;
  };
}

const placeholder = (mealTypeId: number, placeholderName: string, servings = 1): Meal => ({ mealTypeId, recipeId: null, placeholderName, servings });

test("added days follow the weekdays, and days added in quick succession are all kept", async ({ page, request }) => {
  const plan = await createPlan(request, "Week");
  await openDays(page, plan.id);
  const release = await holdSaves(page, plan.id);
  await addDay(page);
  await addDay(page);
  await addDay(page);
  await expect(days(page)).toHaveText(["Monday", "Tuesday", "Wednesday"]);
  release();
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Monday", "Tuesday", "Wednesday"]);
  await expect(page.getByRole("alert")).toHaveCount(0);

  const weekend = await planWith(request, ["Saturday"], ["Sunday"]);
  await openDays(page, weekend.id);
  await addDay(page);
  await expect(days(page)).toHaveText(["Saturday", "Sunday", "Monday"]);
});

test("a day's label can be any text, even another day's, and is saved when the next tap adds a day", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"], ["Tuesday"]);
  await openDays(page, plan.id);
  await openDay(page, "Monday");
  await page.getByRole("button", { name: "Edit day label" }).first().click();
  await page.getByLabel("Day label").first().fill("Day 1: gym & 🍕");
  await page.keyboard.press("Enter");
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Day 1: gym & 🍕", "Tuesday"]);
  await page.getByRole("button", { name: "Edit day label" }).first().click();
  await page.getByLabel("Day label").first().fill("Tuesday");
  await addDay(page);
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Tuesday", "Tuesday", "Wednesday"]);
  await expect(page.getByRole("alert")).toHaveCount(0);
  await page.reload();
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await expect(days(page)).toHaveText(["Tuesday", "Tuesday", "Wednesday"]);
});

test("a day label can be cancelled and a stale save keeps the draft for retry", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"], ["Tuesday"]);
  await openDays(page, plan.id);
  await openDay(page, "Monday");
  const edit = page.getByRole("button", { name: "Edit day label" });
  const label = page.getByRole("textbox", { name: "Day label" });
  await expect(label).toHaveCount(0);
  await edit.click();
  await label.fill("Cancelled");
  await label.press("Escape");
  await expect(edit).toBeFocused();
  await expect(label).toHaveCount(0);
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Monday", "Tuesday"]);

  await savePlan(request, { ...plan, days: plan.days.map((day, index) => index === 0 ? { ...day, label: "Other device" } : day) });
  await edit.click();
  await label.fill("Cooking day");
  await label.press("Enter");
  await expect(page.getByRole("button", { name: "Retry label" })).toBeVisible();
  await expect(label).toHaveValue("Cooking day");
  await expect(days(page)).toHaveText(["Other device", "Tuesday"]);
  await page.getByRole("button", { name: "Retry label" }).click();
  await expect(label).toHaveCount(0);
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Cooking day", "Tuesday"]);
});

test("duplicating a day puts a copy with its meals right after it", async ({ page, request }) => {
  const meals = [placeholder(await firstMealTypeId(request), "Toast", 1.5)];
  const plan = await planWith(request, ["Monday", meals], ["Tuesday"]);
  await openDays(page, plan.id);
  await openDay(page, "Monday");
  await page.getByRole("button", { name: "Duplicate Monday", exact: true }).click();
  await expect(days(page)).toHaveText(["Monday", "Monday", "Tuesday"]);
  await expect.poll(() => storedDays(request, plan.id)).toEqual([{ label: "Monday", meals }, { label: "Monday", meals }, { label: "Tuesday", meals: [] }]);
});

test("deleting a day asks first, tells days with one label apart and can leave the plan with none", async ({ page, request }) => {
  const toast = placeholder(await firstMealTypeId(request), "Toast");
  const plan = await planWith(request, ["Monday"], ["Monday", [toast]]);
  await openDays(page, plan.id);
  await days(page).first().click();
  const confirmation = page.getByRole("dialog", { name: "Delete this day?" });
  await page.getByRole("button", { name: "Delete Monday", exact: true }).click();
  await expect(confirmation).toContainText("Monday");
  await confirmation.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(confirmation).toBeHidden();
  expect(await storedLabels(request, plan.id)).toEqual(["Monday", "Monday"]);

  await page.getByRole("button", { name: "Delete Monday", exact: true }).click();
  await confirmation.getByRole("button", { name: "Delete day", exact: true }).click();
  await expect(days(page)).toHaveText(["Monday"]);
  expect(await storedDays(request, plan.id)).toEqual([{ label: "Monday", meals: [toast] }]);

  await openDay(page, "Monday");
  await page.getByRole("button", { name: "Delete Monday", exact: true }).click();
  await confirmation.getByRole("button", { name: "Delete day", exact: true }).click();
  await expect(page.getByText("No days in this plan.")).toBeVisible();
  expect(await storedDays(request, plan.id)).toEqual([]);
});

test("days reorder from the keyboard with their meals, and Escape cancels a drag", async ({ page, request }) => {
  const meals = [placeholder(await firstMealTypeId(request), "Toast")];
  const plan = await planWith(request, ["Monday", meals], ["Tuesday"]);
  await openDays(page, plan.id);
  const monday = page.getByRole("button", { name: "Move Monday", exact: true });
  await liftOver(page, monday, page.getByRole("button", { name: "Move Tuesday", exact: true }));
  const announcement = page.locator('[id^="DndLiveRegion-"]');
  await expect(announcement).toContainText("Monday at position 2 of 2");
  await page.keyboard.press("Escape");
  await page.mouse.up();
  await expect(announcement).toContainText("cancelled");
  await expect(days(page)).toHaveText(["Monday", "Tuesday"]);
  expect((await (await request.get(`/api/plans/${plan.id}`)).json()).revision).toBe(plan.revision);

  await openDay(page, "Monday");
  await dragByKeyboard(page, monday, "ArrowDown");
  await expect(monday).toBeFocused();
  await expect(mealsOn(page, "Monday")).toHaveText("Toast");
  await expect.poll(() => storedDays(request, plan.id)).toEqual([{ label: "Tuesday", meals: [] }, { label: "Monday", meals }]);
});

test("changes queued behind a refused one are dropped, and editing resumes from the latest days", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  await savePlan(request, { ...plan, days: [{ label: "Friday", meals: [] }] });
  const release = await holdSaves(page, plan.id);
  await addDay(page);
  await addDay(page);
  await expect(days(page)).toHaveText(["Monday", "Tuesday", "Wednesday"]);
  release();
  await expect(page.getByRole("alert")).toContainText("This plan changed somewhere else");
  await expect(days(page)).toHaveText(["Friday"]);
  expect(await storedLabels(request, plan.id)).toEqual(["Friday"]);
  await addDay(page);
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Friday", "Saturday"]);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("a save that fails puts the days back as they're stored and says so", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  await page.route(`**/api/plans/${plan.id}`, (route) => route.request().method() === "PUT" ? route.abort() : route.continue());
  await addDay(page);
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(days(page)).toHaveText(["Monday"]);
});

test("copying a day replaces the meals of only the ticked days, and the copies change on their own", async ({ page, request }) => {
  const typeId = await mealTypeIds(request);
  const oats = await createRecipe(request, "Oats", 4);
  const source: Meal[] = [{ mealTypeId: typeId("Breakfast"), recipeId: oats, servings: 2 }, placeholder(typeId("Lunch"), "Leftovers", 1.5)];
  const toast = placeholder(typeId("Lunch"), "Toast");
  const plan = await planWith(request, ["Monday", source], ["Rest", [toast]], ["Rest", [toast]], ["Thursday"]);
  await openDays(page, plan.id);
  await openDay(page, "Monday");
  const copyTo = page.getByRole("button", { name: "Copy Monday to…", exact: true });
  await copyTo.click();
  const sheet = page.getByRole("dialog", { name: "Copy Monday to" });
  const copy = sheet.getByRole("button", { name: "Copy day", exact: true });
  await expect(sheet.locator("label")).toHaveText(["Rest", "Rest", "Thursday"]);
  await expect(copy).toBeDisabled();
  await sheet.getByLabel("Thursday", { exact: true }).check();
  await expect(copy).toBeEnabled();
  await sheet.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(sheet).toBeHidden();
  expect(await storedDays(request, plan.id)).toEqual(withoutIds(plan.days));

  // The next choice starts with nothing ticked.
  await copyTo.click();
  await expect(sheet.getByLabel("Thursday", { exact: true })).not.toBeChecked();
  await sheet.getByLabel("Rest", { exact: true }).last().check();
  await sheet.getByLabel("Thursday", { exact: true }).check();
  await copy.click();
  await expect(sheet).toBeHidden();
  expect((await storedDays(request, plan.id)).map(({ meals }) => meals)).toEqual([source, [toast], source, source]);

  await openDay(page, "Thursday");
  await mealsOn(page, "Thursday").filter({ hasText: "Leftovers" }).click();
  await page.getByLabel("Servings").fill("5");
  await page.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  expect((await storedDays(request, plan.id)).map(({ meals }) => meals.at(-1)?.servings)).toEqual([1.5, 1, 1.5, 5]);
});

test("a plan's only day can't be copied, and copying an empty day empties the ticked ones", async ({ page, request }) => {
  const toast = placeholder(await firstMealTypeId(request), "Toast");
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  await openDay(page, "Monday");
  const copyTo = page.getByRole("button", { name: "Copy Monday to…", exact: true });
  await expect(copyTo).toBeDisabled();
  await savePlan(request, { ...plan, days: [...plan.days, { label: "Tuesday", meals: [toast] }] });
  await openDays(page, plan.id);
  await openDay(page, "Monday");
  await copyTo.click();
  await page.getByRole("dialog").getByLabel("Tuesday", { exact: true }).check();
  await page.getByRole("button", { name: "Copy day", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  expect((await storedDays(request, plan.id)).map(({ meals }) => meals)).toEqual([[], []]);
});

test("Add meal starts with one serving of the first meal type the day doesn't have", async ({ page, request }) => {
  const typeId = await mealTypeIds(request);
  const plan = await planWith(
    request,
    ["Empty"],
    ["Gap", [placeholder(typeId("Breakfast"), "Eggs"), placeholder(typeId("Dinner"), "Pie")]],
    ["Full", ["Breakfast", "Lunch", "Dinner", "Snack"].map((name) => placeholder(typeId(name), name))],
  );
  await openDays(page, plan.id);
  const sheet = page.getByRole("dialog", { name: "Add meal" });
  for (const [day, type] of [["Empty", "Breakfast"], ["Gap", "Lunch"], ["Full", "Breakfast"]] as const) {
    await openDay(page, day);
    await page.getByRole("button", { name: "Add meal", exact: true }).click();
    await expect(sheet.getByRole("combobox", { name: "Meal type", exact: true })).toHaveText(type);
    await expect(sheet.getByLabel("Servings")).toHaveValue("1");
    await sheet.getByRole("button", { name: "Cancel", exact: true }).click();
    await openDay(page, day);
  }
});

test("meals keep to the meal type order as they are added and change type", async ({ page, request }) => {
  const typeId = await mealTypeIds(request);
  const plan = await planWith(request, ["Monday", [placeholder(typeId("Breakfast"), "Eggs"), placeholder(typeId("Dinner"), "Pie")]]);
  await openDays(page, plan.id);
  await openDay(page, "Monday");
  const names = mealsOn(page, "Monday");
  const sheet = page.getByRole("dialog");
  await page.getByRole("button", { name: "Add meal", exact: true }).click();
  await sheet.getByLabel("Placeholder name").fill("Soup");
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(names).toHaveText(["Eggs", "Soup", "Pie"]);

  await page.getByRole("button", { name: "Edit Eggs", exact: true }).click();
  await sheet.getByRole("combobox", { name: "Meal type", exact: true }).click();
  await page.getByRole("option", { name: "Snack", exact: true }).click();
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(sheet).toBeHidden();
  await expect(names).toHaveText(["Soup", "Pie", "Eggs"]);
  expect((await storedDays(request, plan.id))[0]?.meals.map(({ placeholderName }) => placeholderName)).toEqual(["Soup", "Pie", "Eggs"]);
});

test("a placeholder turns into a recipe with its type and servings, and a meal needs a name and servings above 0", async ({ page, request }) => {
  const typeId = await mealTypeIds(request);
  const stew = await createRecipe(request, "Beef stew", 1);
  const plan = await planWith(request, ["Monday", [placeholder(typeId("Lunch"), "Something", 2)]]);
  await openDays(page, plan.id);
  await openDay(page, "Monday");
  await page.getByRole("button", { name: "Edit Something", exact: true }).click();
  const sheet = page.getByRole("dialog");
  const save = sheet.getByRole("button", { name: "Save meal", exact: true });
  await sheet.getByLabel("Placeholder name").fill("  ");
  await expect(save).toBeDisabled();
  await sheet.getByRole("button", { name: "Change recipe", exact: true }).click();
  await sheet.getByRole("button", { name: /^Beef stew/ }).click();
  for (const servings of ["0", "-1", ""]) {
    await sheet.getByLabel("Servings").fill(servings);
    await expect(save).toBeDisabled();
  }
  await sheet.getByLabel("Servings").fill("2");
  await save.click();
  await expect(sheet).toBeHidden();
  await expect(mealsOn(page, "Monday")).toContainText(["Beef stew"]);
  expect((await storedDays(request, plan.id))[0]?.meals).toEqual([{ mealTypeId: typeId("Lunch"), recipeId: stew, servings: 2 }]);
});

const openTab = (page: Page, name: string) => page.getByRole("tab", { name, exact: true }).click();

async function leaveAndReopenDays(page: Page) {
  await openTab(page, "Macros");
  await expect(days(page)).toHaveCount(0);
  await openTab(page, "Days");
}

test("days reopened during a save show the change, and one made after the save keeps it", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  const release = await holdSaves(page, plan.id);
  await addDay(page);
  await leaveAndReopenDays(page);
  await expect(days(page)).toHaveText(["Monday", "Tuesday"]);

  release();
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Monday", "Tuesday"]);
  await expect(days(page)).toHaveText(["Monday", "Tuesday"]);
  await openDay(page, "Monday");
  await page.getByRole("button", { name: "Duplicate Monday", exact: true }).click();
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Monday", "Monday", "Tuesday"]);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("changes made before and after reopening the days during a save build on each other, and a rename is kept", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  const release = await holdSaves(page, plan.id);
  await addDay(page);
  await addDay(page);
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  await page.getByRole("button", { name: "Rename", exact: true }).click();
  await page.getByLabel("Plan name", { exact: true }).fill("Cooking week");
  await page.getByRole("dialog").getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Cancel", exact: true }).click();
  await leaveAndReopenDays(page);
  await expect(days(page)).toHaveText(["Monday", "Tuesday", "Wednesday"]);
  await openDay(page, "Monday");
  await page.getByRole("button", { name: "Duplicate Monday", exact: true }).click();
  await leaveAndReopenDays(page);
  await expect(days(page)).toHaveText(["Monday", "Monday", "Tuesday", "Wednesday"]);

  release();
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Monday", "Monday", "Tuesday", "Wednesday"]);
  await expect(page.getByRole("heading", { name: "Cooking week", exact: true })).toBeVisible();
  await expect(days(page)).toHaveText(["Monday", "Monday", "Tuesday", "Wednesday"]);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("a save refused while another tab is open leaves the stored days and says why", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  await savePlan(request, { ...plan, days: [{ label: "Friday", meals: [] }] });
  const release = await holdSaves(page, plan.id);
  await addDay(page);
  await addDay(page);
  await openTab(page, "Macros");
  release();
  await expect(page.getByRole("alert")).toContainText("This plan changed somewhere else");
  await openTab(page, "Days");
  await expect(days(page)).toHaveText(["Friday"]);
  await expect(page.getByRole("alert")).toContainText("This plan changed somewhere else");
  await addDay(page);
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Friday", "Saturday"]);
});

test("a day added right after a refused save outlives the changes dropped with it", async ({ page, context, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  await savePlan(request, { ...plan, days: [{ label: "Friday", meals: [] }] });
  const release = await holdSaves(page, plan.id);
  await addDay(page);
  await addDay(page);
  // The queue moves on to the second change only once the plan's view is reloaded.
  // The service worker asks for it, so the route is on the context.
  let releaseView = () => {};
  const viewHeld = new Promise<void>((resolve) => { releaseView = resolve; });
  await context.route(`**/api/plans/${plan.id}/view`, async (route) => {
    await viewHeld;
    await route.continue();
  });
  release();
  await expect(days(page)).toHaveText(["Friday"]);
  await addDay(page);
  await expect(days(page)).toHaveText(["Friday", "Saturday"]);
  releaseView();
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Friday", "Saturday"]);
  await addDay(page);
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Friday", "Saturday", "Sunday"]);
});

test("days and meals keep their IDs through every change made in the editor, also ones made before the first is saved", async ({ page, request }) => {
  const typeId = await mealTypeIds(request);
  const plan = await planWith(request, ["Monday", [placeholder(typeId("Breakfast"), "Eggs"), placeholder(typeId("Lunch"), "Soup")]], ["Tuesday"]);
  const [monday, tuesday] = plan.days;
  const [eggs, soup] = monday?.meals ?? [];
  const ids = async () => (await storedWithIds(request, plan.id)).map(({ id, label, meals }) => [id, label, meals.map((meal) => [meal.id, meal.placeholderName])]);
  await openDays(page, plan.id);
  const release = await holdSaves(page, plan.id);
  await addDay(page);
  await leaveAndReopenDays(page);
  await addDay(page);
  await openDay(page, "Wednesday");
  await page.getByRole("button", { name: "Edit day label" }).click();
  await page.getByLabel("Day label").fill("Party");
  await page.keyboard.press("Enter");
  release();
  await expect.poll(() => storedLabels(request, plan.id)).toEqual(["Monday", "Tuesday", "Party", "Thursday"]);
  // Each new day got one ID, and its row stayed open.
  const added = (await storedWithIds(request, plan.id)).slice(2).map(({ id }) => id);
  expect(added).toEqual([(tuesday?.id ?? 0) + 1, (tuesday?.id ?? 0) + 2]);
  await expect(page.getByRole("button", { name: "Edit day label" })).toBeVisible();

  await openDay(page, "Party");
  await openDay(page, "Monday");
  await page.getByRole("button", { name: "Edit Eggs", exact: true }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("combobox", { name: "Meal type", exact: true }).click();
  await page.getByRole("option", { name: "Snack", exact: true }).click();
  await sheet.getByLabel("Placeholder name").fill("Omelette");
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(sheet).toBeHidden();
  await dragByKeyboard(page, page.getByRole("button", { name: "Move Monday", exact: true }), "ArrowDown");
  await expect.poll(ids).toEqual([
    [tuesday?.id, "Tuesday", []],
    [monday?.id, "Monday", [[soup?.id, "Soup"], [eggs?.id, "Omelette"]]],
    [added[0], "Party", []],
    [added[1], "Thursday", []],
  ]);
});

test("a meal of a day that went elsewhere stays in its sheet, and says why it wasn't saved", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday", [placeholder(await firstMealTypeId(request), "Toast")]], ["Tuesday"]);
  await openDays(page, plan.id);
  await openDay(page, "Monday");
  await page.getByRole("button", { name: "Edit Toast", exact: true }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Placeholder name").fill("Rice");
  await savePlan(request, { ...plan, days: plan.days.slice(1) });
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(sheet.getByRole("alert")).toContainText("This plan changed somewhere else");
  await expect(sheet.getByLabel("Placeholder name")).toHaveValue("Rice");
  await sheet.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(days(page)).toHaveText(["Tuesday"]);
});
