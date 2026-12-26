import { expect, test } from "vitest";
import type { WeeklySchedule } from "./api";
import { nextPaymentLabel, scheduleLabel, weeklySum } from "./bill-schedule";

const months = (count: number) => Array.from({ length: count }, (_, index) => index + 1);
const monthly = (count: number, paymentDay: number | null = null) =>
  ({ charges: months(count).map((month) => ({ month, amountGrosz: 100 })), paymentDay });
const weekly = (count: number, weekday: WeeklySchedule["weekday"] = "saturday") =>
  ({ charges: [], paymentDay: null, weekly: { weekday, amountGrosz: 5000, months: months(count) } });

test("names an opłata's schedule", () => {
  expect(scheduleLabel(monthly(12))).toBe("co miesiąc");
  expect(scheduleLabel(monthly(4))).toBe("4× w roku");
  expect(scheduleLabel(monthly(1))).toBe("1× w roku");
  expect(scheduleLabel(monthly(12, 10))).toBe("co miesiąc, 10. dnia");
  expect(scheduleLabel(monthly(4, 31))).toBe("4× w roku, 31. dnia");
  expect(scheduleLabel(weekly(12))).toBe("50,00 zł co sobotę");
  expect(scheduleLabel(weekly(10, "wednesday"))).toBe("50,00 zł co środę\u00a0· 10 mies. w roku");
});

test("names the next payment's day, or its month while the day isn't known", () => {
  expect(nextPaymentLabel({ month: "2027-02", date: "2027-02-10", amountGrosz: 36000 })).toBe("następna: 10 lutego 2027 · 360,00 zł");
  expect(nextPaymentLabel({ month: "2027-02", date: null, amountGrosz: 12345 })).toBe("następna: luty 2027 · 123,45 zł");
});

test("adds up a weekly opłata's month, unless it isn't paid in it", () => {
  expect(weeklySum({ ...weekly(12), paymentsInMonth: 4, chargeGrosz: 20000 })).toBe("4 × 50,00 zł = 200,00 zł");
  expect(weeklySum({ ...weekly(12), paymentsInMonth: null, chargeGrosz: null })).toBeUndefined();
  expect(weeklySum({ ...monthly(12), paymentsInMonth: null, chargeGrosz: 100 })).toBeUndefined();
});
