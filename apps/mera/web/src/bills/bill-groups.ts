import type { Bill } from "./api";
import { closedNote, paymentMethods } from "./payment";
import type { PaymentMethod } from "./payment";

// How Opłaty shows the opłaty due in the month.
export type Grouping = "none" | "account" | "method";

export const groupings: Record<Grouping, string> = {
  none: "Bez grupowania",
  account: "Konto",
  method: "Sposób płatności",
};

export type DueBill = Bill & { chargeGrosz: number };
export type BillGroup = { key: string; title: string; bills: DueBill[]; totalGrosz: number };

const isDue = (bill: Bill): bill is DueBill => bill.chargeGrosz !== null;

// Only "Bez konta" has no key of its own.
const noAccount = "";

// The opłaty due in the month, in groups that follow the order of their first opłata, with the ones
// without an account last. Without a grouping they are one group.
export function dueGroups(bills: Bill[], grouping: Grouping): BillGroup[] {
  const groups = new Map<string, BillGroup>();
  for (const bill of bills.filter(isDue)) {
    const { key, title } = groupOf(bill, grouping);
    const group = groups.get(key) ?? { key, title, bills: [], totalGrosz: 0 };
    group.bills.push(bill);
    group.totalGrosz += bill.chargeGrosz;
    groups.set(key, group);
  }
  return [...groups.values()].sort((a, b) => Number(a.key === noAccount) - Number(b.key === noAccount));
}

function groupOf(bill: Bill, grouping: Grouping): { key: string; title: string } {
  if (grouping === "method") return { key: bill.paymentMethod, title: paymentMethods[bill.paymentMethod as PaymentMethod] };
  if (grouping === "none") return { key: "all", title: "Opłaty" };
  return bill.linkedItemId === null ? { key: noAccount, title: "Bez konta" } : { key: bill.linkedItemId, title: accountName(bill) ?? "" };
}

// The account or skarbonka an opłata is paid from, if any.
export function accountName(bill: Bill): string | undefined {
  return bill.linkedItemName === null ? undefined : `${bill.linkedItemName}${bill.linkedItemRetired ? closedNote : ""}`;
}

// A payment without a day comes after every day of its month.
const paymentOrder = ({ nextPayment: { month, date } }: Bill) => date ?? `${month}-99`;

// The opłaty not due in the month, the soonest next payment first.
export function laterBills(bills: Bill[]): Bill[] {
  return bills.filter((bill) => !isDue(bill)).sort((a, b) => paymentOrder(a).localeCompare(paymentOrder(b)));
}

const storageKey = "mera-bills-grouping-v1";

// The grouping last chosen on this device.
export function readGrouping(): Grouping {
  try {
    const stored = localStorage.getItem(storageKey);
    return stored !== null && Object.hasOwn(groupings, stored) ? stored as Grouping : "none";
  } catch {
    return "none";
  }
}

export function keepGrouping(grouping: Grouping) {
  try {
    localStorage.setItem(storageKey, grouping);
  } catch {
    // A device that won't store it still groups the list for this visit.
  }
}
