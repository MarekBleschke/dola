import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, holdSaves, planChanges, savePlan, type PlanDocument } from "./plans";
import { installRetryClock, untilRetriesGiveUp } from "./retries";

type Meal = PlanDocument["days"][number]["meals"][number];

// Per serving, with fractions that only whole-number display hides.
const soupMacros = { calories: 400.4, protein: 30.4, carbs: 20.4, fat: 10.4 };

async function createRecipeWithMacros(request: APIRequestContext, name: string, macroOverride?: typeof soupMacros): Promise<number> {
  const response = await request.post("/api/recipes", { data: { name, servings: 2, macroOverride } });
  expect(response.status()).toBe(201);
  return (await response.json()).id;
}

async function planWith(request: APIRequestContext, ...days: [label: string, meals: Meal[]][]) {
  return savePlan(request, { ...(await createPlan(request, "Week")), days: days.map(([label, meals]) => ({ label, meals })) });
}

async function setup(request: APIRequestContext) {
  const mealTypeId = await firstMealTypeId(request);
  const soup = await createRecipeWithMacros(request, "Soup", soupMacros);
  const mystery = await createRecipeWithMacros(request, "Mystery");
  return {
    soup: (servings: number): Meal => ({ mealTypeId, recipeId: soup, servings }),
    mystery: { mealTypeId, recipeId: mystery, servings: 1 } satisfies Meal,
    takeaway: { mealTypeId, recipeId: null, placeholderName: "Takeaway", servings: 1 } satisfies Meal,
  };
}

const openTab = (page: Page, name: string) => page.getByRole("tab", { name, exact: true }).click();
const card = (page: Page, label: string) => page.locator("li").filter({ has: page.locator("button[aria-expanded]").getByText(label, { exact: true }) });
const meal = (page: Page, name: string) => page.getByRole("button", { name: `Edit ${name}`, exact: true });
const table = (page: Page) => page.getByRole("table", { name: "Macros per day" });

async function tableRows(page: Page) {
  return table(page).locator("tbody tr, tfoot tr").evaluateAll((rows) => rows.map((row) => [...row.children].map((cell) => (cell as HTMLElement).innerText.replace(/\s+/g, " ").trim())));
}

async function setServings(page: Page, name: string, servings: string) {
  await meal(page, name).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Servings").fill(servings);
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
}

test("a collapsed day shows its macros, and each meal its own or why it has none", async ({ page, request }) => {
  const { soup, mystery, takeaway } = await setup(request);
  const plan = await planWith(request, ["Monday", [soup(1), soup(1.5)]], ["Tuesday", [soup(1), mystery, takeaway]], ["Rest", []]);
  await page.goto(`/plans/${plan.id}`);
  await openTab(page, "Days");
  // Each total adds the exact values: 2.5 × 10.4 g of fat is 26 g, 2.5 × 30.4 g of protein 76 g.
  await expect(card(page, "Monday")).toContainText("1001 kcal · 76 g protein · 26 g fat · 51 g carbs");
  await expect(card(page, "Monday")).not.toContainText("Incomplete");
  await expect(card(page, "Tuesday")).toContainText("400 kcal · 30 g protein · 10 g fat · 20 g carbs");
  await expect(card(page, "Tuesday")).toContainText("Incomplete");
  await expect(card(page, "Rest")).toContainText("0 kcal · 0 g protein · 0 g fat · 0 g carbs");
  await expect(card(page, "Rest")).not.toContainText("Incomplete");

  await page.getByText("Monday", { exact: true }).click();
  await expect(meal(page, "Soup").last().locator("xpath=ancestor::li[1]")).toContainText("601 kcal · 46 g protein · 16 g fat · 31 g carbs");
  await expect(meal(page, "Soup").last().locator("xpath=ancestor::li[1]")).toContainText("1.5 servings");
  await page.getByText("Monday", { exact: true }).click();
  await page.getByText("Tuesday", { exact: true }).click();
  await expect(meal(page, "Mystery").locator("xpath=ancestor::li[1]")).toContainText("unknown");
  await expect(meal(page, "Mystery").locator("xpath=ancestor::li[1]")).toContainText("1 serving");
  await expect(meal(page, "Takeaway").locator("xpath=ancestor::li[1]")).toContainText("placeholder");
  await expect(meal(page, "Takeaway").locator("xpath=ancestor::li[1]")).toContainText("1 serving");
  await expect(meal(page, "Takeaway").locator("xpath=ancestor::li[1]")).not.toContainText("kcal");
});

test("a day's and a meal's macros change before the save is answered, and go back when it is refused", async ({ page, request }) => {
  const { soup } = await setup(request);
  const plan = await planWith(request, ["Monday", [soup(1)]]);
  let refuse = () => {};
  const held = new Promise<void>((resolve) => { refuse = resolve; });
  await page.route(planChanges(plan.id), async (route) => {
    if (route.request().method() === "GET") return route.continue();
    await held;
    await route.fulfill({ status: 500, contentType: "application/problem+json", body: `{"detail":"Out of disk"}` });
  });
  await page.goto(`/plans/${plan.id}`);
  await openTab(page, "Days");
  await page.getByText("Monday", { exact: true }).click();
  await setServings(page, "Soup", "2");
  await expect(card(page, "Monday")).toContainText("801 kcal · 61 g protein · 21 g fat · 41 g carbs");
  await expect(page.locator("li").filter({ has: page.locator('button[aria-label="Edit Soup"]') }).last()).toContainText("801 kcal · 61 g protein · 21 g fat · 41 g carbs");
  await expect(page.locator("li").filter({ has: page.locator('button[aria-label="Edit Soup"]') }).last()).toContainText("2 servings");
  refuse();
  await expect(page.getByRole("dialog").getByRole("alert")).toHaveText("Out of disk");
  await expect(card(page, "Monday")).toContainText("400 kcal · 30 g protein · 10 g fat · 20 g carbs");
  await expect(page.locator("li").filter({ has: page.locator('button[aria-label="Edit Soup"]') }).last()).toContainText("400 kcal · 30 g protein · 10 g fat · 20 g carbs");
  await expect(page.locator("li").filter({ has: page.locator('button[aria-label="Edit Soup"]') }).last()).toContainText("1 serving");
});

test("the Macros tab lists every day in plan order with an average, marking what is incomplete", async ({ page, request }) => {
  const { soup, mystery, takeaway } = await setup(request);
  const plan = await planWith(request, ["Gym", [soup(2)]], ["Rest", [soup(1), mystery]], ["Rest", []], ["Gym", [takeaway]]);
  await page.goto(`/plans/${plan.id}`);
  await openTab(page, "Macros");
  await expect(table(page).getByRole("columnheader")).toHaveText(["Day", "kcal", /^Protein/, /^Fat/, /^Carbs/]);
  expect(await tableRows(page)).toEqual([
    ["Gym", "801", "61", "21", "41"],
    ["Rest Incomplete", "400", "30", "10", "20"],
    ["Rest", "0", "0", "0", "0"],
    ["Gym Incomplete", "0", "0", "0", "0"],
    // 1201.2, 91.2, 31.2 and 61.2 over four days.
    ["Average Incomplete", "300", "23", "8", "15"],
  ]);
});

test("the Macros tab follows saved changes and marks nothing when every macro is known", async ({ page, request }) => {
  const { soup } = await setup(request);
  const plan = await planWith(request, ["Monday", [soup(1)]], ["Tuesday", []]);
  const release = await holdSaves(page, plan.id);
  await page.goto(`/plans/${plan.id}`);
  await openTab(page, "Macros");
  await expect.poll(() => tableRows(page)).toEqual([["Monday", "400", "30", "10", "20"], ["Tuesday", "0", "0", "0", "0"], ["Average", "200", "15", "5", "10"]]);
  await openTab(page, "Days");
  await page.getByText("Monday", { exact: true }).click();
  await setServings(page, "Soup", "2");
  release();
  await expect(page.getByRole("dialog")).toBeHidden();
  await openTab(page, "Macros");
  await expect.poll(() => tableRows(page)).toEqual([["Monday", "801", "61", "21", "41"], ["Tuesday", "0", "0", "0", "0"], ["Average", "400", "30", "10", "20"]]);
  await expect(page.getByText("Incomplete")).toHaveCount(0);
});

test("the Macros tab of a plan with no days says so", async ({ page, request }) => {
  const plan = await createPlan(request, "Empty");
  await page.goto(`/plans/${plan.id}`);
  await openTab(page, "Macros");
  await expect(page.getByRole("tabpanel", { name: "Macros" })).toHaveText("No days in this plan.");
  await expect(page.getByRole("table")).toHaveCount(0);
});

// The service worker reads the view too, so its requests are failed as well.
test("the Macros tab says when the macros are loading and when they can't be loaded", async ({ page, context, request }) => {
  const plan = await createPlan(request, "Week");
  await context.route("**/api/plans/*/view", (route) => route.abort());
  await installRetryClock(page);
  await page.goto(`/plans/${plan.id}`);
  await openTab(page, "Macros");
  await expect(page.getByRole("status").filter({ hasText: "Loading the macros…" })).toBeVisible();
  await untilRetriesGiveUp(page, page.getByRole("alert"), "Couldn't load the macros.");
});

for (const width of [320, 412]) {
  test(`neither tab scrolls sideways on a ${width}px wide phone, even with long day labels`, async ({ page, request }) => {
    await page.setViewportSize({ width, height: 800 });
    const { soup, takeaway } = await setup(request);
    const plan = await planWith(request, ["Wednesday after the long evening training", [soup(30), takeaway]], ["Donaudampfschifffahrtsgesellschaftskapitän", [soup(1), takeaway]]);
    await page.goto(`/plans/${plan.id}`);
    for (const tab of ["Days", "Macros"]) {
      await openTab(page, tab);
      await expect(page.getByText("12012").first()).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      // Nothing is cut off or runs into its neighbour either.
      const spills = await page.getByRole("tabpanel").locator("button[aria-expanded], th, td").evaluateAll((cells) => cells.filter((cell) => cell.scrollWidth > cell.clientWidth).map((cell) => cell.textContent));
      expect(spills).toEqual([]);
    }
  });
}
