import { expect, test } from "vitest";
import type { Plan } from "./planData";
import { addDay, addMeal, changeMeal, mealChange, moveDay, removeDay, removeMeal, renameDay } from "./planEdits";
import { createRowIds } from "./rowIds";

const [breakfast, dinner] = [{ id: 1 }, { id: 3 }];
const mealTypes = [breakfast, dinner];
const eggs = { id: 21, mealTypeId: 1, recipeId: null, placeholderName: "Eggs", servings: 1 };
const pie = { id: 22, mealTypeId: 3, recipeId: 7, servings: 2 };

const plan: Plan = {
  id: 1, revision: 4, name: "Week", current: false, cookOrder: [],
  days: [{ id: 11, label: "Monday", meals: [eggs, pie] }, { id: 12, label: "Tuesday", meals: [] }, { id: 13, label: "Friday", meals: [] }],
};

const labels = ({ days }: Plan) => days.map(({ label }) => label);

test.each([
  ["to the top", 13, null, ["Friday", "Monday", "Tuesday"]],
  ["down", 11, 12, ["Tuesday", "Monday", "Friday"]],
  ["up", 13, 11, ["Monday", "Friday", "Tuesday"]],
  ["and stays when it is gone", 99, 11, ["Monday", "Tuesday", "Friday"]],
])("a day moves %s", (_name, day, after, expected) => {
  expect(labels(moveDay(day, after).apply(plan))).toEqual(expected);
});

test("days are added last or after another, renamed and removed", () => {
  const party = { id: -1, label: "Party", meals: [] };
  expect(labels(addDay(party).apply(plan))).toEqual(["Monday", "Tuesday", "Friday", "Party"]);
  expect(labels(addDay(party, 11).apply(plan))).toEqual(["Monday", "Party", "Tuesday", "Friday"]);
  expect(labels(renameDay(12, "Party").apply(plan))).toEqual(["Monday", "Party", "Friday"]);
  expect(labels(removeDay(12).apply(plan))).toEqual(["Monday", "Friday"]);
});

test("meals are added, changed and removed in meal type order", () => {
  const toast = { ...eggs, id: -1, placeholderName: "Toast" };
  const monday = (changed: Plan) => changed.days[0]?.meals;
  expect(monday(addMeal(11, toast, mealTypes).apply(plan))).toEqual([eggs, toast, pie]);
  expect(monday(changeMeal(21, { mealTypeId: 3 }, mealTypes).apply(plan))).toEqual([{ ...eggs, mealTypeId: 3 }, pie]);
  expect(monday(changeMeal(22, { mealTypeId: 1, placeholderName: "Out" }, mealTypes).apply(plan))).toEqual([eggs, { ...pie, mealTypeId: 1, recipeId: null, placeholderName: "Out" }]);
  expect(monday(changeMeal(21, { recipeId: 7 }, mealTypes).apply(plan))).toEqual([{ ...eggs, recipeId: 7, placeholderName: undefined }, pie]);
  expect(monday(removeMeal(21).apply(plan))).toEqual([pie]);
});

test.each([
  ["nothing", eggs, eggs, undefined],
  ["the servings", eggs, { ...eggs, servings: 2 }, { servings: 2 }],
  ["the meal type", pie, { ...pie, mealTypeId: 1 }, { mealTypeId: 1 }],
  ["the placeholder's name", eggs, { ...eggs, placeholderName: "Toast" }, { placeholderName: "Toast" }],
  ["the recipe", pie, { ...pie, recipeId: 8 }, { recipeId: 8 }],
  ["a placeholder to a recipe", eggs, { ...eggs, recipeId: 8, placeholderName: undefined }, { recipeId: 8 }],
  ["a recipe to a placeholder", pie, { ...pie, recipeId: null, placeholderName: "Out" }, { placeholderName: "Out" }],
])("only what changed is saved: %s", (_name, before, after, expected) => {
  expect(mealChange(before, after)).toEqual(expected);
});

test("a change to a day that was never saved says what to do", async () => {
  const saving = { plan, rowIds: createRowIds(), keyFor: () => "key" };
  await expect(async () => renameDay(-1, "Party").save(saving)).rejects.toThrow("This day wasn't saved, so it can't be changed. If the plan doesn't have it, add it again.");
});
