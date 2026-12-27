import { addDays } from "./intakeDates";

// A plan day as the copy sheet offers it, with its place in the plan in the label.
export type PlanDayChoice = { id: number; label: string };

// Every day the server answers with has an ID, and 0 names none.
export function planDayChoices(days: { id?: number; label: string }[]): PlanDayChoice[] {
  return days.map(({ id = 0, ...day }, index) => {
    const label = day.label.trim();
    return { id, label: label ? `Day ${index + 1} · ${label}` : `Day ${index + 1}` };
  });
}

// Copying a whole plan puts its days on consecutive dates from start.
export function lastCopiedDate(start: string, dayCount: number): string {
  return addDays(start, Math.max(dayCount, 1) - 1);
}
