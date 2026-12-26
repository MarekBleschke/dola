import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";

// Saturday 5 December 2026, in the device's own time zone.
const today = new Date(2026, 11, 5, 9, 30);

test.use({ locale: "en-US" });

const oats = {
  name: "Płatki owsiane",
  basis: "g",
  macros: { calories: 400, protein: 12, carbs: 60, fat: 8 },
  portions: [{ name: "łyżka", amount: 10 }],
};

function mealType(page: Page, name: string) {
  return page.getByRole("region", { name });
}

test("recently used lists a meal type's past entries once each, and one tap adds one again from the food as it is now", async ({ page, request }) => {
  const { id: foodId } = (await (await request.post("/api/foods", { data: oats })).json()) as { id: number };
  // The meal types start as Breakfast, Lunch, Dinner, Snack.
  const [first, second]: { id: number }[] = await (await request.get("/api/meal-types")).json();
  if (!first || !second) throw new Error("the database has fewer than two meal types");
  const [breakfast, lunch] = [first.id, second.id];
  const log = (date: string, path: string, data: object) => request.post(`/api/intake-days/${date}/${path}`, { data });
  await log("2026-12-01", "food-entries", { mealTypeId: breakfast, foodId, amount: 3, unit: "łyżka" });
  await log("2026-12-02", "entries", { mealTypeId: breakfast, name: "Coffee", calories: 30 });
  await log("2026-12-02", "entries", { mealTypeId: lunch, name: "Toast", calories: 200 });
  await log("2026-12-03", "food-entries", { mealTypeId: breakfast, foodId, amount: 50, unit: "g" });
  // Oats change after they were eaten.
  await request.put(`/api/foods/${foodId}`, { data: { ...oats, macros: { ...oats.macros, calories: 500 } } });

  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  await mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" }).click();
  const add = page.getByRole("dialog", { name: "Add to Breakfast" });

  // Newest first, each source once with its last amount, and nothing from Lunch.
  const recent = add.getByRole("list", { name: "Recently used entries" });
  await expect(recent.getByRole("listitem")).toHaveText(["Płatki owsiane50 g · 200 kcal · P 6 · F 4 · C 30", "Coffee30 kcal · P 0 · F 0 · C 0"]);
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);

  // One tap adds the oats again, copied from the food as it is now.
  await recent.getByRole("button", { name: /^Płatki owsiane/ }).click();
  await expect(add).toBeHidden();
  const entries = mealType(page, "Breakfast").getByRole("list", { name: "Breakfast entries" });
  await expect(entries.getByRole("listitem")).toHaveText(["Płatki owsiane50 g · 250 kcal · P 6 · F 4 · C 30"]);
  await expect(mealType(page, "Day totals")).toContainText("250 kcal");

  // A calorie entry is added again as it was.
  await mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" }).click();
  await page.getByRole("dialog", { name: "Add to Breakfast" }).getByRole("list", { name: "Recently used entries" }).getByRole("button", { name: /^Coffee/ }).click();
  await expect(entries.getByRole("listitem")).toHaveText(["Płatki owsiane50 g · 250 kcal · P 6 · F 4 · C 30", "Coffee30 kcal · P 0 · F 0 · C 0"]);

  // Once the food is deleted, it is added again from the entry's own copy.
  await request.delete(`/api/foods/${foodId}`);
  await mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" }).click();
  await page.getByRole("dialog", { name: "Add to Breakfast" }).getByRole("list", { name: "Recently used entries" }).getByRole("button", { name: /^Płatki owsiane/ }).click();
  await expect(entries.getByRole("listitem")).toHaveText([
    "Płatki owsiane50 g · 250 kcal · P 6 · F 4 · C 30", "Coffee30 kcal · P 0 · F 0 · C 0", "Płatki owsiane50 g · 250 kcal · P 6 · F 4 · C 30",
  ]);
});
