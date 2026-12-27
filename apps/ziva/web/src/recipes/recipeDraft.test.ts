import { expect, test } from "vitest";
import type { CatalogProduct } from "../foods/foods";
import { emptyDraft, macroOverrideOf, newRow, swappedRow, toDraft, toRequest, uncountedRow, type RecipeDocument, type RecipeDraft } from "./recipeDraft";

const macros = { calories: 320, protein: 18, carbs: 45, fat: 6 };

function recipe(macroOverride: RecipeDocument["macroOverride"]): RecipeDocument {
  return {
    id: 7, revision: 1, name: "Soup", servings: 2, tags: [], ingredients: [], description: "", usedBy: [],
    macroOverride, macros: macroOverride, computed: { macros: null, counted: 0, total: 0 }, variantGroup: null,
  };
}

function draft(calories: string, protein: string, carbs: string, fat: string): RecipeDraft {
  return { ...emptyDraft, calories, protein, carbs, fat };
}

test("a recipe's variant group goes through the form untouched, so a save keeps it", () => {
  const grouped = { ...recipe(null), variantGroup: { id: 3, name: "Owsianka" } };

  expect(toRequest(toDraft(grouped)).variantGroupId).toBe(3);
  expect(toRequest(toDraft(recipe(null))).variantGroupId).toBeNull();
  expect(toRequest(emptyDraft).variantGroupId).toBeNull();
});

test("a new recipe starts with no override, so its macros are unknown", () => {
  expect(toRequest(emptyDraft).macroOverride).toBeUndefined();
});

test("a recipe's override fills the form", () => {
  expect(toDraft(recipe(macros))).toMatchObject({ calories: "320", protein: "18", carbs: "45", fat: "6" });
});

test("a recipe without an override leaves the macro fields blank, not 0", () => {
  expect(toDraft(recipe(null))).toMatchObject({ calories: "", protein: "", carbs: "", fat: "" });
});

test.each([
  ["all four values", draft("320", "18", "45", "6"), { override: macros }],
  ["zeros", draft("0", "0", "0", "0"), { override: { calories: 0, protein: 0, carbs: 0, fat: 0 } }],
  ["all four blank", draft("", "", "", ""), { override: undefined }],
  ["blanks that are only spaces", draft(" ", "", "", ""), { override: undefined }],
])("the override from %s", (_name, form, expected) => {
  expect(macroOverrideOf(form)).toEqual(expected);
});

test("an override missing a value names the blank fields", () => {
  expect(macroOverrideOf(draft("320", "", "45", ""))).toEqual({ missing: ["protein", "fat"] });
});

test("a request carries the override", () => {
  expect(toRequest(draft("320", "18", "45", "6")).macroOverride).toEqual(macros);
});

test("an ingredient keeps its food through the form; its kcal and warning are worked out as it is edited", () => {
  const oats = { id: 3, name: "Oats", basis: "g" as const, macros, portions: [] };
  const linked: RecipeDocument = {
    ...recipe(null),
    ingredients: [
      { amount: 2, unit: "cup", name: "oats", food: oats, counted: false, warning: "Oats is per 100 g and has no portion called cup, so this ingredient isn't counted." },
      { amount: 1, name: "salt", counted: false },
    ],
  };

  const form = toDraft(linked);

  expect(form.ingredients[0]).toMatchObject({ food: oats });
  expect(form.ingredients.map((row) => row.warnings)).toEqual([undefined, undefined]);
  expect(toRequest(form).ingredients).toEqual([
    { amount: 2, unit: "cup", name: "oats", foodId: 3 },
    { amount: 1, unit: "", name: "salt", foodId: undefined },
  ]);
});

const oatFood = { id: 3, name: "Oats", basis: "g" as const, macros, portions: [{ name: "łyżka", amount: 10 }] };
const milkProduct: CatalogProduct = {
  key: "off:5900000000011", name: "Mleko łaciate 3,2%", foodName: "Mleko łaciate 3,2%", basis: "ml",
  macros: { calories: 60, protein: 3.2, carbs: 4.7, fat: 3.2 }, portions: [{ name: "porcja", amount: 250 }],
};

test("swapping a row's food renames the row after it and keeps its amount and unit", () => {
  const row = newRow({ amount: "250", unit: "ml", name: "oats", food: oatFood, warnings: ["a quick-add warning"] });

  expect(swappedRow(row, milkProduct)).toEqual({ key: row.key, amount: "250", unit: "ml", name: "Mleko łaciate 3,2%", food: undefined, product: milkProduct, warnings: undefined });
  expect(swappedRow({ ...row, food: undefined, product: milkProduct }, { ...oatFood, revision: 1, barcode: "05900259000002" })).toEqual({
    key: row.key, amount: "250", unit: "ml", name: "Oats", food: oatFood, product: undefined, warnings: undefined,
  });
});

test("a row stops counting when its food is dropped, and keeps its name", () => {
  const row = newRow({ amount: "250", unit: "ml", name: "milk", product: milkProduct });

  expect(uncountedRow(row)).toEqual({ key: row.key, amount: "250", unit: "ml", name: "milk", food: undefined, product: undefined, uncounted: true, warnings: undefined });
});

test("a row not counted is saved as Don't count, so saving doesn't link it by its name", () => {
  const row = uncountedRow(newRow({ amount: "60", unit: "g", name: "Oats", food: oatFood }));

  expect(toRequest({ ...emptyDraft, ingredients: [row] }).ingredients?.[0]).toMatchObject({ name: "Oats", foodId: undefined, uncounted: true });
  expect(toRequest({ ...emptyDraft, ingredients: [swappedRow(row, { ...oatFood, revision: 1 })] }).ingredients?.[0]?.uncounted).toBeUndefined();
});

test("swapping a custom row's food, or not counting it, drops its own macros", () => {
  const row = newRow({ amount: "2", unit: "szt", name: "Jajko", custom: { macros, perUnit: 50 } });

  expect(swappedRow(row, { ...oatFood, revision: 1 }).custom).toBeUndefined();
  expect(uncountedRow(row).custom).toBeUndefined();
  expect(toRequest({ ...emptyDraft, ingredients: [uncountedRow(row)] }).ingredients?.[0]?.newFood).toBeUndefined();
});

test.each([
  ["a mass, per 100 g with no portion", "200", "g", { basis: "g", portion: undefined }],
  ["a volume, per 100 ml", "1", "L", { basis: "ml", portion: undefined }],
  ["another unit, per 100 g with a portion named after it", "2", "szt", { basis: "g", portion: { name: "szt", amount: 50 } }],
])("a custom row in %s sends its new food as it stands at save", (_, amount, unit, food) => {
  const egg = newRow({ amount, unit, name: "Jajko", custom: { macros, perUnit: 50 } });

  expect(toRequest({ ...emptyDraft, ingredients: [egg] }).ingredients?.[0]?.newFood).toEqual({ name: "Jajko", macros, ...food });
});
