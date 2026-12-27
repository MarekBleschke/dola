import { expect, type Page } from "@playwright/test";
import { loseNextAnswer } from "./lost-answers";
import { test } from "./own-server";
import { days, firstMealTypeId, mealsOn, openDays, outline, placeholder, planChanges, planWith, storedPlan } from "./plans";

const press = (page: Page, name: string) => page.getByRole("button", { name, exact: true }).click();
const planPath = (id: number) => `**/api/plans/${id}`;

// The owner switches to another app and back.
const returnToApp = (page: Page) => page.evaluate(() => { document.dispatchEvent(new Event("visibilitychange", { bubbles: true })); });

// Returns to the app and waits until it has the plan as it now is.
async function returnAndRefresh(page: Page, id: number) {
  const refreshed = page.waitForResponse((response) => response.url().endsWith(`/api/plans/${id}`) && response.request().method() === "GET");
  await returnToApp(page);
  await (await refreshed).finished();
}

// Lets ziva carry out the page's changes to a plan, but keeps the answers back until
// the returned function is called.
async function holdAnswers(page: Page, id: number) {
  let release = () => {};
  const held = new Promise<void>((resolve) => { release = resolve; });
  await page.route(planChanges(id), async (route) => {
    if (route.request().method() === "GET") return route.fallback();
    const response = await route.fetch();
    await held;
    await route.fulfill({ response });
  });
  return release;
}

test("what an agent changed shows when the owner returns to the app or gets a connection, and is what is copied", async ({ page, context, request }) => {
  const type = await firstMealTypeId(request);
  const plan = await planWith(request, ["Monday", [placeholder(type, "Eggs")]]);
  const eggs = plan.days[0]?.meals[0]?.id;
  await openDays(page, plan.id);
  await press(page, "Monday");
  await request.patch(`/api/plans/${plan.id}/meals/${eggs}`, { data: { placeholderName: "Omelette" } });
  await returnToApp(page);
  await expect(mealsOn(page, "Monday")).toHaveText(["Omelette"]);
  await press(page, "Duplicate Monday");
  await expect.poll(async () => outline(await storedPlan(request, plan.id))).toEqual([["Monday", "Omelette"], ["Monday", "Omelette"]]);

  await context.setOffline(true);
  await expect(page.getByText("Editing needs the server.")).toBeVisible();
  await request.post(`/api/plans/${plan.id}/days`, { data: { label: "Party" } });
  await context.setOffline(false);
  await expect(days(page)).toHaveText(["Monday", "Monday", "Party"]);
});

test("a day label and a meal being typed stay as typed when the plan is refreshed", async ({ page, request }) => {
  const type = await firstMealTypeId(request);
  const plan = await planWith(request, ["Monday", [placeholder(type, "Eggs"), placeholder(type, "Toast")]], ["Tuesday"]);
  const [monday, tuesday] = plan.days;
  await openDays(page, plan.id);
  await press(page, "Monday");
  await press(page, "Edit day label");
  const label = page.getByRole("textbox", { name: "Day label" });
  await label.fill("Cooking day");
  await request.patch(`/api/plans/${plan.id}/days/${tuesday?.id}`, { data: { label: "Party" } });
  await returnToApp(page);
  await expect(days(page)).toHaveText(["Monday", "Party"]);
  await expect(label).toHaveValue("Cooking day");
  await expect(label).toBeFocused();
  await label.press("Enter");
  await expect(days(page)).toHaveText(["Cooking day", "Party"]);

  await press(page, "Edit Eggs");
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Placeholder name").fill("Omelette");
  await sheet.getByLabel("Servings").fill("3");
  await request.patch(`/api/plans/${plan.id}/meals/${monday?.meals[1]?.id}`, { data: { placeholderName: "Rice" } });
  await returnAndRefresh(page, plan.id);
  await expect(page.getByRole("list", { name: "Meals on Cooking day", includeHidden: true })).toContainText("Rice");
  await expect(sheet.getByLabel("Placeholder name")).toHaveValue("Omelette");
  await expect(sheet.getByLabel("Servings")).toHaveValue("3");
  await press(page, "Save meal");
  await expect(mealsOn(page, "Cooking day")).toHaveText(["Omelette", "Rice"]);
  expect(outline(await storedPlan(request, plan.id))).toEqual([["Cooking day", "Omelette", "Rice"], ["Party"]]);
});

test("copying a day whose meals changed while its popup was open copies the new ones", async ({ page, request }) => {
  const type = await firstMealTypeId(request);
  const plan = await planWith(request, ["Monday", [placeholder(type, "Eggs")]], ["Tuesday"]);
  await openDays(page, plan.id);
  await press(page, "Monday");
  await press(page, "Copy Monday to…");
  await page.getByRole("dialog").getByLabel("Tuesday", { exact: true }).check();
  await request.patch(`/api/plans/${plan.id}/meals/${plan.days[0]?.meals[0]?.id}`, { data: { placeholderName: "Omelette" } });
  await returnAndRefresh(page, plan.id);
  await expect(page.getByRole("list", { name: "Meals on Monday", includeHidden: true })).toContainText("Omelette");
  await press(page, "Copy day");
  await expect(page.getByRole("dialog")).toBeHidden();
  expect(outline(await storedPlan(request, plan.id))).toEqual([["Monday", "Omelette"], ["Tuesday", "Omelette"]]);
});

test("returning during a save and a queue of changes shows each change once, and what an agent changed once they are saved", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  const release = await holdAnswers(page, plan.id);
  await press(page, "Add day");
  // Ziva has the day, and the page doesn't know yet.
  await expect.poll(async () => outline(await storedPlan(request, plan.id))).toEqual([["Monday"], ["Tuesday"]]);
  await request.patch(`/api/plans/${plan.id}/days/${plan.days[0]?.id}`, { data: { label: "Party" } });
  await returnToApp(page);
  // Longer than the plan would take to arrive and be drawn.
  await page.waitForTimeout(300);
  await expect(days(page)).toHaveText(["Monday", "Tuesday"]);
  await press(page, "Add day");
  await returnToApp(page);
  await page.waitForTimeout(300);
  await expect(days(page)).toHaveText(["Monday", "Tuesday", "Wednesday"]);

  release();
  await expect(days(page)).toHaveText(["Party", "Tuesday", "Wednesday"]);
  await expect.poll(async () => outline(await storedPlan(request, plan.id))).toEqual([["Party"], ["Tuesday"], ["Wednesday"]]);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("a refresh that was read before a change and arrives after it doesn't take the change away", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  let release = () => {};
  const held = new Promise<void>((resolve) => { release = resolve; });
  let read = 0;
  await page.route(planPath(plan.id), async (route) => {
    const response = await route.fetch();
    read += 1;
    if (read === 1) await held;
    // The page may have given this read up.
    await route.fulfill({ response }).catch(() => {});
  });
  await returnToApp(page);
  await expect.poll(() => read).toBe(1);
  await press(page, "Add day");
  await expect.poll(async () => outline(await storedPlan(request, plan.id))).toEqual([["Monday"], ["Tuesday"]]);
  // The refresh that was given up is made again after the save.
  await expect.poll(() => read).toBe(2);
  release();
  await page.waitForTimeout(300);
  await expect(days(page)).toHaveText(["Monday", "Tuesday"]);
});

test("a new meal whose answer was lost is added once when it is saved again after the plan was refreshed", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  await press(page, "Monday");
  await loseNextAnswer(page, `${planPath(plan.id)}/days/*/meals`);
  await press(page, "Add meal");
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Placeholder name").fill("Toast");
  await press(page, "Save meal");
  await expect(sheet.getByRole("alert")).toBeVisible();
  await returnAndRefresh(page, plan.id);
  await expect(page.getByRole("list", { name: "Meals on Monday", includeHidden: true })).toContainText("Toast");
  await expect(sheet.getByLabel("Placeholder name")).toHaveValue("Toast");
  await press(page, "Save meal");
  await expect(sheet).toBeHidden();
  await expect(mealsOn(page, "Monday")).toHaveText(["Toast"]);
  expect(outline(await storedPlan(request, plan.id))).toEqual([["Monday", "Toast"]]);

  // The same meal added on purpose is another one.
  await press(page, "Add meal");
  await sheet.getByLabel("Placeholder name").fill("Toast");
  await press(page, "Save meal");
  await expect(mealsOn(page, "Monday")).toHaveText(["Toast", "Toast"]);
  expect(outline(await storedPlan(request, plan.id))).toEqual([["Monday", "Toast", "Toast"]]);
});

test("a new meal whose answer was lost, and that an agent then removed, is added only when it is saved once more", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  await press(page, "Monday");
  await loseNextAnswer(page, `${planPath(plan.id)}/days/*/meals`);
  await press(page, "Add meal");
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Placeholder name").fill("Toast");
  await press(page, "Save meal");
  await expect(sheet.getByRole("alert")).toBeVisible();
  const toast = (await storedPlan(request, plan.id)).days[0]?.meals[0]?.id;
  await request.delete(`/api/plans/${plan.id}/meals/${toast}`);
  await press(page, "Save meal");
  await expect(sheet.getByRole("alert")).toContainText("This plan changed somewhere else");
  expect(outline(await storedPlan(request, plan.id))).toEqual([["Monday"]]);
  await press(page, "Save meal");
  await expect(sheet).toBeHidden();
  await expect(mealsOn(page, "Monday")).toHaveText(["Toast"]);
});

test("a change to a plan deleted elsewhere says that the plan is gone", async ({ page, request }) => {
  const message = "This plan was deleted somewhere else, so your change wasn't saved.";
  const renamed = await planWith(request, ["Monday"]);
  await openDays(page, renamed.id);
  await press(page, "Plan actions");
  await press(page, "Rename");
  await page.getByLabel("Plan name", { exact: true }).fill("Cooking week");
  await request.delete(`/api/plans/${renamed.id}`);
  await page.getByRole("dialog").getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Plan not found" })).toBeVisible();
  await expect(page.getByRole("alert")).toHaveText(message);

  const plan = await planWith(request, ["Monday"]);
  await openDays(page, plan.id);
  await press(page, "Monday");
  await request.delete(`/api/plans/${plan.id}`);
  await press(page, "Duplicate Monday");
  await expect(page.getByRole("heading", { name: "Plan not found" })).toBeVisible();
  await expect(page.getByRole("alert")).toHaveText(message);
});
