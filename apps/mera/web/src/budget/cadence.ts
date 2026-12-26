import { weeklySumText, weeklyText } from "../calendar/weekdays";
import type { BudgetEntry } from "./api";

// A weekly entry's rate and payday, as in "50,00 zł co sobotę".
export function weeklyRateText(entry: BudgetEntry) {
  if (entry.cadence !== "weekly" || entry.defaultAmountGrosz === null) return undefined;
  return weeklyText(entry.defaultAmountGrosz, entry.payday);
}

// How a weekly entry's default for the month adds up, as in "5 × 50,00 zł = 250,00 zł".
export function weeklyCalculation(entry: BudgetEntry) {
  const { defaultAmountGrosz: rate, paydaysInMonth: count, monthlyDefaultGrosz: total } = entry;
  if (rate === null || count == null || total == null) return undefined;
  return weeklySumText(count, rate, total);
}
