import { addDays } from "./intakeDates";

// A plan day as the copy sheet offers it: its place in the plan, counting from
// 0 as the API does, and a label counting from 1 as people do.
export type PlanDayChoice = { index: number; label: string };

export function planDayChoices(days: { label: string }[]): PlanDayChoice[] {
  return days.map((day, index) => {
    const label = day.label.trim();
    return { index, label: label ? `Day ${index + 1} · ${label}` : `Day ${index + 1}` };
  });
}

// Copying a whole plan puts its days on consecutive dates from start.
export function lastCopiedDate(start: string, dayCount: number): string {
  return addDays(start, Math.max(dayCount, 1) - 1);
}
