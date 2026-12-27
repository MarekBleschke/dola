import { expect } from "@playwright/test";
import { test } from "./own-server";
import { firstMealTypeId, openDays, placeholder, planWith, storedPlan } from "./plans";

// Saturday 5 December 2026, in the device's own time zone.
const today = new Date(2026, 11, 5, 9, 30);
const day = "/api/intake-days/2026-12-05";

// Every number field reads a comma by the same rule (docs/ui-guide.md, Editing).

test("the daily goal and its ranges read commas, and refuse what they can't read", async ({ page, request }) => {
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  await page.getByRole("button", { name: "Set daily goal" }).click();
  const dialog = page.getByRole("dialog", { name: "Daily goal" });
  const calories = dialog.getByLabel("Calories (kcal)");
  await calories.fill("1,2,3");
  await dialog.getByLabel("Protein (g)").fill("13,5");
  await dialog.getByLabel("Fat (g)").fill("50");
  await dialog.getByLabel("Carbs (g)").fill("174");
  await dialog.getByRole("button", { name: "Save goal" }).click();
  await expect(calories).toHaveAccessibleDescription("Enter a number.");
  await expect(calories).toHaveValue("1,2,3");

  const tolerance = dialog.getByRole("textbox", { name: "Fat tolerance" });
  await dialog.getByRole("button", { name: /^Fat tolerance/ }).click();
  await tolerance.fill("1,2,3");
  await tolerance.press("Enter");
  await expect(tolerance).toHaveAccessibleDescription(/Enter 0 or more\./);
  await tolerance.fill("7,5");
  await tolerance.press("Enter");
  await expect(dialog.getByRole("button", { name: "Fat tolerance 7.5 g" })).toBeVisible();

  await calories.fill("1,200");
  await dialog.getByRole("button", { name: "Save goal" }).click();
  await expect(dialog).toBeHidden();
  expect((await (await request.get(day)).json()).goal).toEqual({ calories: 1200, protein: 13.5, carbs: 174, fat: 50 });
});

test("a calorie entry reads commas, and refuses what it can't read", async ({ page, request }) => {
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  await page.getByRole("button", { name: "Add to Breakfast" }).click();
  const dialog = page.getByRole("dialog", { name: "Add to Breakfast" });
  await dialog.getByRole("button", { name: "Calorie entry" }).click();
  await dialog.getByLabel("Name").fill("Pizza");
  await dialog.getByLabel("Calories (kcal)").fill("1,200");
  await dialog.getByLabel("Protein (g)").fill("1,2,3");
  await dialog.getByRole("button", { name: "Add entry" }).click();
  await expect(dialog.getByLabel("Protein (g)")).toHaveAccessibleDescription("Enter a number.");
  await dialog.getByLabel("Protein (g)").fill("13,5");
  await dialog.getByRole("button", { name: "Add entry" }).click();
  await expect(dialog).toBeHidden();
  expect((await (await request.get(day)).json()).totals).toEqual({ calories: 1200, protein: 13.5, carbs: 0, fat: 0 });
});

test("a plan meal's servings read a decimal comma", async ({ page, request }) => {
  const plan = await planWith(request, ["Monday", [placeholder(await firstMealTypeId(request), "Lunch out")]]);
  await openDays(page, plan.id);
  await page.getByText("Monday", { exact: true }).click();
  await page.getByRole("button", { name: "Edit Lunch out", exact: true }).click();
  const sheet = page.getByRole("dialog");
  const save = sheet.getByRole("button", { name: "Save meal", exact: true });
  await sheet.getByLabel("Servings").fill("1,2,3");
  await expect(sheet.getByLabel("Servings")).toHaveAccessibleDescription("Enter at least 0.01 servings.");
  await expect(save).toBeDisabled();
  await sheet.getByLabel("Servings").fill("1,5");
  await save.click();
  await expect(sheet).toBeHidden();
  await expect.poll(async () => (await storedPlan(request, plan.id)).days[0]?.meals[0]?.servings).toBe(1.5);
});

test("a food's values read commas, and show as they read", async ({ page, request }) => {
  await page.goto("/food-library");
  await page.getByRole("button", { name: "New food" }).click();
  const sheet = page.getByRole("dialog", { name: "New food" });
  await sheet.getByLabel("Food name").fill("Oats");
  await sheet.getByLabel("Calories").fill("1,200");
  await sheet.getByLabel("Protein").fill("13,5");
  await sheet.getByLabel("Carbs").fill("0,125");
  await sheet.getByLabel("Fat").fill("1,2,3");
  await expect(sheet.getByLabel("Calories")).toHaveValue("1,200");
  await expect(sheet.getByLabel("Protein")).toHaveValue("13.5");
  await sheet.getByRole("button", { name: "Create food" }).click();
  await expect(sheet.getByLabel("Fat")).toHaveAccessibleDescription(/Enter a number\./);
  await sheet.getByLabel("Fat").fill("7");
  await sheet.getByRole("button", { name: "Create food" }).click();
  await expect(sheet).toBeHidden();
  const [food] = await (await request.get("/api/foods")).json();
  expect(food.macros).toEqual({ calories: 1200, protein: 13.5, carbs: 0.125, fat: 7 });
});

test("a recipe's Basics read commas, and refuse what they can't read", async ({ page, request }) => {
  const { id } = await (await request.post("/api/recipes", { data: { name: "Soup", servings: 2 } })).json();
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Edit basics" }).click();
  const sheet = page.getByRole("dialog", { name: "Basics" });
  const servings = sheet.getByLabel("Servings", { exact: true });
  await servings.fill("1,2,3");
  await sheet.getByLabel("Calories").fill("1,200");
  await sheet.getByLabel("Protein").fill("13,5");
  await sheet.getByLabel("Fat").fill("50");
  await sheet.getByLabel("Carbs").fill("0,125");
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(servings).toHaveAccessibleDescription("Enter a number.");
  await servings.fill("2,5");
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();
  expect(await (await request.get(`/api/recipes/${id}`)).json())
    .toMatchObject({ servings: 2.5, macroOverride: { calories: 1200, protein: 13.5, fat: 50, carbs: 0.125 } });
});

test("a grocery item's amount reads grouped thousands, and refuses what it can't read", async ({ page, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: {} })).json();
  await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "500ml milk" } });
  await page.goto(`/groceries/${list.id}`);
  await page.getByRole("button", { name: "Edit amount for milk" }).click();
  const amount = page.getByRole("textbox", { name: "Amount", exact: true });
  await amount.fill("1,2,3");
  await amount.press("Enter");
  await expect(page.getByRole("alert")).toHaveText("Use an amount greater than zero.");
  await amount.fill("1,200");
  await amount.press("Enter");
  await expect(page.getByRole("button", { name: "Edit amount for milk" })).toContainText("1.2 L");
});
