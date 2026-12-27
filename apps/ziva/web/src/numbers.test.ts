import { describe, expect, test } from "vitest";
import { formatAmount, formatMacro, formatServings, readNumber } from "./numbers";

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

describe("readNumber", () => {
  test.each([
    ["50", 50],
    [" 1.5 ", 1.5],
    [".5", 0.5],
    ["5.", 5],
    ["-2", -2],
    ["1e-7", 1e-7],
    // Commas that group thousands.
    ["1,200", 1200],
    ["-1,200", -1200],
    ["12,345,678", 12345678],
    ["1,234.5", 1234.5],
    // Any other single comma is a decimal comma.
    ["13,5", 13.5],
    [",5", 0.5],
    ["5,", 5],
    ["0,125", 0.125],
    ["1,2345", 1.2345],
    ["1234,567", 1234.567],
  ])("reads %s", (text, want) => {
    expect(readNumber(text)).toBe(want);
  });

  test.each(["1,2,3", "0,125,000", "1,23.4", "0,125.5", "1.5,2", "1.234,5", "1,5,", "1.5.0", ",", ".", "-", "abc", "2 g", "1 200", "NaN", "Infinity", "0x10", "1e999"])("refuses %s", (text) => {
    expect(readNumber(text)).toBeUndefined();
  });

  test("a blank text is no number", () => {
    expect(readNumber("")).toBeNull();
    expect(readNumber("  ")).toBeNull();
  });

  // The fields show a saved value as plain digits or with grouped thousands.
  test.each([0, 0.125, 1.234, 1.333333, 13.5, 999, 1200, 1234.5, 1234567.891, 1e-7, 1e21, -1200])("reads %d back as a field shows it", (value) => {
    expect(readNumber(String(value))).toBe(value);
    expect(readNumber(value.toLocaleString("en-US", { maximumSignificantDigits: 21 }))).toBe(value);
  });
});
