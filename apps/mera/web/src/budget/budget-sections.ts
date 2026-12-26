import type { Budget, BudgetEntry } from "./api";

export type BudgetSection = {
  heading: string;
  entries: BudgetEntry[];
  plannedGrosz: number;
  recordedGrosz: number;
};

const sections: { heading: string; type: BudgetEntry["type"] }[] = [
  { heading: "Wpływy", type: "income" },
  { heading: "Wydatki", type: "expense" },
  { heading: "Wpłaty na salda", type: "contribution" },
];

const sum = (amounts: (number | null)[]) => amounts.reduce<number>((total, amount) => total + (amount ?? 0), 0);

// The Budżet screen's sections, one per type of entry, each keeping the API's order and omitted when empty.
export function budgetSections(entries: BudgetEntry[]): BudgetSection[] {
  return sections.flatMap(({ heading, type }) => {
    const held = entries.filter((entry) => entry.type === type);
    return held.length ? [{
      heading,
      entries: held,
      plannedGrosz: sum(held.map(({ plannedAmountGrosz }) => plannedAmountGrosz)),
      recordedGrosz: sum(held.map(({ recordedAmountGrosz }) => recordedAmountGrosz)),
    }] : [];
  });
}

export type BudgetSummary = { remainingGrosz: number; status: { complete: boolean; text: string } };

// The entry kept from before budget entries existed: it never blocks finishing a month.
const legacyEntryID = "monthly-amount";

// Recorded income less recorded expenses, with missing amounts counted as 0, and whether
// the budget is complete in the same terms as the month's completion blockers.
export function budgetSummary({ entries }: Pick<Budget, "entries">): BudgetSummary {
  const recorded = (direction: BudgetEntry["direction"]) =>
    sum(entries.filter((entry) => entry.direction === direction).map(({ recordedAmountGrosz }) => recordedAmountGrosz));
  const missing = entries.filter(({ id, recordedAmountGrosz }) => id !== legacyEntryID && recordedAmountGrosz === null).length;
  return {
    remainingGrosz: recorded("income") - recorded("expense"),
    status: missing ? { complete: false, text: `Brakuje: ${missing} ${missing === 1 ? "kwoty" : "kwot"}` } : { complete: true, text: "Kompletne" },
  };
}

export type PlanFill = { entryId: string; amountGrosz: number };

// The month's planned amounts offered for entries still without a recorded amount. One
// without a plan has nothing to offer.
export function planFill(entries: BudgetEntry[]): PlanFill[] {
  return entries.flatMap(({ id, plannedAmountGrosz, recordedAmountGrosz }) =>
    recordedAmountGrosz === null && plannedAmountGrosz !== null
      ? [{ entryId: id, amountGrosz: plannedAmountGrosz }] : []);
}
