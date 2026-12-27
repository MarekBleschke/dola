import { expect, test } from "vitest";
import { createRowIds } from "./rowIds";

const meal = (id: number | undefined, mealTypeId: number, placeholderName: string) => ({ id, mealTypeId, recipeId: null, placeholderName, servings: 1 });

test("rows added here go to the server without an ID, and later with the one it gave them", () => {
  const rowIds = createRowIds();
  // Monday (11) had eggs (21). The editor added toast and two dinners, and a day.
  const edited = [
    { id: 11, label: "Monday", meals: [meal(-1, 3, "Pie"), meal(21, 1, "Eggs"), meal(-2, 1, "Toast"), meal(-3, 3, "Stew")] },
    { id: -4, label: "Tuesday", meals: [] },
  ];
  expect(rowIds.forServer(edited).map(({ id, meals }) => [id, meals.map((sent) => sent.id)])).toEqual([[11, [undefined, 21, undefined, undefined]], [undefined, []]]);

  // The server sorted the meals by type.
  const saved = [
    { id: 11, label: "Monday", meals: [meal(21, 1, "Eggs"), meal(22, 1, "Toast"), meal(23, 3, "Pie"), meal(24, 3, "Stew")] },
    { id: 12, label: "Tuesday", meals: [] },
  ];
  rowIds.learn(edited, saved);

  expect(rowIds.forServer(edited).map(({ id, meals }) => [id, meals.map((sent) => sent.id)])).toEqual([[11, [23, 21, 22, 24]], [12, []]]);
  // The editor's rows keep the IDs it knows them by.
  expect(rowIds.forEditor(saved).map(({ id, meals }) => [id, meals.map((shown) => shown.id)])).toEqual([[11, [21, -2, -1, -3]], [-4, []]]);
});

test("a day the server doesn't have yet keeps its own ID in the editor", () => {
  expect(createRowIds().forEditor([{ id: -9, label: "Monday", meals: [] }])).toEqual([{ id: -9, label: "Monday", meals: [] }]);
});

test("a day keeps its ID when a meal added here got the same one from the server", () => {
  const rowIds = createRowIds();
  rowIds.rememberMeal(-1, 11);
  expect(rowIds.forEditor([{ id: 11, label: "Monday", meals: [meal(11, 1, "Eggs")] }])).toEqual([{ id: 11, label: "Monday", meals: [meal(-1, 1, "Eggs")] }]);
});
