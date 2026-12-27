import { expect, test } from "vitest";
import { newDayRow, toDays } from "./dayRows";
import { dayMacros, firstFreeMealType, inMealTypeOrder, inPlanLabel, isDayIncomplete, mealMacros } from "./mealRows";

const breakfast = { id: 1, name: "Breakfast", mealCount: 0 };
const lunch = { id: 2, name: "Lunch", mealCount: 0 };
const dinner = { id: 3, name: "Dinner", mealCount: 0 };
const mealTypes = [breakfast, lunch, dinner];

function meal(mealTypeId: number, placeholderName = "Toast") {
  return { mealTypeId, recipeId: null, placeholderName, servings: 1 };
}

function recipeMeal(recipeId: number, servings: number) {
  return { mealTypeId: 1, recipeId, servings };
}

test.each([
  ["an empty day", [], breakfast],
  ["a day with breakfast", [meal(1)], lunch],
  ["a day missing a type in the middle", [meal(1), meal(3)], lunch],
  ["a day with every type", [meal(1), meal(2), meal(3)], breakfast],
])("%s", (_name, meals, expected) => {
  expect(firstFreeMealType(mealTypes, meals)).toEqual(expected);
});

test("the first free meal type follows the list, not the ids", () => {
  expect(firstFreeMealType([dinner, breakfast, lunch], [meal(3)])).toEqual(breakfast);
});

test("no meal types leave nothing to offer", () => {
  expect(firstFreeMealType([], [])).toBeUndefined();
});

test("meals sort by the list and keep their order within a type", () => {
  const meals = [meal(3, "Stew"), meal(1, "Eggs"), meal(3, "Pie"), meal(2, "Soup")];

  const sorted = inMealTypeOrder(meals, mealTypes);

  expect(sorted.map(({ placeholderName }) => placeholderName)).toEqual(["Eggs", "Soup", "Stew", "Pie"]);
});

test("a type the list doesn't hold yet sorts last, as a new type does", () => {
  const sorted = inMealTypeOrder([meal(9, "New"), meal(3, "Stew"), meal(8, "Newer")], mealTypes);

  expect(sorted.map(({ placeholderName }) => placeholderName)).toEqual(["Stew", "New", "Newer"]);
});

test("a recipe the plan doesn't use has no label", () => {
  const days = [{ meals: [recipeMeal(7, 2), meal(1)] }];

  expect(inPlanLabel(days, { id: 5, servings: 6 })).toBeUndefined();
});

test("the label adds up the recipe's meals over every day, against its servings", () => {
  const days = [{ meals: [recipeMeal(5, 2), recipeMeal(7, 9)] }, { meals: [recipeMeal(5, 1.5), recipeMeal(5, 1.5)] }];

  expect(inPlanLabel(days, { id: 5, servings: 6 })).toBe("in plan 5/6");
});

test("the label doesn't show the noise of adding fractions", () => {
  const days = [{ meals: [recipeMeal(5, 0.1), recipeMeal(5, 0.2)] }];

  expect(inPlanLabel(days, { id: 5, servings: 1 })).toBe("in plan 0.3/1");
});

const macroRecipes = [
  { id: 5, macros: { calories: 400, protein: 30, carbs: 20, fat: 10 } },
  { id: 6, macros: { calories: 300, protein: 10, carbs: 50, fat: 5 } },
  { id: 8, macros: null },
];

test.each([
  ["no meals", [], { calories: 0, protein: 0, carbs: 0, fat: 0 }],
  ["a meal scaled by its servings", [recipeMeal(5, 1.5)], { calories: 600, protein: 45, carbs: 30, fat: 15 }],
  ["meals added up", [recipeMeal(5, 0.5), recipeMeal(6, 2)], { calories: 800, protein: 35, carbs: 110, fat: 15 }],
  ["a placeholder as 0", [recipeMeal(5, 1), meal(1)], { calories: 400, protein: 30, carbs: 20, fat: 10 }],
  ["a recipe that isn't loaded as 0", [recipeMeal(7, 1)], { calories: 0, protein: 0, carbs: 0, fat: 0 }],
  ["a recipe with unknown macros as 0", [recipeMeal(5, 1), recipeMeal(8, 2)], { calories: 400, protein: 30, carbs: 20, fat: 10 }],
])("a day's macros: %s", (_name, meals, expected) => {
  expect(dayMacros(meals, macroRecipes)).toEqual(expected);
});

test("a day row gives its meals keys that never reach the document", () => {
  const row = newDayRow({ label: "Monday", meals: [meal(1), meal(2)] });

  expect(new Set(row.meals.map(({ key }) => key)).size).toBe(2);
  expect(toDays([row])).toEqual([{ label: "Monday", meals: [meal(1), meal(2)] }]);
});

test.each([
  ["a recipe's macros scaled by the servings", recipeMeal(5, 1.5), { calories: 600, protein: 45, carbs: 30, fat: 15 }],
  ["exact, not rounded", recipeMeal(6, 0.125), { calories: 37.5, protein: 1.25, carbs: 6.25, fat: 0.625 }],
  ["a placeholder", meal(1), "placeholder"],
  ["a recipe with unknown macros", recipeMeal(8, 2), "unknown"],
  ["a recipe that isn't loaded", recipeMeal(7, 1), "unknown"],
])("a meal's macros: %s", (_name, meal, expected) => {
  expect(mealMacros(meal, macroRecipes)).toEqual(expected);
});

test.each([
  ["no meals", [], false],
  ["only recipes with macros", [recipeMeal(5, 1), recipeMeal(6, 2)], false],
  ["a placeholder among its meals", [recipeMeal(5, 1), meal(1)], true],
  ["a recipe with unknown macros among its meals", [recipeMeal(5, 1), recipeMeal(8, 1)], true],
])("whether a day is incomplete: %s", (_name, meals, expected) => {
  expect(isDayIncomplete(meals, macroRecipes)).toBe(expected);
});
