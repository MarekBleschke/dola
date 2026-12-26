import { expect, test } from "vitest";
import type { BudgetEntry } from "./api";
import { budgetSections, budgetSummary, planFill } from "./budget-sections";

function entry(id: string, direction: BudgetEntry["direction"], kind: BudgetEntry["kind"],
  plannedAmountGrosz: number | null, recordedAmountGrosz: number | null): BudgetEntry {
  return {
    id, name: id, direction, kind, plannedAmountGrosz, recordedAmountGrosz,
    defaultAmountGrosz: null, plannedOverrideGrosz: null, type: direction,
  };
}

const contribution = (each: BudgetEntry): BudgetEntry => ({ ...each, type: "contribution", destination: { id: "holiday", name: "Wakacje" } });

test("divides entries by type into sections with their totals, in API order", () => {
  const salary = entry("salary", "income", "fixed", 800000, 800000);
  const rent = entry("rent", "expense", "fixed", 250000, 250000);
  const food = entry("food", "expense", "variable", 150000, null);
  const bonus = entry("bonus", "income", "variable", null, 20000);
  const fun = entry("fun", "expense", "variable", 40000, 35050);
  const trip = contribution(entry("trip", "expense", "variable", null, 7000));
  const kitchen = contribution(entry("kitchen", "expense", "fixed", 60000, 50000));

  const sections = budgetSections([trip, food, salary, rent, kitchen, bonus, fun]);

  expect(sections.map(({ heading, entries, plannedGrosz, recordedGrosz }) => ({
    heading, ids: entries.map(({ id }) => id), plannedGrosz, recordedGrosz,
  }))).toEqual([
    { heading: "Wpływy", ids: ["salary", "bonus"], plannedGrosz: 800000, recordedGrosz: 820000 },
    { heading: "Wydatki", ids: ["food", "rent", "fun"], plannedGrosz: 440000, recordedGrosz: 285050 },
    { heading: "Wpłaty na salda", ids: ["trip", "kitchen"], plannedGrosz: 60000, recordedGrosz: 57000 },
  ]);
  // An empty one is left out.
  expect(budgetSections([trip, salary]).map(({ heading }) => heading)).toEqual(["Wpływy", "Wpłaty na salda"]);
  expect(budgetSections([])).toEqual([]);
});

test("counts every expense in what remains, and a missing amount as 0", () => {
  const savings = contribution(entry("savings", "expense", "variable", null, 25000));
  const salary = entry("salary", "income", "fixed", 500000, 500000);
  const rent = entry("rent", "expense", "fixed", 250000, 260000);
  const food = entry("food", "expense", "variable", 100000, null);
  const entries = [savings, salary, rent, food];

  expect(budgetSummary({ entries }).remainingGrosz).toBe(215000);
  expect(budgetSummary({ entries: [rent] }).remainingGrosz).toBe(-260000);
});

test("is complete when every entry has a recorded amount, and otherwise counts the missing ones", () => {
  const salary = entry("salary", "income", "fixed", 500000, 500000);
  const rent = entry("rent", "expense", "fixed", 250000, 0);
  const food = entry("food", "expense", "variable", null, null);
  const fun = entry("fun", "expense", "variable", null, null);
  const legacy = entry("monthly-amount", "expense", "variable", null, null);

  expect(budgetSummary({ entries: [salary, rent, legacy] }).status).toEqual({ complete: true, text: "Kompletne" });
  expect(budgetSummary({ entries: [salary, food] }).status).toEqual({ complete: false, text: "Brakuje: 1 kwoty" });
  expect(budgetSummary({ entries: [food, rent, fun] }).status).toEqual({ complete: false, text: "Brakuje: 2 kwot" });
});

test("offers the planned amount of each blank entry with a plan, including a planned zero", () => {
  const entries = [
    entry("salary", "income", "fixed", 800000, null),
    entry("rent", "expense", "fixed", 250000, 260000),
    entry("food", "expense", "variable", 150000, null),
    entry("gift", "expense", "variable", null, null),
    entry("gym", "expense", "fixed", 0, null),
    entry("water", "expense", "fixed", 5000, 0),
  ];

  expect(planFill(entries)).toEqual([
    { entryId: "salary", amountGrosz: 800000 },
    { entryId: "food", amountGrosz: 150000 },
    { entryId: "gym", amountGrosz: 0 },
  ]);
});
