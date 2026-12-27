import { expect, type APIRequestContext, type Locator, type Page, type Request } from "@playwright/test";
import { loseNextAnswer } from "./lost-answers";
import { test } from "./own-server";
import { createPlan, savePlan } from "./plans";

// Saturday 5 December 2026, in the device's own time zone.
const today = new Date(2026, 11, 5, 9, 30);

test.use({ locale: "en-US" });

// The seeded meal type of a fresh database.
const breakfast = 1;
const oats = { name: "Oats", basis: "g", macros: { calories: 380, protein: 13, carbs: 60, fat: 7 } };

test.beforeEach(({ page }) => page.clock.setFixedTime(today));

async function eat(request: APIRequestContext, date: string, name: string) {
  expect((await request.post(`/api/intake-days/${date}/entries`, { data: { mealTypeId: breakfast, name, calories: 30 } })).status()).toBe(201);
}

// The names of a date's entries, as ziva has them.
async function eaten(request: APIRequestContext, date: string) {
  const day = await (await request.get(`/api/intake-days/${date}`)).json() as { mealTypes: { entries: { name: string }[] }[] };
  return day.mealTypes.flatMap(({ entries }) => entries.map(({ name }) => name));
}

async function addToBreakfast(page: Page) {
  await page.getByRole("button", { name: "Add to Breakfast" }).click();
  return page.getByRole("dialog", { name: "Add to Breakfast" });
}

// Sends a sheet whose first answer to url is lost, and sends it again.
async function sendTwice(page: Page, url: string, sheet: Locator, button: Locator) {
  await loseNextAnswer(page, url);
  await button.click();
  await expect(sheet.getByRole("alert")).toBeVisible();
  await button.click();
  await expect(sheet).toBeHidden();
}

test("adds an entry once when its answer is lost and it is sent again", async ({ page, request }) => {
  await request.post("/api/foods", { data: oats });
  await request.post("/api/recipes", { data: { name: "Dal", macroOverride: oats.macros } });
  await page.goto("/intake");

  let add = await addToBreakfast(page);
  await add.getByRole("button", { name: "Calorie entry" }).click();
  await add.getByLabel("Name").fill("Bun");
  await add.getByLabel("Calories (kcal)").fill("200");
  await sendTwice(page, "**/entries", add, add.getByRole("button", { name: "Add entry" }));
  expect(await eaten(request, "2026-12-05")).toEqual(["Bun"]);

  add = await addToBreakfast(page);
  await add.getByRole("button", { name: /^Oats/ }).click();
  await add.getByLabel("Amount").fill("50");
  await sendTwice(page, "**/food-entries", add, add.getByRole("button", { name: "Add entry" }));
  expect(await eaten(request, "2026-12-05")).toEqual(["Bun", "Oats"]);

  add = await addToBreakfast(page);
  await add.getByRole("button", { name: "Recipes" }).click();
  await add.getByRole("button", { name: /^Dal/ }).click();
  await sendTwice(page, "**/recipe-entries", add, add.getByRole("button", { name: "Add entry" }));
  expect(await eaten(request, "2026-12-05")).toEqual(["Bun", "Oats", "Dal"]);
});

test("makes a custom food and its entry once when the answer is lost and it is sent again", async ({ page, request }) => {
  await page.goto("/intake");
  const add = await addToBreakfast(page);
  await add.getByRole("button", { name: "Custom food" }).click();
  for (const [field, value] of [["Name", "Seeds"], ["Amount", "20"], ["Unit", "g"], ["Calories", "560"], ["Protein", "20"], ["Carbs", "20"], ["Fat", "45"]] as const) {
    await add.getByLabel(field).fill(value);
  }

  await sendTwice(page, "**/food-entries", add, add.getByRole("button", { name: "Add entry" }));

  expect(await eaten(request, "2026-12-05")).toEqual(["Seeds"]);
  expect(await (await request.get("/api/foods")).json()).toHaveLength(1);
});

test("adds a recently used entry once, also when the device was put away after the lost answer", async ({ page, request }) => {
  await eat(request, "2026-12-01", "Coffee");
  await page.goto("/intake");
  const add = await addToBreakfast(page);
  const coffee = add.getByRole("list", { name: "Recently used entries" }).getByRole("button", { name: /^Coffee/ });
  await loseNextAnswer(page, "**/recent-entries");
  await coffee.click();
  await expect(add.getByRole("alert")).toBeVisible();

  // Coming back to the app refreshes what is on the screen, such as the day. The
  // entry that was saved must not take the place of the one that was tapped.
  const lists: Request[] = [];
  page.on("request", (sent) => { if (sent.url().includes("/api/intake-recent")) lists.push(sent); });
  const refreshed = page.waitForResponse("**/api/intake-days/2026-12-05");
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange", { bubbles: true })));
  await refreshed;
  await Promise.all(lists.map(async (sent) => (await sent.response())?.finished()));
  await page.evaluate(() => new Promise((drawn) => { requestAnimationFrame(() => setTimeout(drawn)); }));
  await coffee.click();

  await expect(add).toBeHidden();
  expect(await eaten(request, "2026-12-05")).toEqual(["Coffee"]);
});

test("copies a day, a meal, a plan and a plan day once when the answer is lost and it is sent again", async ({ page, request }) => {
  await eat(request, "2026-12-04", "Toast");
  await eat(request, "2026-12-04", "Juice");
  const placeholder = (name: string) => ({ mealTypeId: breakfast, recipeId: null, placeholderName: name, servings: 1 });
  await savePlan(request, { ...await createPlan(request, "Prep week"), days: [{ label: "Mon", meals: [placeholder("Porridge")] }, { label: "Tue", meals: [placeholder("Eggs")] }] });

  await page.goto("/intake/2026-12-04");
  await page.getByRole("button", { name: "Copy day" }).click();
  let sheet = page.getByRole("dialog", { name: "Copy day" });
  await sendTwice(page, "**/day-copies", sheet, sheet.getByRole("button", { name: "Copy day" }));
  expect(await eaten(request, "2026-12-05")).toEqual(["Toast", "Juice"]);

  await page.goto("/intake/2026-12-04");
  await page.getByRole("button", { name: "Copy Breakfast" }).click();
  sheet = page.getByRole("dialog", { name: "Copy Breakfast" });
  await sheet.getByLabel("Onto date").fill("2026-12-06");
  await sendTwice(page, "**/meal-copies", sheet, sheet.getByRole("button", { name: "Copy Breakfast" }));
  expect(await eaten(request, "2026-12-06")).toEqual(["Toast", "Juice"]);

  await page.goto("/intake/2026-12-07");
  await page.getByRole("button", { name: "Add plan" }).click();
  sheet = page.getByRole("dialog", { name: "Add plan" });
  await sheet.getByRole("button", { name: "Prep week" }).click();
  await sendTwice(page, "**/plan-copies", sheet, sheet.getByRole("button", { name: "Add plan" }));
  expect(await eaten(request, "2026-12-07")).toEqual(["Porridge"]);
  expect(await eaten(request, "2026-12-08")).toEqual(["Eggs"]);

  await page.goto("/intake/2026-12-09");
  await page.getByRole("button", { name: "Add plan" }).click();
  await sheet.getByRole("button", { name: "Prep week" }).click();
  await sheet.getByRole("button", { name: "One day" }).click();
  await sendTwice(page, "**/plan-day-copies", sheet, sheet.getByRole("button", { name: "Add day" }));
  expect(await eaten(request, "2026-12-09")).toEqual(["Porridge"]);
});
