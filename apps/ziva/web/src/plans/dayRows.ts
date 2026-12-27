import { copyOfMeal, newMealRow, type MealRow } from "./mealRows";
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

// The source's meals are already in meal type order, so the copies are too.
export function copyMeals(rows: DayRow[], source: DayRow, targets: ReadonlySet<number>) {
  return rows.map((row) => (targets.has(row.id) ? { ...row, meals: source.meals.map(copyOfMeal) } : row));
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
