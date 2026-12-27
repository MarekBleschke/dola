import { describe, expect, it } from "vitest";
import { emptyCalorieEntryFields, needsKcal, toCalorieEntryFields, toCalorieEntryRequest, type IntakeEntry } from "./intakeEntryForm";

describe("calorie entry form", () => {
  it("leaves blank protein, carbs and fat out of the request", () => {
    expect(toCalorieEntryRequest({ ...emptyCalorieEntryFields(), name: "Pizza", calories: "900", fat: " 30.5 " }))
      .toEqual({ body: { name: "Pizza", calories: 900, fat: 30.5 } });
  });

  it("needs calories before it asks the server", () => {
    expect(toCalorieEntryRequest({ ...emptyCalorieEntryFields(), name: "Pizza", calories: " " }))
      .toEqual({ problems: { calories: "Enter calories." } });
  });

  it("reads grouped thousands and decimal commas, and refuses what it can't read", () => {
    expect(toCalorieEntryRequest({ name: "Pizza", calories: "1,200", protein: "13,5", carbs: "", fat: "0,125" }))
      .toEqual({ body: { name: "Pizza", calories: 1200, protein: 13.5, fat: 0.125 } });
    expect(toCalorieEntryRequest({ name: "Pizza", calories: "1,2,3", protein: "x", carbs: "", fat: "5" }))
      .toEqual({ problems: { calories: "Enter a number.", protein: "Enter a number." } });
  });

  it("shows an entry's own values, blank where it had none", () => {
    expect(toCalorieEntryFields({ id: 1, mealTypeId: 2, kind: "calorie", name: "Soup", calories: 300, protein: 0, macros: { calories: 300, protein: 0, carbs: 0, fat: 0 } }))
      .toEqual({ name: "Soup", calories: "300", protein: "0", carbs: "", fat: "" });
  });

  it("opens a copied placeholder with blank kcal", () => {
    expect(toCalorieEntryFields(placeholder)).toEqual({ name: "Eat out", calories: "", protein: "", carbs: "", fat: "" });
  });
});

const nothing = { calories: 0, protein: 0, carbs: 0, fat: 0 };
const placeholder: IntakeEntry = { id: 2, mealTypeId: 4, kind: "calorie", name: "Eat out", planName: "Prep week", macros: nothing };

describe("needs kcal", () => {
  it("is a calorie entry without kcal", () => {
    expect(needsKcal(placeholder)).toBe(true);
    expect(needsKcal({ ...placeholder, calories: 0 })).toBe(false);
  });

  it("is never a food or recipe entry, which have no kcal of their own", () => {
    expect(needsKcal({ ...placeholder, kind: "recipe", recipe: { servings: 1 } })).toBe(false);
    expect(needsKcal({ ...placeholder, kind: "food", food: { basis: "g", per100: nothing, portions: [], amount: 50, unit: "g" } })).toBe(false);
  });
});
