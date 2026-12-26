import { expect, test } from "vitest";
import type { Bill } from "./api";
import { dueGroups, laterBills } from "./bill-groups";

const later = (month: string, day?: string) => ({ month, date: day === undefined ? null : `${month}-${day}`, amountGrosz: 1 });
const bill = (name: string, fields: Partial<Bill>): Bill => ({
  id: name, name, charges: [], chargeGrosz: 100, nextPayment: later("2027-04"), paymentDay: null, paymentsInMonth: null,
  linkedItemId: null, linkedItemName: null, linkedItemRetired: false, paymentMethod: "automatic", ...fields,
});

const bills = [
  bill("Woda", { paymentMethod: "manual" }),
  bill("Czynsz", { linkedItemId: "b", linkedItemName: "Bank", chargeGrosz: 5000 }),
  bill("OC", { chargeGrosz: null, nextPayment: later("2028-01") }),
  bill("Prąd", { linkedItemId: "a", linkedItemName: "Stare", linkedItemRetired: true, chargeGrosz: 0 }),
  bill("Gaz", { linkedItemId: "b", linkedItemName: "Bank", paymentMethod: "manual" }),
  bill("Śmieci", { chargeGrosz: null, nextPayment: later("2027-05") }),
];
const shown = (grouping: Parameters<typeof dueGroups>[1]) =>
  dueGroups(bills, grouping).map(({ title, bills: held, totalGrosz }) => [title, held.map(({ name }) => name), totalGrosz]);

test("groups only the opłaty due in the month, each group with its total", () => {
  expect(shown("none")).toEqual([["Opłaty", ["Woda", "Czynsz", "Prąd", "Gaz"], 5200]]);
  expect(shown("account")).toEqual([
    ["Bank", ["Czynsz", "Gaz"], 5100], ["Stare (zamknięte)", ["Prąd"], 0], ["Bez konta", ["Woda"], 100],
  ]);
  expect(shown("method")).toEqual([
    ["Przelew ręczny", ["Woda", "Gaz"], 200], ["Płatność automatyczna", ["Czynsz", "Prąd"], 5000],
  ]);
});

test("lists the other opłaty by their next payment", () => {
  expect(laterBills(bills).map(({ name }) => name)).toEqual(["Śmieci", "OC"]);
});

test("puts the ones without a day last in their month, each in the owner's order", () => {
  const paid = (name: string, month: string, day?: string) => bill(name, { chargeGrosz: null, nextPayment: later(month, day) });
  expect(laterBills([
    paid("Czerwiec", "2027-06", "01"), paid("Bez dnia", "2027-05"), paid("31.", "2027-05", "31"), paid("Też bez dnia", "2027-05"), paid("2.", "2027-05", "02"),
  ]).map(({ name }) => name)).toEqual(["2.", "31.", "Bez dnia", "Też bez dnia", "Czerwiec"]);
});
