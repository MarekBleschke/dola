// @vitest-environment jsdom
import { beforeEach, describe, expect, it } from "vitest";
import { readCollapsedMealTypes, toggleCollapsedMealType } from "./collapsedMealTypes";

describe("collapsed meal types", () => {
  beforeEach(() => localStorage.clear());

  it("starts with every meal type expanded", () => {
    expect(readCollapsedMealTypes()).toEqual([]);
  });

  it("remembers each meal type's state on this device", () => {
    toggleCollapsedMealType(2);
    toggleCollapsedMealType(4);
    toggleCollapsedMealType(2);
    expect(readCollapsedMealTypes()).toEqual([4]);
  });

  it("treats what it can't read as nothing collapsed", () => {
    localStorage.setItem("intake-collapsed-meal-types-v1", "not json");
    expect(readCollapsedMealTypes()).toEqual([]);
    localStorage.setItem("intake-collapsed-meal-types-v1", "{\"a\":1}");
    expect(readCollapsedMealTypes()).toEqual([]);
  });
});
