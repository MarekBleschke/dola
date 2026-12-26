import { groupedPLN, plnUnit } from "../amounts/amount";
import { dateLabel, monthLabel } from "../calendar/calendar";
import { weeklySumText, weeklyText } from "../calendar/weekdays";
import type { Bill } from "./api";

// When an opłata is paid: "co miesiąc, 10. dnia", "4× w roku", or "50,00 zł co sobotę".
export function scheduleLabel({ charges, paymentDay, weekly }: Pick<Bill, "charges" | "paymentDay" | "weekly">): string {
  if (weekly) {
    const amount = weeklyText(weekly.amountGrosz, weekly.weekday);
    return weekly.months.length === 12 ? amount : `${amount}\u00a0· ${weekly.months.length} mies. w roku`;
  }
  const often = charges.length === 12 ? "co miesiąc" : `${charges.length}× w roku`;
  return paymentDay === null ? often : `${often}, ${paymentDay}. dnia`;
}

// The next payment with its day, or only its month while the day isn't known.
export function nextPaymentLabel({ month, date, amountGrosz }: Bill["nextPayment"]): string {
  return `następna: ${date === null ? monthLabel(month).toLowerCase() : dateLabel(date)} · ${groupedPLN(amountGrosz)} ${plnUnit}`;
}

// How the month's charge of a weekly opłata adds up, or undefined when it has none.
export function weeklySum({ weekly, paymentsInMonth, chargeGrosz }: Pick<Bill, "weekly" | "paymentsInMonth" | "chargeGrosz">): string | undefined {
  if (!weekly || paymentsInMonth === null || chargeGrosz === null) return undefined;
  return weeklySumText(paymentsInMonth, weekly.amountGrosz, chargeGrosz);
}
