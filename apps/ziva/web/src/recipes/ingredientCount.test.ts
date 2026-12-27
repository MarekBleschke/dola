import { expect, test } from "vitest";
import { ingredientCount } from "./ingredientCount";
import type { CatalogProduct } from "../foods/foods";
import type { CustomFood, LinkedFood } from "./recipeDraft";

// 380 kcal per 100 g, and a łyżka of 10 g.
const oats: LinkedFood = {
  id: 3,
  name: "Oats",
  basis: "g",
  macros: { calories: 380, protein: 13, carbs: 60, fat: 7 },
  portions: [{ name: "łyżka", amount: 10 }],
};

// 60 kcal per 100 ml, and a porcja of 250 ml.
const milk: CatalogProduct = {
  key: "off:5900000000011",
  name: "Mleko łaciate 3,2%",
  foodName: "Mleko łaciate 3,2%",
  basis: "ml",
  macros: { calories: 60, protein: 3.2, carbs: 4.7, fat: 3.2 },
  servingSize: "250 ml",
  portions: [{ name: "porcja", amount: 250 }],
};

function row(amount: string, unit: string, food: { food?: LinkedFood; product?: CatalogProduct; custom?: CustomFood }, name = "an ingredient") {
  return { amount, unit, name, ...food };
}

// An egg typed in by hand: 140 kcal per 100 g, and 50 g in one szt.
const egg: CustomFood = { macros: { calories: 140, protein: 12, carbs: 1, fat: 10 }, perUnit: 50 };

test("a row with no food counts nothing and says nothing", () => {
  expect(ingredientCount(row("2", "szt", {}))).toBeUndefined();
});

test.each([
  ["grams of a per-100-g food", row("50", "g", { food: oats }), 190],
  ["kilograms, which convert to grams", row("0.5", "kg", { food: oats }), 1900],
  ["millilitres of a per-100-ml product", row("200", "ml", { product: milk }), 120],
  ["litres, which convert to millilitres", row("1", "l", { product: milk }), 600],
  ["litres written L", row("1", "L", { product: milk }), 600],
  ["a number of a portion", row("3", "łyżka", { food: oats }), 114],
  ["a portion named in another case", row("2", "Łyżka", { food: oats }), 76],
  ["a product's serving portion", row("1", "porcja", { product: milk }), 150],
  ["a unit with space around it", row("50", " g ", { food: oats }), 190],
  ["an amount still blank", row("", "g", { food: oats }), 0],
])("counts %s", (_name, ingredient, kcal) => {
  expect(ingredientCount(ingredient)).toMatchObject({ macros: { calories: expect.closeTo(kcal, 6) as number } });
});

test.each([
  ["a basis unit", row("0.05", "kg", { food: oats })],
  ["a portion", row("5", "łyżka", { food: oats })],
])("counts protein, fat and carbs along with kcal, in %s", (_name, ingredient) => {
  expect(ingredientCount(ingredient)).toEqual({ macros: { calories: 190, protein: 6.5, fat: 3.5, carbs: 30 } });
});

test("a unit in another case doesn't convert, as on the server", () => {
  expect(ingredientCount(row("50", "G", { food: oats }))).toEqual({
    warning: "Oats is per 100 g and has no portion called G, so this ingredient isn't counted.",
  });
});

test("grams of a per-100-ml product don't count, as there is no g to ml conversion", () => {
  expect(ingredientCount(row("200", "g", { product: milk }))).toEqual({
    warning: "Mleko łaciate 3,2% is per 100 ml and has no portion called g, so this ingredient isn't counted.",
  });
});

test("a row with no unit asks for one", () => {
  expect(ingredientCount(row("2", "", { food: oats }))).toEqual({
    warning: "Give a unit of g or a portion of Oats to count this ingredient.",
  });
});

test("a product is named by the food it would become", () => {
  expect(ingredientCount(row("2", "", { product: { ...milk, foodName: "Mleko (Łaciate)" } }))).toEqual({
    warning: "Give a unit of ml or a portion of Mleko (Łaciate) to count this ingredient.",
  });
});

test.each([
  ["grams, per 100 g", row("100", "g", { custom: egg }, "Jajko"), 140],
  ["litres, per 100 ml", row("0.5", "L", { custom: egg }, "Sok"), 700],
  ["another unit, through a portion named after it", row("2", " szt ", { custom: egg }, "Jajko"), 140],
])("counts an unsaved custom row in %s, as the food saving creates", (_name, ingredient, kcal) => {
  expect(ingredientCount(ingredient)).toMatchObject({ macros: { calories: expect.closeTo(kcal, 6) as number } });
});

test("an unsaved custom row in another unit without its grams per unit isn't counted", () => {
  expect(ingredientCount(row("2", "szt", { custom: { macros: egg.macros } }, " Jajko "))).toEqual({
    warning: "Jajko is per 100 g and has no portion called szt, so this ingredient isn't counted.",
  });
});
