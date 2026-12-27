import { describe, expect, it } from "vitest";
import { recipeEntryMacros, servingsLabel, toServingsRequest } from "./recipeEntryForm";

const chili = { calories: 500, protein: 30, carbs: 40, fat: 20 };

describe("recipeEntryMacros", () => {
  it("multiplies the macros per serving by the servings", () => {
    expect(recipeEntryMacros(chili, 1.5)).toEqual({ calories: 750, protein: 45, carbs: 60, fat: 30 });
  });

  it("knows nothing of a recipe whose macros are unknown", () => {
    expect(recipeEntryMacros(undefined, 2)).toBeUndefined();
  });
});

describe("toServingsRequest", () => {
  it("reads fractions with a decimal comma or point", () => {
    expect(toServingsRequest("1,5")).toEqual({ body: { servings: 1.5 } });
    expect(toServingsRequest(" .25 ")).toEqual({ body: { servings: 0.25 } });
  });

  it("asks for servings above 0", () => {
    for (const text of ["", "0", "abc", "-1", "1,2,3"]) expect(toServingsRequest(text)).toEqual({ problems: { servings: "Enter servings above 0." } });
  });
});

describe("servingsLabel", () => {
  it("says serving for exactly one", () => {
    expect(servingsLabel(1)).toBe("1 serving");
    expect(servingsLabel(0.5)).toBe("0.5 servings");
    expect(servingsLabel(2)).toBe("2 servings");
  });
});
