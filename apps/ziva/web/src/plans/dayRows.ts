import { newMealRow, toMeal, type MealRow } from "./mealRows";
import type { Plan } from "./planData";

export type Day = Plan["days"][number];

// A day has no id of its own and its label can repeat, so a row's key is what
// lets it keep its place in the list while it's dragged.
export type DayRow = Omit<Day, "meals"> & { key: number; meals: MealRow[] };

let lastRowKey = 0;

export function newDayRow(day: Day): DayRow {
  lastRowKey += 1;
  return { ...day, key: lastRowKey, meals: day.meals.map(newMealRow) };
}

export function toDays(rows: DayRow[]): Day[] {
  return rows.map(({ label, meals }) => ({ label, meals: meals.map(toMeal) }));
}

// The source's meals are already in meal type order, so the copies are too.
export function copyMeals(rows: DayRow[], source: DayRow, targets: ReadonlySet<number>) {
  return rows.map((row) => (targets.has(row.key) ? { ...row, meals: source.meals.map(newMealRow) } : row));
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
