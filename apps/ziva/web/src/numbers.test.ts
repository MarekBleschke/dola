import { describe, expect, test } from "vitest";
import { formatAmount, formatMacro, formatServings } from "./numbers";

// These tables copy the Go formatter's: internal/mealprep/domain/format_test.go.
describe("formatMacro", () => {
  test.each([
    ["integer value", 400.0, "400"],
    ["one decimal place", 1.5, "1.5"],
    ["rounds to one decimal", 1.55, "1.6"],
    ["trims long decimals", 333.333, "333.3"],
    ["trims to one decimal", 400.1731, "400.2"],
    ["rounds up to an integer", 2.96, "3"],
    ["rounds down", 2.94, "2.9"],
    ["rounds to integer", 2.01, "2"],
    ["zero", 0, "0"],
    ["large integer", 2500, "2500"],
    ["large value", 2500.5, "2500.5"],
    ["large value with decimals", 1500.75, "1500.8"],
    ["small fraction", 0.3, "0.3"],
    ["very small rounds to zero", 0.04, "0"],
  ])("%s", (_, value, want) => {
    expect(formatMacro(value)).toBe(want);
  });
});

describe("formatAmount", () => {
  test.each([
    ["integer value", 400.0, "400"],
    ["one decimal strips trailing zero", 1.5, "1.5"],
    ["two decimal places", 1.55, "1.55"],
    ["rounds to two decimals", 1.555, "1.56"],
    ["trims long decimals", 333.333, "333.33"],
    ["trims to two decimals", 400.1731, "400.17"],
    ["rounds up", 2.956, "2.96"],
    ["rounds down", 2.944, "2.94"],
    ["rounds to integer", 2.001, "2"],
    ["zero", 0, "0"],
    ["large value", 1500.75, "1500.75"],
    ["small fraction", 0.3, "0.3"],
    ["very small rounds to zero", 0.004, "0"],
    ["small value with two digits", 0.05, "0.05"],
    ["three decimals trimmed", 0.333, "0.33"],
  ])("%s", (_, value, want) => {
    expect(formatAmount(value)).toBe(want);
  });

  // The one addition to the Go table: large amounts read better in kg and L.
  test.each([
    ["grams below 1000 stay", 999, "g", "999 g"],
    ["1000 g is 1 kg", 1000, "g", "1 kg"],
    ["grams above 1000", 1500, "g", "1.5 kg"],
    ["kilograms round like any amount", 1234.5, "g", "1.23 kg"],
    ["millilitres below 1000 stay", 999, "ml", "999 ml"],
    ["1000 ml is 1 L", 1000, "ml", "1 L"],
    ["millilitres above 1000", 2250, "ml", "2.25 L"],
    ["only exactly g matches", 1500, "G", "1500 G"],
    ["only exactly ml matches", 1500, "ML", "1500 ML"],
    ["other units stay", 1500, "tbsp", "1500 tbsp"],
    ["kg as entered stays", 1500, "kg", "1500 kg"],
  ])("%s", (_, value, unit, want) => {
    expect(formatAmount(value, unit)).toBe(want);
  });

  test("an amount without a unit is only its number", () => {
    expect(formatAmount(1500)).toBe("1500");
  });
});

describe("formatServings", () => {
  test.each([
    ["integer value", 2.0, "2"],
    ["fraction", 1.25, "1.25"],
    ["quarter", 2.5, "2.5"],
    ["third", 1.333333, "1.33333"],
    ["zero", 0.0, "0"],
    ["large integer", 10.0, "10"],
    ["small fraction", 0.5, "0.5"],
  ])("%s", (_, value, want) => {
    expect(formatServings(value)).toBe(want);
  });
});
