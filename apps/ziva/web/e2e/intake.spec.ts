import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";

// Saturday 5 December 2026, in the device's own time zone.
const today = new Date(2026, 11, 5, 9, 30);

test.use({ locale: "en-US" });

async function fillEntry(page: Page, sheet: string, entry: { name?: string; calories?: string; protein?: string; carbs?: string; fat?: string }) {
  const dialog = page.getByRole("dialog", { name: sheet });
  if (entry.name !== undefined) await dialog.getByLabel("Name").fill(entry.name);
  if (entry.calories !== undefined) await dialog.getByLabel("Calories (kcal)").fill(entry.calories);
  if (entry.protein !== undefined) await dialog.getByLabel("Protein (g)").fill(entry.protein);
  if (entry.carbs !== undefined) await dialog.getByLabel("Carbs (g)").fill(entry.carbs);
  if (entry.fat !== undefined) await dialog.getByLabel("Fat (g)").fill(entry.fat);
  return dialog;
}

function mealType(page: Page, name: string) {
  return page.getByRole("region", { name });
}

test("calorie entries are added, edited, moved and removed on today's intake day", async ({ page }) => {
  await page.clock.setFixedTime(today);
  await page.goto("/");
  await page.getByRole("main").getByRole("link", { name: /^Intake/ }).click();
  await expect(page).toHaveURL(/\/intake$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Intake");
  await expect(page.getByRole("heading", { name: "Saturday, December 5, 2026" })).toBeVisible();

  // The day's totals come first, then the shared meal types, in their order.
  await expect(page.getByRole("region")).toHaveCount(5);
  await expect(page.getByRole("region").first()).toHaveAccessibleName("Day totals");
  await expect(page.getByRole("region").getByRole("heading", { level: 2 })).toHaveText(["Breakfast", "Lunch", "Dinner", "Snack"]);

  // Add a calorie entry: kcal is needed, protein, carbs and fat are not.
  await mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" }).click();
  await page.getByRole("dialog", { name: "Add to Breakfast" }).getByRole("button", { name: "Calorie entry" }).click();
  const add = await fillEntry(page, "Add to Breakfast", { name: "Porridge" });
  await add.getByRole("button", { name: "Add entry" }).click();
  await expect(add.getByText("Enter calories.")).toBeVisible();
  await fillEntry(page, "Add to Breakfast", { calories: "350", protein: "12" });
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await add.getByRole("button", { name: "Add entry" }).click();
  await expect(add).toBeHidden();
  const breakfast = mealType(page, "Breakfast");
  await expect(breakfast.getByRole("list", { name: "Breakfast entries" }).getByRole("listitem")).toHaveText(["Porridge350 kcal · P 12 · F 0 · C 0"]);
  await expect(breakfast.getByText("350 kcal · P 12 · F 0 · C 0", { exact: true }).first()).toBeVisible();

  await mealType(page, "Lunch").getByRole("button", { name: "Add to Lunch" }).click();
  await page.getByRole("dialog", { name: "Add to Lunch" }).getByRole("button", { name: "Calorie entry" }).click();
  const lunchAdd = await fillEntry(page, "Add to Lunch", { name: "Restaurant pasta", calories: "800", carbs: "100", fat: "20" });
  await lunchAdd.getByRole("button", { name: "Add entry" }).click();
  await expect(lunchAdd).toBeHidden();
  const totals = mealType(page, "Day totals");
  await expect(totals).toContainText("1,150 kcal");
  await expect(totals).toContainText("Protein 12 g");
  await expect(totals).toContainText("Carbs 100 g");
  await expect(totals).toContainText("Fat 20 g");
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);

  // Edit it: totals follow.
  await breakfast.getByRole("button", { name: /^Porridge/ }).click();
  const edit = page.getByRole("dialog", { name: "Edit entry" });
  await expect(edit.getByLabel("Protein (g)")).toHaveValue("12");
  await expect(edit.getByLabel("Carbs (g)")).toHaveValue("");
  await fillEntry(page, "Edit entry", { name: "Big porridge", calories: "500", carbs: "80" });
  await edit.getByRole("button", { name: "Save entry" }).click();
  await expect(edit).toBeHidden();
  await expect(breakfast.getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Big porridge/ }) })).toHaveText("Big porridge500 kcal · P 12 · F 0 · C 80");
  await expect(totals).toContainText("1,300 kcal");

  // Move it to another meal type of the same day.
  await breakfast.getByRole("button", { name: /^Big porridge/ }).click();
  await edit.getByRole("combobox", { name: "Meal type" }).click();
  await page.getByRole("option", { name: "Snack" }).click();
  await edit.getByRole("button", { name: "Save entry" }).click();
  await expect(edit).toBeHidden();
  await expect(breakfast.getByRole("list")).toBeHidden();
  await expect(mealType(page, "Snack").getByRole("button", { name: /^Big porridge/ })).toBeVisible();
  await expect(totals).toContainText("1,300 kcal");

  // Remove it from its edit sheet, which asks first; keeping it changes nothing.
  await mealType(page, "Snack").getByRole("button", { name: /^Big porridge/ }).click();
  const editActions = edit.getByRole("button", { name: "Save entry" }).locator("..");
  await editActions.getByRole("button", { name: "Remove entry" }).click();
  const confirm = edit.getByRole("group", { name: "Remove?" });
  await expect(confirm).toBeVisible();
  await confirm.getByRole("button", { name: "Keep" }).click();
  await expect(confirm).toBeHidden();
  await expect(edit).toBeVisible();
  await edit.getByRole("button", { name: "Remove entry" }).click();
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await confirm.getByRole("button", { name: "Remove" }).click();
  await expect(edit).toBeHidden();
  await expect(mealType(page, "Snack").getByRole("list")).toBeHidden();
  await expect(totals).toContainText("800 kcal");

  // It's all on the server.
  await page.reload();
  await expect(mealType(page, "Lunch").getByRole("button", { name: /^Restaurant pasta/ })).toBeVisible();
  await expect(totals).toContainText("800 kcal");
});

test("the week strip opens other dates, and past days can be edited", async ({ page, request }) => {
  await request.post("/api/intake-days/2026-11-25/entries", { data: { mealTypeId: 3, name: "Leftover curry", calories: 600 } });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");

  const week = page.getByRole("navigation", { name: "Week" });
  await expect(week.getByRole("link")).toHaveCount(7);
  await expect(week.getByRole("link", { name: /Sat 5/ })).toHaveAttribute("aria-current", "page");
  await expect(week.getByRole("link", { name: /Sat 5/ })).toHaveAccessibleName(/today/);

  // A date in this week opens when tapped.
  await week.getByRole("link", { name: /Mon 30/ }).click();
  await expect(page).toHaveURL(/\/intake\/2026-11-30$/);
  await expect(page.getByRole("heading", { name: "Monday, November 30, 2026" })).toBeVisible();

  // The arrows go a week at a time.
  await page.getByRole("link", { name: "Previous week" }).click();
  await expect(page).toHaveURL(/\/intake\/2026-11-23$/);
  await week.getByRole("link", { name: /Wed 25/ }).click();
  await expect(page.getByRole("heading", { name: "Wednesday, November 25, 2026" })).toBeVisible();
  const dinner = mealType(page, "Dinner");
  await expect(dinner.getByRole("button", { name: /^Leftover curry/ })).toBeVisible();

  // A past day takes new entries and edits like today.
  await mealType(page, "Snack").getByRole("button", { name: "Add to Snack" }).click();
  await page.getByRole("dialog", { name: "Add to Snack" }).getByRole("button", { name: "Calorie entry" }).click();
  const add = await fillEntry(page, "Add to Snack", { name: "Forgotten cookie", calories: "150" });
  await add.getByRole("button", { name: "Add entry" }).click();
  await expect(add).toBeHidden();
  await dinner.getByRole("button", { name: /^Leftover curry/ }).click();
  const edit = await fillEntry(page, "Edit entry", { calories: "650" });
  await edit.getByRole("button", { name: "Save entry" }).click();
  await expect(edit).toBeHidden();
  await expect(mealType(page, "Day totals")).toContainText("800 kcal");

  // The week with today in it opens on today; any other week on its Monday.
  await page.getByRole("link", { name: "Next week" }).click();
  await expect(page).toHaveURL(/\/intake$/);
  await page.getByRole("link", { name: "Next week" }).click();
  await expect(page).toHaveURL(/\/intake\/2026-12-07$/);
  await page.getByRole("link", { name: "Today", exact: true }).click();
  await expect(page).toHaveURL(/\/intake$/);
  await expect(mealType(page, "Day totals")).toContainText("0 kcal");
  await page.goto("/intake/2026-11-25");
  await expect(mealType(page, "Day totals")).toContainText("800 kcal");
});

test("clearing a day removes every entry on it after asking, and leaves other days", async ({ page, request }) => {
  await request.post("/api/intake-days/2026-12-05/entries", { data: { mealTypeId: 1, name: "Porridge", calories: 350 } });
  await request.post("/api/intake-days/2026-12-05/entries", { data: { mealTypeId: 3, name: "Pasta", calories: 800 } });
  await request.post("/api/intake-days/2026-12-04/entries", { data: { mealTypeId: 1, name: "Toast", calories: 200 } });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");

  await page.getByRole("button", { name: "Clear day" }).click();
  const confirm = page.getByRole("dialog", { name: "Clear day" });
  await expect(confirm).toContainText("Remove all 2 entries from Saturday, December 5, 2026?");
  await confirm.getByRole("button", { name: "Remove" }).click();
  await expect(confirm).toBeHidden();
  await expect(mealType(page, "Day totals")).toContainText("0 kcal");
  await expect(page.getByRole("button", { name: "Clear day" })).toBeDisabled();

  await page.goto("/intake/2026-12-04");
  await expect(mealType(page, "Breakfast").getByRole("button", { name: /^Toast/ })).toBeVisible();
});

test.describe("in Polish", () => {
  test.use({ locale: "pl-PL", viewport: { width: 360, height: 740 } });

  test("today's weekday stays on one line inside its day, over the number", async ({ page }) => {
    // Sunday has the longest short name, and today's is bold.
    await page.clock.setFixedTime(new Date(2026, 11, 27, 9, 30));
    await page.goto("/intake");
    const sunday = page.getByRole("navigation", { name: "Week" }).getByRole("link", { name: /^niedz/ });
    const [day, name, number] = [await sunday.boundingBox(), await sunday.getByText("niedz").boundingBox(), await sunday.getByText("27").boundingBox()];
    if (!day || !name || !number) throw new Error("the day isn't shown");
    expect(name.width).toBeLessThanOrEqual(day.width);
    expect(name.height).toBeLessThan(24);
    expect(number.y).toBeGreaterThanOrEqual(name.y + name.height);
  });
});

test("a meal type collapses to its name, totals and add button, and stays so on other days", async ({ page, request }) => {
  await request.post("/api/intake-days/2026-12-05/entries", { data: { mealTypeId: 1, name: "Porridge", calories: 350 } });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");

  const breakfast = mealType(page, "Breakfast");
  const toggle = breakfast.getByRole("button", { name: /^Breakfast/ });
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(breakfast.getByRole("list")).toBeHidden();
  await expect(breakfast).toContainText("350 kcal · P 0 · F 0 · C 0");
  await expect(breakfast.getByRole("button", { name: "Add to Breakfast" })).toBeVisible();

  await page.goto("/intake/2026-12-04");
  await expect(mealType(page, "Breakfast").getByRole("button", { name: /^Breakfast/ })).toHaveAttribute("aria-expanded", "false");
  await mealType(page, "Breakfast").getByRole("button", { name: /^Breakfast/ }).click();
  await page.goto("/intake");
  await expect(breakfast.getByRole("button", { name: /^Porridge/ })).toBeVisible();
});

test("intake says it needs the server when offline", async ({ page }) => {
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  await expect(mealType(page, "Breakfast")).toBeVisible();

  await page.context().setOffline(true);
  await expect(page.getByText("Intake needs the server.")).toBeVisible();
  await expect(mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" })).toBeDisabled();
  await page.getByRole("link", { name: "Previous week" }).click();
  await expect(page.getByRole("alert")).toHaveText("Intake needs the server. Try again when you're online.");
});

type Goal = { calories: string; protein: string; carbs: string; fat: string };

async function fillGoal(page: Page, goal: Partial<Goal>) {
  const dialog = page.getByRole("dialog", { name: "Daily goal" });
  if (goal.calories !== undefined) await dialog.getByLabel("Calories (kcal)").fill(goal.calories);
  if (goal.protein !== undefined) await dialog.getByLabel("Protein (g)").fill(goal.protein);
  if (goal.carbs !== undefined) await dialog.getByLabel("Carbs (g)").fill(goal.carbs);
  if (goal.fat !== undefined) await dialog.getByLabel("Fat (g)").fill(goal.fat);
  return dialog;
}

function calories(page: Page) {
  return mealType(page, "Day totals").getByRole("row", { name: /^Calories/ });
}

test("the daily goal is set, changed on a later date, and earlier days keep the old one", async ({ page, request }) => {
  await request.post("/api/intake-days/2026-12-05/entries", { data: { mealTypeId: 3, name: "Big dinner", calories: 2100, protein: 100, carbs: 150, fat: 60 } });
  await request.post("/api/intake-days/2026-12-01/entries", { data: { mealTypeId: 1, name: "Early toast", calories: 200 } });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  const totals = mealType(page, "Day totals");
  await expect(totals).toContainText("No daily goal on this day.");

  // Setting the goal needs every value.
  await totals.getByRole("button", { name: "Set daily goal" }).click();
  const dialog = await fillGoal(page, { calories: "2000" });
  await dialog.getByRole("button", { name: "Save goal" }).click();
  await expect(dialog.getByText("Enter protein.")).toBeVisible();
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await fillGoal(page, { protein: "150", carbs: "150", fat: "50" });
  await dialog.getByRole("button", { name: "Save goal" }).click();
  await expect(dialog).toBeHidden();
  await expect(totals.getByText("kcal over", { exact: true })).toBeVisible();
  await expect(totals.getByText("100 / 150 g", { exact: true })).toBeVisible();
  await expect(calories(page)).toHaveText(/2,100 kcal\s*2,000 kcal\s*100 kcal over/);
  await expect(totals.getByRole("row", { name: /^Protein/ })).toHaveText(/100 g\s*150 g\s*50 g left/);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);

  // A day before the goal started shows totals only.
  await page.goto("/intake/2026-12-01");
  await expect(mealType(page, "Day totals")).toContainText("No daily goal on this day.");

  // A week later the goal changes. The 5th still shows the goal it had.
  await page.clock.setFixedTime(new Date(2026, 11, 12, 9, 30));
  await page.goto("/intake");
  await mealType(page, "Day totals").getByRole("button", { name: "Change daily goal" }).click();
  await fillGoal(page, { calories: "2800", protein: "180", carbs: "330", fat: "80" });
  await page.getByRole("dialog", { name: "Daily goal" }).getByRole("button", { name: "Save goal" }).click();
  await expect(calories(page)).toHaveText(/0 kcal\s*2,800 kcal\s*2,800 kcal left/);

  await page.goto("/intake/2026-12-05");
  await expect(totals.getByText("kcal over", { exact: true })).toBeVisible();
  await expect(totals.getByText("100 / 150 g", { exact: true })).toBeVisible();
  await expect(calories(page)).toHaveText(/2,100 kcal\s*2,000 kcal\s*100 kcal over/);

  // Editing the past day later still compares it with its own goal.
  await mealType(page, "Dinner").getByRole("button", { name: /^Big dinner/ }).click();
  const edit = await fillEntry(page, "Edit entry", { calories: "1500" });
  await edit.getByRole("button", { name: "Save entry" }).click();
  await expect(edit).toBeHidden();
  await expect(calories(page)).toHaveText(/1,500 kcal\s*2,000 kcal\s*500 kcal left/);
});

async function openGoal(page: Page) {
  await mealType(page, "Day totals").getByRole("button", { name: /daily goal$/ }).click();
  return page.getByRole("dialog", { name: "Daily goal" });
}

const usual = { calories: 2000, protein: 150, carbs: 150, fat: 50 };

test("a goal by weekday starts from the current one, and a weekday's values are copied to others", async ({ page, request }) => {
  await request.put("/api/daily-goals/2026-12-01", { data: { sameEveryDay: usual } });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");

  const dialog = await openGoal(page);
  await dialog.getByRole("tab", { name: "By weekday" }).click();
  const week = dialog.getByRole("list", { name: "Weekdays" });
  await expect(week.getByRole("listitem")).toHaveCount(7);
  await expect(week.getByRole("listitem").first()).toContainText("P 150 · F 50 · C 150");
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);

  // Tuesday's training values go to Thursday too. A missing value is asked for at once.
  await week.getByRole("button", { name: "Edit: Tuesday" }).click();
  const tuesday = page.getByRole("dialog", { name: "Tuesday" });
  await tuesday.getByLabel("Calories (kcal)").fill("");
  await tuesday.getByRole("button", { name: "Done" }).click();
  await expect(tuesday.getByText("Enter calories.")).toBeVisible();
  await tuesday.getByLabel("Calories (kcal)").fill("2600");
  await tuesday.getByRole("checkbox", { name: "Thursday" }).check();
  await expect(tuesday.getByRole("checkbox")).toHaveCount(6);
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await tuesday.getByRole("button", { name: "Done" }).click();
  await expect(tuesday).toBeHidden();
  await expect(week.getByRole("listitem").filter({ hasText: "2,600 kcal" })).toHaveCount(2);
  await dialog.getByRole("button", { name: "Save goal" }).click();
  await expect(dialog).toBeHidden();

  // Today is a Saturday; the next Thursday trains and the Friday after doesn't.
  await expect(calories(page)).toHaveText(/0 kcal\s*2,000 kcal/);
  await page.goto("/intake/2026-12-10");
  await expect(calories(page)).toHaveText(/0 kcal\s*2,600 kcal/);
  await page.goto("/intake/2026-12-11");
  await expect(calories(page)).toHaveText(/0 kcal\s*2,000 kcal/);
  // The Thursday before today keeps the goal it had.
  await page.goto("/intake/2026-12-03");
  await expect(calories(page)).toHaveText(/0 kcal\s*2,000 kcal/);

  // All days get one weekday's values with one button.
  await page.goto("/intake");
  const again = await openGoal(page);
  await expect(again.getByRole("tab", { name: "By weekday" })).toHaveAttribute("aria-selected", "true");
  await again.getByRole("button", { name: "Edit: Monday" }).click();
  const monday = page.getByRole("dialog", { name: "Monday" });
  await monday.getByLabel("Calories (kcal)").fill("2300");
  await monday.getByRole("button", { name: "All days" }).click();
  await monday.getByRole("button", { name: "Done" }).click();
  await expect(again.getByRole("listitem").filter({ hasText: "2,300 kcal" })).toHaveCount(7);
});

test("a one-day goal is set on a past day, marked there, and removed", async ({ page, request }) => {
  await request.put("/api/daily-goals/2026-12-01", { data: { sameEveryDay: usual } });
  await page.clock.setFixedTime(today);
  await page.goto("/intake/2026-12-04");
  const totals = mealType(page, "Day totals");
  await expect(calories(page)).toHaveText(/2,000 kcal/);
  await expect(totals.getByText("Goal for this day only")).toBeHidden();

  const dialog = await openGoal(page);
  await dialog.getByRole("tab", { name: "Only this day" }).click();
  await expect(dialog.getByText("Only Friday, December 4, 2026.")).toBeVisible();
  await expect(dialog.getByLabel("Calories (kcal)")).toHaveValue("2000");
  await expect(dialog.getByRole("button", { name: "Use the regular goal" })).toBeHidden();
  await fillGoal(page, { calories: "3500" });
  await dialog.getByRole("button", { name: "Save goal" }).click();
  await expect(dialog).toBeHidden();
  await expect(calories(page)).toHaveText(/3,500 kcal/);
  await expect(totals.getByText("Goal for this day only")).toBeVisible();
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.goto("/intake");
  await expect(calories(page)).toHaveText(/2,000 kcal/);

  await page.goto("/intake/2026-12-04");
  await openGoal(page);
  await expect(dialog.getByRole("tab", { name: "Only this day" })).toHaveAttribute("aria-selected", "true");
  await dialog.getByRole("button", { name: "Use the regular goal" }).click();
  await expect(dialog).toBeHidden();
  await expect(calories(page)).toHaveText(/2,000 kcal/);
  await expect(totals.getByText("Goal for this day only")).toBeHidden();
});

test("changing the regular goal says that today keeps its one-day goal", async ({ page, request }) => {
  await request.put("/api/daily-goals/2026-12-01", { data: { sameEveryDay: usual } });
  await request.put("/api/intake-days/2026-12-05/goal", { data: { ...usual, calories: 3500 } });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");

  const dialog = await openGoal(page);
  await dialog.getByRole("tab", { name: "Same every day" }).click();
  await expect(dialog.getByText("Saturday, December 5, 2026 keeps its own goal.")).toBeVisible();
  await expect(dialog.getByLabel("Calories (kcal)")).toHaveValue("2000");
  await fillGoal(page, { calories: "2200" });
  await dialog.getByRole("button", { name: "Save goal" }).click();
  await expect(dialog).toBeHidden();
  await expect(calories(page)).toHaveText(/3,500 kcal/);
  await page.goto("/intake/2026-12-06");
  await expect(calories(page)).toHaveText(/2,200 kcal/);
});

test("an outside tap keeps an intake draft and Escape returns to the meal's add button", async ({ page }) => {
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  const add = mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" });
  await add.click();
  const dialog = page.getByRole("dialog", { name: "Add to Breakfast" });
  await dialog.getByRole("button", { name: "Calorie entry" }).click();
  await dialog.getByLabel("Name").fill("Toast");
  await page.touchscreen.tap(10, 10);
  await expect(dialog.getByLabel("Name")).toHaveValue("Toast", { timeout: 1_000 });
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(add).toBeFocused();
});

test("carbs fill the rest of the calories, can be overridden, and a mismatch is said", async ({ page }) => {
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  const dialog = await openGoal(page);
  const carbs = dialog.getByLabel("Carbs (g)");
  const fill = dialog.getByRole("button", { name: "Fill the rest" });

  // 2000 - 4 × 150 - 9 × 50 = 950 kcal, which is 238 g.
  await fillGoal(page, { calories: "2000", protein: "150", fat: "50" });
  await expect(carbs).toHaveValue("238");
  await expect(fill).toBeHidden();

  await carbs.fill("150");
  await expect(dialog.getByText("Macros add up to 1,650 kcal, 350 under the goal.")).toBeVisible();
  await expect(carbs).toHaveValue("150");
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await fill.click();
  await expect(carbs).toHaveValue("238");
  await expect(dialog.getByText(/^Macros add up to/)).toBeHidden();

  // A mismatch is only a warning.
  await carbs.fill("300");
  await expect(dialog.getByText("Macros add up to 2,250 kcal, 250 over the goal.")).toBeVisible();
  await dialog.getByRole("button", { name: "Save goal" }).click();
  await expect(dialog).toBeHidden();
  await openGoal(page);
  await expect(carbs).toHaveValue("300");
});

test("the day totals say which values are in their goal range, by tolerances that can be changed", async ({ page, request }) => {
  await request.put("/api/daily-goals/2026-12-01", { data: { sameEveryDay: usual } });
  await request.post("/api/intake-days/2026-12-05/entries", { data: { mealTypeId: 3, name: "Dinner", calories: 1950, protein: 146, carbs: 100, fat: 30 } });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  const totals = mealType(page, "Day totals");
  const row = (name: string) => totals.getByRole("row", { name: new RegExp(`^${name}`) });

  await expect(row("Calories")).toHaveText(/50 kcal left\s*in range$/);
  await expect(row("Protein")).toHaveText(/4 g left\s*in range$/);
  await expect(row("Fat")).toHaveText(/20 g left\s*below range$/);
  await expect(row("Carbs")).toHaveText(/50 g left$/);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);

  const dialog = await openGoal(page);
  const value = (name: string) => dialog.getByRole("button", { name: new RegExp(`^${name} tolerance`) });
  const field = (name: string) => dialog.getByRole("textbox", { name: `${name} tolerance` });
  await expect(value("Calories")).toHaveAccessibleName("Calories tolerance 5 %");
  await expect(value("Protein")).toHaveAccessibleName("Protein tolerance 5 g");
  await expect(value("Fat")).toHaveAccessibleName("Fat tolerance 10 g");

  // Escape undoes the edit and leaves the popup open.
  await value("Fat").click();
  await field("Fat").fill("40");
  await page.keyboard.press("Escape");
  await expect(value("Fat")).toHaveAccessibleName("Fat tolerance 10 g");
  await expect(dialog).toBeVisible();

  // A wrong value keeps its field open, with the reason.
  await value("Fat").click();
  await field("Fat").fill("");
  await field("Fat").press("Enter");
  await expect(dialog.getByText("Enter 0 or more.")).toBeVisible();
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);

  // Enter or leaving the field saves, with no button.
  await field("Fat").fill("25");
  await field("Fat").press("Enter");
  await expect(value("Fat")).toHaveAccessibleName("Fat tolerance 25 g");
  await value("Calories").click();
  await field("Calories").fill("1");
  await dialog.getByRole("button", { name: "Close" }).click();
  await expect(dialog).toBeHidden();

  await expect(row("Fat")).toHaveText(/in range$/);
  await expect(row("Calories")).toHaveText(/below range$/);
});
