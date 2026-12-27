import { describe, expect, it } from "vitest";
import { emptyFoodForm, foodProblems, newPortionRow, toFoodForm, toFoodRequest } from "./foodForm";

describe("the food form", () => {
  it("fills in from a stored food and sends it back the same", () => {
    const form = toFoodForm({
      id: 3, revision: 2, name: "Płatki owsiane", basis: "g",
      macros: { calories: 372, protein: 13.5, carbs: 58.7, fat: 7 },
      barcode: "05900259000002",
      portions: [{ name: "łyżka", amount: 10 }],
    });
    expect(form).toMatchObject({ name: "Płatki owsiane", basis: "g", calories: 372, protein: 13.5, carbs: 58.7, fat: 7, barcode: "05900259000002" });
    expect(form.portions.map(({ name, amount }) => [name, amount])).toEqual([["łyżka", 10]]);
    expect(toFoodRequest(form)).toEqual({
      body: {
        name: "Płatki owsiane", basis: "g",
        macros: { calories: 372, protein: 13.5, carbs: 58.7, fat: 7 },
        barcode: "05900259000002",
        portions: [{ name: "łyżka", amount: 10 }],
      },
    });
  });

  it("leaves out a blank barcode and sends a blank portion amount as none", () => {
    const form = { ...emptyFoodForm(), name: "Mleko", basis: "ml" as const, calories: 46, protein: 3.4, carbs: 4.8, fat: 1.5, portions: [newPortionRow("szklanka")] };
    expect(toFoodRequest(form)).toEqual({
      body: { name: "Mleko", basis: "ml", macros: { calories: 46, protein: 3.4, carbs: 4.8, fat: 1.5 }, portions: [{ name: "szklanka" }] },
    });
  });

  it("asks for every blank macro before sending", () => {
    const form = { ...emptyFoodForm(), name: "Mleko", calories: 46 };
    expect(toFoodRequest(form)).toEqual({ problems: { "macros.protein": "Enter a value.", "macros.carbs": "Enter a value.", "macros.fat": "Enter a value." } });
  });

  it("puts the server's problems on the fields and portion rows that were sent", () => {
    const rows = [newPortionRow("łyżka", 10), newPortionRow("Łyżka", 0)];
    const problems = foodProblems([
      { location: "barcode", message: "Kefir already has this barcode." },
      { location: "portions[1].name", message: "There is already a portion named Łyżka." },
      { location: "body.macros.fat", message: "expected number" },
    ], rows);
    expect(problems).toEqual({
      barcode: "Kefir already has this barcode.",
      [`portion-${rows[1]?.key}.name`]: "There is already a portion named Łyżka.",
      "macros.fat": "expected number",
    });
  });
});
