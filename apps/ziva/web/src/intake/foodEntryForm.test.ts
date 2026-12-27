import { describe, expect, it } from "vitest";
import { copyOfFood, foodEntryMacros, parseAmount, toFoodAmountRequest, unitChoices, type FoodCopy } from "./foodEntryForm";

const oats: FoodCopy = {
  basis: "g",
  per100: { calories: 380, protein: 13, carbs: 60, fat: 7 },
  portions: [{ name: "łyżka", amount: 10 }, { name: "szklanka", amount: 90 }],
};

describe("parseAmount", () => {
  it("reads decimal points and decimal commas", () => {
    expect(parseAmount("50")).toBe(50);
    expect(parseAmount(" 1,5 ")).toBe(1.5);
    expect(parseAmount("0.25")).toBe(0.25);
    expect(parseAmount(",5")).toBe(0.5);
  });

  it("refuses what isn't one plain number", () => {
    for (const text of ["", " ", "abc", "1,5,0", "1.5.0", "1e3", "-2", "2 g", "1,000.5"]) expect(parseAmount(text)).toBeUndefined();
  });
});

describe("unitChoices", () => {
  it("offers the basis unit, then each portion with its amount", () => {
    expect(unitChoices(oats)).toEqual([
      { value: "g", label: "g" },
      { value: "łyżka", label: "łyżka (10 g)" },
      { value: "szklanka", label: "szklanka (90 g)" },
    ]);
  });
});

describe("foodEntryMacros", () => {
  it("scales the macros per 100 to an amount in the basis unit", () => {
    expect(foodEntryMacros(oats, 50, "g")).toEqual({ calories: 190, protein: 6.5, carbs: 30, fat: 3.5 });
  });

  it("counts a portion by its amount", () => {
    expect(foodEntryMacros(oats, 2, "łyżka")).toEqual({ calories: 76, protein: 2.6, carbs: 12, fat: 1.4 });
  });

  it("has nothing to show for a unit the food doesn't have", () => {
    expect(foodEntryMacros(oats, 2, "ml")).toBeUndefined();
  });
});

describe("toFoodAmountRequest", () => {
  it("sends the amount as a number with its unit", () => {
    expect(toFoodAmountRequest({ amount: "1,5", unit: "szklanka" })).toEqual({ body: { amount: 1.5, unit: "szklanka" } });
  });

  it("asks for an amount above 0 first", () => {
    for (const amount of ["", "0", "x"]) expect(toFoodAmountRequest({ amount, unit: "g" })).toEqual({ problems: { amount: "Enter an amount above 0." } });
  });
});

describe("copyOfFood", () => {
  it("takes what a food entry copies from a food", () => {
    expect(copyOfFood({ id: 1, revision: 1, name: "Oats", basis: "g", macros: oats.per100, portions: oats.portions })).toEqual(oats);
  });
});
