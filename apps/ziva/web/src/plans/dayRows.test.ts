import { expect, test } from "vitest";
import { copyMeals, newDayRow, nextWeekday, toDays } from "./dayRows";

const soup = { mealTypeId: 1, recipeId: 7, servings: 2 };
const toast = { mealTypeId: 2, recipeId: null, placeholderName: "Toast", servings: 1 };
const stew = { mealTypeId: 1, recipeId: 9, servings: 3 };

function week() {
  return [
    newDayRow({ label: "Monday", meals: [soup, toast] }),
    newDayRow({ label: "Tuesday", meals: [stew] }),
    newDayRow({ label: "Wednesday", meals: [stew] }),
    newDayRow({ label: "Thursday", meals: [] }),
  ] as const;
}

test("replaces the meals of the target days and of no others", () => {
  const [monday, tuesday, wednesday, thursday] = week();

  const copied = copyMeals([monday, tuesday, wednesday, thursday], monday, new Set([tuesday.key, thursday.key]));

  expect(toDays(copied)).toEqual([
    { label: "Monday", meals: [soup, toast] },
    { label: "Tuesday", meals: [soup, toast] },
    { label: "Wednesday", meals: [stew] },
    { label: "Thursday", meals: [soup, toast] },
  ]);
});

test("empties the target days when the source has no meals", () => {
  const [monday, tuesday, , thursday] = week();

  const copied = copyMeals([monday, thursday], thursday, new Set([monday.key]));

  expect(toDays(copied)).toEqual([
    { label: "Monday", meals: [] },
    { label: "Thursday", meals: [] },
  ]);
  expect(tuesday.meals).toEqual([expect.objectContaining(stew)]);
});

test("gives every copy a row key of its own", () => {
  const [monday, tuesday, wednesday] = week();

  const copied = copyMeals([monday, tuesday, wednesday], monday, new Set([tuesday.key, wednesday.key]));

  const keys = copied.flatMap(({ meals }) => meals.map(({ key }) => key));
  expect(new Set(keys).size).toBe(6);
});

test.each([
  [[], "Monday"],
  [["Monday"], "Tuesday"],
  [["Saturday"], "Sunday"],
  [["Sunday"], "Monday"],
  [["monday"], "Tuesday"],
  [["  FRIDAY "], "Saturday"],
  [["Mon"], "Tuesday"],
  [["wed"], "Thursday"],
  [["Monday", "Tuesday", "Monday"], "Tuesday"],
  [["Tuesday", "Party"], "Wednesday"],
  [["Party"], "Monday"],
  [["Monday lunch"], "Monday"],
])("after %j suggests %s", (labels, expected) => {
  expect(nextWeekday(labels)).toBe(expected);
});
