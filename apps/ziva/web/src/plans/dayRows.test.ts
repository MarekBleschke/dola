import { expect, test } from "vitest";
import { copyMeals, copyOfDay, newDayRow, nextWeekday, type DayRow } from "./dayRows";

const soup = { mealTypeId: 1, recipeId: 7, servings: 2 };
const toast = { mealTypeId: 2, recipeId: null, placeholderName: "Toast", servings: 1 };
const stew = { mealTypeId: 1, recipeId: 9, servings: 3 };

const withoutIds = (rows: DayRow[]) => rows.map(({ label, meals }) => ({ label, meals: meals.map(({ mealTypeId, recipeId, placeholderName, servings }) => ({ mealTypeId, recipeId, placeholderName, servings })) }));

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

  const copied = copyMeals([monday, tuesday, wednesday, thursday], monday, new Set([tuesday.id, thursday.id]));

  expect(withoutIds(copied)).toEqual([
    { label: "Monday", meals: [soup, toast] },
    { label: "Tuesday", meals: [soup, toast] },
    { label: "Wednesday", meals: [stew] },
    { label: "Thursday", meals: [soup, toast] },
  ]);
});

test("empties the target days when the source has no meals", () => {
  const [monday, tuesday, , thursday] = week();

  const copied = copyMeals([monday, thursday], thursday, new Set([monday.id]));

  expect(withoutIds(copied)).toEqual([
    { label: "Monday", meals: [] },
    { label: "Thursday", meals: [] },
  ]);
  expect(tuesday.meals).toEqual([expect.objectContaining(stew)]);
});

test("rows keep the server's IDs, and rows without one get their own", () => {
  const row = newDayRow({ id: 11, label: "Monday", meals: [{ ...soup, id: 21 }, toast] });

  expect(row).toMatchObject({ id: 11, meals: [{ id: 21 }, { id: expect.any(Number) }] });
  expect(row.meals[1]?.id).toBeLessThan(0);
});

test("a copied day and its meals are new", () => {
  const monday = newDayRow({ id: 11, label: "Monday", meals: [{ ...soup, id: 21 }] });

  const copy = copyOfDay(monday);

  expect(withoutIds([copy])).toEqual([{ label: "Monday", meals: [soup] }]);
  expect(copy.id).toBeLessThan(0);
  expect(copy.meals[0]?.id).toBeLessThan(0);
});

test("gives every copy an ID of its own", () => {
  const [monday, tuesday, wednesday] = week();

  const copied = copyMeals([monday, tuesday, wednesday], monday, new Set([tuesday.id, wednesday.id]));

  const ids = copied.flatMap(({ meals }) => meals.map(({ id }) => id));
  expect(new Set(ids).size).toBe(6);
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
