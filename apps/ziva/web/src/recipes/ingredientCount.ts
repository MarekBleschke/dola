import type { CatalogProduct } from "../foods/foods";
import { asksPerUnit, customBasis, type IngredientRow } from "./recipeDraft";

type Macros = { calories: number; protein: number; fat: number; carbs: number };
export type IngredientCount = { macros: Macros } | { warning: string };

// The only unit conversions there are, matched exactly: kg to g, and L or l to ml.
const baseUnits: Record<string, { unit: string; factor: number }> = {
  kg: { unit: "g", factor: 1000 },
  L: { unit: "ml", factor: 1000 },
  l: { unit: "ml", factor: 1000 },
};

// What a row adds to its recipe as it is typed, counted as the server counts
// it on save: its amount in its food's basis unit (after kg→g and L→ml), or a
// number of one of the food's portions, named in any case. A Catalog product
// counts as the food saving would copy it into, and a custom row with macros as
// the food saving would create for it. A row with no food counts
// nothing, undefined; one whose unit doesn't count gets the server's warning.
// A blank amount counts as 0.
export function ingredientCount(row: Pick<IngredientRow, "amount" | "unit" | "name" | "food" | "product" | "custom">): IngredientCount | undefined {
  const food = row.food ?? (row.product && fromProduct(row.product)) ?? (row.custom && fromCustom(row));
  if (!food) return undefined;
  const amount = Number(row.amount) || 0;
  const unit = row.unit.trim();
  const base = baseUnits[unit];
  if ((base?.unit ?? unit) === food.basis) {
    return { macros: macrosOf(food.macros, amount * (base?.factor ?? 1)) };
  }
  const portion = unit === "" ? undefined : food.portions.find(({ name }) => sameText(name, unit));
  if (portion) return { macros: macrosOf(food.macros, amount * portion.amount) };
  if (unit === "") return { warning: `Give a unit of ${food.basis} or a portion of ${food.name} to count this ingredient.` };
  return { warning: `${food.name} is per 100 ${food.basis} and has no portion called ${unit}, so this ingredient isn't counted.` };
}

// The macros of an amount in the basis unit, from those per 100.
function macrosOf({ calories, protein, fat, carbs }: Macros, amount: number): Macros {
  const of = (per100: number) => (per100 * amount) / 100;
  return { calories: of(calories), protein: of(protein), fat: of(fat), carbs: of(carbs) };
}

function fromProduct(product: CatalogProduct) {
  return { name: product.foodName, basis: product.basis, macros: product.macros, portions: product.portions };
}

// A custom row's food is per 100 g, or ml for a volume, with a portion named
// after its unit when it says how much of the basis one of the unit is.
function fromCustom({ name, unit, custom }: Pick<IngredientRow, "name" | "unit" | "custom">) {
  if (!custom) return undefined;
  const withPortion = asksPerUnit(unit) && custom.perUnit !== undefined;
  return {
    name: name.trim(),
    basis: customBasis(unit),
    macros: custom.macros,
    portions: withPortion ? [{ name: unit.trim(), amount: custom.perUnit ?? 0 }] : [],
  };
}

// Go's strings.EqualFold, near enough for portion names.
function sameText(a: string, b: string) {
  return a.toLowerCase() === b.toLowerCase();
}
