import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { dragByKeyboard } from "./drag";
import { loseNextAnswer } from "./lost-answers";
import { test } from "./own-server";
import { createPlan, createRecipe, firstMealTypeId, holdSaves, savePlan, type PlanDocument } from "./plans";

type Meal = PlanDocument["days"][number]["meals"][number];

async function planWith(request: APIRequestContext, ...days: [label: string, ...meals: Meal[]][]) {
  return savePlan(request, { ...(await createPlan(request, "Week")), days: days.map(([label, ...meals]) => ({ label, meals })) });
}

const stored = async (request: APIRequestContext, id: number): Promise<PlanDocument> => (await request.get(`/api/plans/${id}`)).json();

// Every day's label with the names of its meals.
const outline = ({ days }: PlanDocument) => days.map(({ label, meals }) => [label, ...meals.map(({ placeholderName }) => placeholderName)]);

const placeholder = (mealTypeId: number, placeholderName: string): Meal => ({ mealTypeId, recipeId: null, placeholderName, servings: 1 });

async function openDays(page: Page, id: number) {
  await page.goto(`/plans/${id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await expect(page.getByRole("button", { name: "Add day", exact: true })).toBeVisible();
}

const days = (page: Page) => page.getByRole("list", { name: "Days", exact: true }).locator(":scope > li > div > button[aria-expanded]");
const mealsOn = (page: Page, day: string) => page.getByRole("list", { name: `Meals on ${day}` }).getByRole("button");
const press = (page: Page, name: string) => page.getByRole("button", { name, exact: true }).click();

// Collects what the page asks ziva to change in the plan, such as "POST /days".
function changesSent(page: Page, id: number) {
  const sent: string[] = [];
  page.on("request", (request) => {
    const path = new URL(request.url()).pathname;
    if (request.method() !== "GET" && path.startsWith(`/api/plans/${id}`)) sent.push(`${request.method()} ${path.slice(`/api/plans/${id}`.length).replace(/\d+/g, "#")}`);
  });
  return sent;
}

test("a meal changed elsewhere while the editor is open is kept, and shows after an edit here", async ({ page, request }) => {
  const type = await firstMealTypeId(request);
  const plan = await planWith(request, ["Monday", placeholder(type, "Eggs"), placeholder(type, "Toast")], ["Tuesday", placeholder(type, "Soup")]);
  const [toast, soup] = [plan.days[0]?.meals[1], plan.days[1]?.meals[0]];
  await openDays(page, plan.id);
  await press(page, "Monday");
  await press(page, "Tuesday");
  await press(page, "Edit Eggs");
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Placeholder name").fill("Omelette");
  expect((await request.patch(`/api/plans/${plan.id}/meals/${soup?.id}`, { data: { placeholderName: "Curry" } })).ok()).toBe(true);
  expect((await request.patch(`/api/plans/${plan.id}/meals/${toast?.id}`, { data: { servings: 3 } })).ok()).toBe(true);
  await press(page, "Save meal");

  await expect(sheet).toBeHidden();
  await expect(mealsOn(page, "Monday")).toHaveText(["Omelette", "Toast"]);
  await expect(mealsOn(page, "Tuesday")).toHaveText(["Curry"]);
  await expect(page.getByRole("list", { name: "Meals on Monday" })).toContainText("3 servings");
  await expect(page.getByRole("alert")).toHaveCount(0);
  const saved = await stored(request, plan.id);
  expect(outline(saved)).toEqual([["Monday", "Omelette", "Toast"], ["Tuesday", "Curry"]]);
  expect(saved.days[0]?.meals[1]?.servings).toBe(3);
});

test("a change to one meal or day is sent on its own, and one to several days as the whole plan", async ({ page, request }) => {
  const type = await firstMealTypeId(request);
  const stew = await createRecipe(request, "Stew", 2);
  const plan = await planWith(request, ["Monday", { mealTypeId: type, recipeId: stew, servings: 2 }], ["Tuesday"], ["Wednesday"]);
  const sent = changesSent(page, plan.id);
  await openDays(page, plan.id);
  const sheet = page.getByRole("dialog");
  await press(page, "Monday");

  await press(page, "Add meal");
  await sheet.getByLabel("Placeholder name").fill("Toast");
  await press(page, "Save meal");
  await expect(sheet).toBeHidden();
  await press(page, "Edit Stew");
  await press(page, "Change recipe");
  await press(page, "Use a placeholder");
  await sheet.getByLabel("Placeholder name").fill("Lunch out");
  await press(page, "Save meal");
  await expect(sheet).toBeHidden();
  await press(page, "Edit Toast");
  await press(page, "Remove meal");
  await sheet.getByRole("group", { name: "Remove meal?" }).getByRole("button", { name: "Remove", exact: true }).click();
  await expect(sheet).toBeHidden();
  await press(page, "Edit Lunch out");
  await sheet.getByLabel("Tuesday", { exact: true }).check();
  await press(page, "Copy meal");
  await expect(sheet).toBeHidden();
  expect(sent).toEqual(["POST /days/#/meals", "PATCH /meals/#", "DELETE /meals/#", "POST /days/#/meals"]);
  expect(outline(await stored(request, plan.id))).toEqual([["Monday", "Lunch out"], ["Tuesday", "Lunch out"], ["Wednesday"]]);

  sent.length = 0;
  await press(page, "Edit Lunch out");
  await sheet.getByLabel("Tuesday", { exact: true }).check();
  await sheet.getByLabel("Wednesday", { exact: true }).check();
  await press(page, "Copy meal");
  await expect(sheet).toBeHidden();
  await press(page, "Edit day label");
  await page.getByLabel("Day label").fill("Prep");
  await page.keyboard.press("Enter");
  await press(page, "Duplicate Prep");
  await expect.poll(() => sent).toEqual(["PUT ", "PATCH /days/#", "POST /days"]);
});

test("a day is moved and deleted on its own, next to a day added elsewhere", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"], ["Tuesday"]);
  const sent = changesSent(page, plan.id);
  await openDays(page, plan.id);
  expect((await request.post(`/api/plans/${plan.id}/days`, { data: { label: "Party" } })).ok()).toBe(true);
  await dragByKeyboard(page, page.getByRole("button", { name: "Move Monday", exact: true }), "ArrowDown");
  await expect(days(page)).toHaveText(["Tuesday", "Monday", "Party"]);
  await expect(page.getByRole("button", { name: "Move Monday", exact: true })).toBeFocused();
  await dragByKeyboard(page, page.getByRole("button", { name: "Move Monday", exact: true }), "ArrowUp");
  await expect(days(page)).toHaveText(["Monday", "Tuesday", "Party"]);
  await press(page, "Tuesday");
  await press(page, "Delete Tuesday");
  await press(page, "Delete day");
  await expect(days(page)).toHaveText(["Monday", "Party"]);
  expect(outline(await stored(request, plan.id))).toEqual([["Monday"], ["Party"]]);
  expect(sent).toEqual(["POST /days/#/move", "POST /days/#/move", "DELETE /days/#"]);
});

test("an add whose answer was lost is added once when it is tried again, and the same add later is a new one", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  await loseNextAnswer(page, `**/api/plans/${plan.id}/days`);
  await press(page, "Add day");
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(days(page)).toHaveText(["Monday"]);

  // Another add that is lost doesn't make ziva forget the first.
  await loseNextAnswer(page, `**/api/plans/${plan.id}/days/*/meals`);
  await press(page, "Monday");
  await press(page, "Add meal");
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Placeholder name").fill("Toast");
  await press(page, "Save meal");
  await expect(sheet.getByRole("alert")).toBeVisible();
  await press(page, "Cancel");
  await press(page, "Add day");
  await expect(days(page)).toHaveText(["Monday", "Tuesday"]);
  await expect(mealsOn(page, "Monday")).toHaveText(["Toast"]);
  await expect(page.getByRole("alert")).toHaveCount(0);

  await press(page, "Add meal");
  await sheet.getByLabel("Placeholder name").fill("Toast");
  await press(page, "Save meal");
  await expect(mealsOn(page, "Monday")).toHaveText(["Toast", "Toast"]);
  expect(outline(await stored(request, plan.id))).toEqual([["Monday", "Toast", "Toast"], ["Tuesday"]]);
});

test("a new meal stays in its sheet when its answer is lost, and saving again adds it once", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  await press(page, "Monday");
  await loseNextAnswer(page, `**/api/plans/${plan.id}/days/*/meals`);
  await press(page, "Add meal");
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Placeholder name").fill("Toast");
  await press(page, "Save meal");
  await expect(sheet.getByRole("alert")).toBeVisible();
  await press(page, "Save meal");
  await expect(sheet).toBeHidden();
  await expect(mealsOn(page, "Monday")).toHaveText(["Toast"]);
  expect(outline(await stored(request, plan.id))).toEqual([["Monday", "Toast"]]);
});

test("a change to a meal or day deleted elsewhere says so and shows the latest plan", async ({ page, request }) => {
  const type = await firstMealTypeId(request);
  const plan = await planWith(request, ["Monday", placeholder(type, "Eggs")], ["Tuesday"]);
  const [monday, tuesday] = plan.days;
  await openDays(page, plan.id);
  await press(page, "Monday");
  await press(page, "Edit Eggs");
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Placeholder name").fill("Omelette");
  await request.delete(`/api/plans/${plan.id}/meals/${monday?.meals[0]?.id}`);
  await press(page, "Save meal");
  await expect(sheet.getByRole("alert")).toHaveText("This plan changed somewhere else: a meal was deleted, so your change wasn't saved. Here's the latest version.");
  await press(page, "Cancel");
  await expect(mealsOn(page, "Monday")).toHaveCount(0);

  await request.delete(`/api/plans/${plan.id}/days/${tuesday?.id}`);
  await dragByKeyboard(page, page.getByRole("button", { name: "Move Monday", exact: true }), "ArrowDown");
  await expect(page.getByRole("alert")).toHaveText("This plan changed somewhere else: a day was deleted, so your change wasn't saved. Here's the latest version.");
  await expect(days(page)).toHaveText(["Monday"]);
});

test("a copy to several days, queued behind a small change, keeps what that change's answer brought", async ({ page, request }) => {
  const type = await firstMealTypeId(request);
  const plan = await planWith(request, ["Monday", placeholder(type, "Eggs")], ["Tuesday", placeholder(type, "Soup")], ["Wednesday"]);
  await openDays(page, plan.id);
  await press(page, "Monday");
  const release = await holdSaves(page, plan.id);
  await press(page, "Duplicate Monday");
  await mealsOn(page, "Monday").first().click();
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Tuesday", { exact: true }).check();
  await sheet.getByLabel("Wednesday", { exact: true }).check();
  await press(page, "Copy meal");
  await request.patch(`/api/plans/${plan.id}/meals/${plan.days[1]?.meals[0]?.id}`, { data: { placeholderName: "Curry" } });
  release();
  await expect(sheet).toBeHidden();
  expect(outline(await stored(request, plan.id))).toEqual([["Monday", "Eggs"], ["Monday", "Eggs"], ["Tuesday", "Curry", "Eggs"], ["Wednesday", "Eggs"]]);
});

test("a copied day's meal can be changed before the copy is saved", async ({ page, request }) => {
  const type = await firstMealTypeId(request);
  const plan = await planWith(request, ["Monday", placeholder(type, "Eggs"), placeholder(type, "Toast")]);
  await openDays(page, plan.id);
  await press(page, "Monday");
  const release = await holdSaves(page, plan.id);
  await press(page, "Duplicate Monday");
  await days(page).first().click();
  await days(page).last().click();
  await press(page, "Edit Toast");
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Placeholder name").fill("Rice");
  await press(page, "Save meal");
  release();
  await expect(sheet).toBeHidden();
  expect(outline(await stored(request, plan.id))).toEqual([["Monday", "Eggs", "Toast"], ["Monday", "Eggs", "Rice"]]);
});
