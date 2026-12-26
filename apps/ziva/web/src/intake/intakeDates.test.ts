import { describe, expect, it } from "vitest";
import { addDays, isCalendarDate, toCalendarDate, weekJump, weekOf, dayPath } from "./intakeDates";

describe("intake dates", () => {
  it("names a moment by the device's own calendar date", () => {
    expect(toCalendarDate(new Date(2026, 11, 5, 23, 59))).toBe("2026-12-05");
    expect(toCalendarDate(new Date(2026, 0, 1, 0, 0))).toBe("2026-01-01");
  });

  it("moves by whole days across months, years and leap days", () => {
    expect(addDays("2026-12-31", 1)).toBe("2027-01-01");
    expect(addDays("2024-03-01", -1)).toBe("2024-02-29");
    expect(addDays("2026-12-05", -7)).toBe("2026-11-28");
  });

  it("puts a date in its week from Monday to Sunday", () => {
    expect(weekOf("2026-12-05")).toEqual(["2026-11-30", "2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05", "2026-12-06"]);
    expect(weekOf("2026-11-30")[0]).toBe("2026-11-30");
    expect(weekOf("2026-12-06")[0]).toBe("2026-11-30");
  });

  it("jumps a week to today when today is in it, else to its Monday", () => {
    const today = "2026-12-09"; // a Wednesday
    expect(weekJump("2026-12-03", 1, today)).toBe("2026-12-09");
    expect(weekJump("2026-12-17", -1, today)).toBe("2026-12-09");
    expect(weekJump("2026-12-09", 1, today)).toBe("2026-12-14");
    expect(weekJump("2026-12-13", -1, today)).toBe("2026-11-30");
    expect(weekJump("2026-12-09", -2, today)).toBe("2026-11-23");
  });

  it("accepts only real dates written as YYYY-MM-DD", () => {
    expect(isCalendarDate("2024-02-29")).toBe(true);
    expect(isCalendarDate("2025-02-29")).toBe(false);
    expect(isCalendarDate("2026-12-5")).toBe(false);
    expect(isCalendarDate("today")).toBe(false);
  });

  it("leaves today's date out of its address", () => {
    expect(dayPath("2026-12-31", "2026-12-31")).toBe("/intake");
    expect(dayPath("2026-12-30", "2026-12-31")).toBe("/intake/2026-12-30");
  });
});
