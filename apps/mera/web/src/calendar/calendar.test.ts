import { expect, it } from "vitest";
import { defaultDay, inYear, isDay } from "./calendar";

it.each([
  ["2026-03", 2027, "2027-03"],
  ["2026-12", 2025, "2025-12"],
  ["2026-03", 1, "0001-03"],
  ["0001-01", 9999, "9999-01"],
])("%s moved to %i is %s", (month, year, expected) => {
  expect(inYear(month, year)).toBe(expected);
});

it.each([
  ["2026-03", "2026-03-15"],
  ["2026-02", "2026-02-28"],
  ["2024-02", "2024-02-29"],
  ["2025-12", "2025-12-31"],
  ["2026-04", "2026-04-01"],
])("a transaction in %s is on %s by default", (month, expected) => {
  expect(defaultDay(month, "2026-03-15")).toBe(expected);
});

it("tells a day from other texts", () => {
  expect(["2026-02-28", "2024-02-29"].every(isDay)).toBe(true);
  expect(["", "2026-02-29", "2026-02", "2026-13-01", "0000-01-01", "12026-01-01"].some(isDay)).toBe(false);
});
