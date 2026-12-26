import { groupedPLN, plnUnit } from "../amounts/amount";
import type { components } from "../api/schema.d";

export type Weekday = components["schemas"]["WeeklySchedule"]["weekday"];

// Each weekday as a select offers it and as "co …" reads it.
export const weekdays: { value: Weekday; label: string; every: string }[] = [
  { value: "monday", label: "Poniedziałek", every: "co poniedziałek" },
  { value: "tuesday", label: "Wtorek", every: "co wtorek" },
  { value: "wednesday", label: "Środa", every: "co środę" },
  { value: "thursday", label: "Czwartek", every: "co czwartek" },
  { value: "friday", label: "Piątek", every: "co piątek" },
  { value: "saturday", label: "Sobota", every: "co sobotę" },
  { value: "sunday", label: "Niedziela", every: "co niedzielę" },
];

// An amount that recurs on a weekday, as in "50,00 zł co sobotę".
export function weeklyText(amountGrosz: number, weekday: Weekday | null | undefined): string {
  const every = weekdays.find(({ value }) => value === weekday)?.every ?? "co tydzień";
  return `${groupedPLN(amountGrosz)} ${plnUnit} ${every}`;
}

// How a weekly amount adds up in a month, as in "5 × 50,00 zł = 250,00 zł".
export function weeklySumText(count: number, amountGrosz: number, totalGrosz: number): string {
  return `${count} × ${groupedPLN(amountGrosz)} ${plnUnit} = ${groupedPLN(totalGrosz)} ${plnUnit}`;
}
