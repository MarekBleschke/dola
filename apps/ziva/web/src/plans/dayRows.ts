import { copyOfMeal, inMealTypeOrder, newMealRow, type MealRow } from "./mealRows";
import type { Plan } from "./planData";
import { newRowId } from "./rowIds";

export type Day = Plan["days"][number];

// A day's row is known by the day's ID, because labels can repeat.
export type DayRow = Omit<Day, "id" | "meals"> & { id: number; meals: MealRow[] };

export function newDayRow(day: Day): DayRow {
  return { ...day, id: day.id ?? newRowId(), meals: day.meals.map(newMealRow) };
}

export function copyOfDay({ label, meals }: DayRow): DayRow {
  return { id: newRowId(), label, meals: meals.map(copyOfMeal) };
}

// Copies the meals of a day in place of those of the target days. The copies are made
// here once, so that they keep their IDs however often the result is worked out. The
// source's meals are already in meal type order, so the copies are too.
export function copyMeals(source: DayRow, targets: ReadonlySet<number>) {
  const copies = new Map([...targets].map((id) => [id, source.meals.map(copyOfMeal)]));
  return (days: Day[]) => days.map((day) => ({ ...day, meals: copies.get(day.id ?? 0) ?? day.meals }));
}

// Adds a copy of a meal to each target day.
export function copyMealTo(meal: MealRow, targets: ReadonlySet<number>, mealTypes: { id: number }[]) {
  const copies = new Map([...targets].map((id) => [id, copyOfMeal(meal)]));
  return (days: Day[]) => days.map((day) => {
    const copy = copies.get(day.id ?? 0);
    return copy ? { ...day, meals: inMealTypeOrder([...day.meals, copy], mealTypes) } : day;
  });
}

const weekdays = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];

function weekdayIndex(label: string) {
  const text = label.trim().toLowerCase();
  return weekdays.findIndex((day) => [day.toLowerCase(), day.slice(0, 3).toLowerCase()].includes(text));
}

// The weekday after the latest label that is one, so that a day with a label of
// its own doesn't send the week back to Monday.
export function nextWeekday(labels: string[]) {
  const latest = labels.findLast((label) => weekdayIndex(label) !== -1);
  if (latest === undefined) return "Monday";
  return weekdays[(weekdayIndex(latest) + 1) % weekdays.length] as string;
}
