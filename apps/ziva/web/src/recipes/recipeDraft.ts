import type { components } from "../api/schema";
import type { Food } from "../foods/foodForm";
import type { CatalogProduct } from "../foods/foods";

export type RecipeDocument = components["schemas"]["RecipeDocument"];
type RecipeRequest = components["schemas"]["RecipeDraft"];
export type Macros = components["schemas"]["Macros"];
type Problem = components["schemas"]["ErrorDetail"];

// A row's key outlives its position, so its problems stay with it when another
// row is removed or the rows are reordered. Warnings come from parsing a
// quick-add line and aren't saved.
export type LinkedFood = components["schemas"]["LinkedFood"];

// A row's food is the food it counts as. A row may instead hold a Catalog
// product picked for it, which saving copies into a food, or finds the food
// copied before. Its warnings come from parsing a quick-add line; an edit
// settles them, and they aren't saved. Whether it counts, and its kcal, are
// worked out from the row as it stands (see ingredientCount).
// A custom row may instead hold its own macros, which saving turns into a new
// food named after the row. A row given Don't count is uncounted, so saving
// keeps it unlinked rather than linking it by its name.
export type IngredientRow = {
  key: number;
  amount: string;
  unit: string;
  name: string;
  food?: LinkedFood;
  product?: CatalogProduct;
  custom?: CustomFood;
  uncounted?: true;
  warnings?: string[];
};

// A custom ingredient's macros per 100 of its basis, and how much of the basis
// one of its unit is, when the unit isn't a mass or volume.
export type CustomFood = { macros: Macros; perUnit?: number };

type NewFood = components["schemas"]["NewFood"];

// Units counted without a portion, in grams or millilitres as the server counts
// them; any other unit needs a portion named after it.
const gramUnits = ["g", "kg"];
const millilitreUnits = ["ml", "l", "L"];

// A custom food is per 100 ml when its unit is a volume, otherwise per 100 g.
export function customBasis(unit: string): "g" | "ml" {
  return millilitreUnits.includes(unit.trim()) ? "ml" : "g";
}

// Whether a custom food in unit needs to know the grams in one of it to count.
export function asksPerUnit(unit: string) {
  const trimmed = unit.trim();
  return trimmed !== "" && !gramUnits.includes(trimmed) && !millilitreUnits.includes(trimmed);
}

// The food a custom row becomes when saved, as it stands when saved.
export function newFoodOf({ name, unit, custom }: IngredientRow): NewFood | undefined {
  if (!custom) return undefined;
  const withPortion = asksPerUnit(unit) && custom.perUnit !== undefined;
  return {
    name,
    basis: customBasis(unit),
    macros: custom.macros,
    portion: withPortion ? { name: unit.trim(), amount: custom.perUnit } : undefined,
  };
}

// A recipe as the form holds it. Numbers stay text, as typed, until they're saved.
// The four macros are the macro override: all filled in, or all blank for none.
// variantGroupId is the variant group the recipe belongs to, null for none.
export type RecipeDraft = {
  name: string;
  servings: string;
  tags: string;
  calories: string;
  protein: string;
  carbs: string;
  fat: string;
  ingredients: IngredientRow[];
  description: string;
  variantGroupId: number | null;
};

let lastRowKey = 0;

export function newRow(row: Omit<IngredientRow, "key"> = { amount: "", unit: "", name: "" }): IngredientRow {
  lastRowKey += 1;
  return { ...row, key: lastRowKey };
}

// What a row counts as once a food or Catalog product is picked for it.
function pickedFood(picked: Food | CatalogProduct): Pick<IngredientRow, "food" | "product" | "custom" | "uncounted"> {
  if ("key" in picked) return { food: undefined, product: picked, custom: undefined, uncounted: undefined };
  const { id, name, basis, macros, portions } = picked;
  return { food: { id, name, basis, macros, portions }, product: undefined, custom: undefined, uncounted: undefined };
}

function pickedName(picked: Food | CatalogProduct) {
  return "key" in picked ? picked.foodName : picked.name;
}

// A new row for a food or Catalog product picked in a search: named after it,
// measured in its basis unit, and waiting for its amount.
export function pickedRow(picked: Food | CatalogProduct): IngredientRow {
  return newRow({ amount: "", unit: picked.basis, name: pickedName(picked), ...pickedFood(picked) });
}

// The row with another food or Catalog product swapped in, and renamed after
// it. Its amount and unit stay as typed.
export function swappedRow(row: IngredientRow, picked: Food | CatalogProduct): IngredientRow {
  return { ...row, name: pickedName(picked), ...pickedFood(picked), warnings: undefined };
}

// The row with its food dropped, so it isn't counted (Don't count).
export function uncountedRow(row: IngredientRow): IngredientRow {
  return { ...row, food: undefined, product: undefined, custom: undefined, uncounted: true, warnings: undefined };
}

export const emptyDraft: RecipeDraft = {
  name: "",
  servings: "1",
  tags: "",
  calories: "",
  protein: "",
  carbs: "",
  fat: "",
  ingredients: [],
  description: "",
  variantGroupId: null,
};

export function toDraft(recipe: RecipeDocument): RecipeDraft {
  return {
    name: recipe.name,
    servings: String(recipe.servings),
    tags: recipe.tags.join(", "),
    calories: overrideText(recipe.macroOverride?.calories),
    protein: overrideText(recipe.macroOverride?.protein),
    carbs: overrideText(recipe.macroOverride?.carbs),
    fat: overrideText(recipe.macroOverride?.fat),
    // The server's warnings aren't kept: the form works out its own as the rows change.
    ingredients: recipe.ingredients.map(({ amount, unit, name, food }) => newRow({ amount: String(amount), unit: unit ?? "", name, food })),
    description: recipe.description,
    variantGroupId: recipe.variantGroup?.id ?? null,
  };
}

function overrideText(value: number | undefined) {
  return value === undefined ? "" : String(value);
}

export const macroFields = ["calories", "protein", "fat", "carbs"] as const;
type MacroField = (typeof macroFields)[number];

// The macro override the form holds: all four values, none, or the blank fields
// of one that is only partly filled in.
export function macroOverrideOf(draft: RecipeDraft): { override: Macros | undefined } | { missing: MacroField[] } {
  const missing = macroFields.filter((field) => draft[field].trim() === "");
  if (missing.length === macroFields.length) return { override: undefined };
  if (missing.length > 0) return { missing };
  return {
    override: {
      calories: Number(draft.calories),
      protein: Number(draft.protein),
      carbs: Number(draft.carbs),
      fat: Number(draft.fat),
    },
  };
}

function overrideOf(draft: RecipeDraft) {
  const result = macroOverrideOf(draft);
  return "override" in result ? result.override : undefined;
}

export function toRequest(draft: RecipeDraft): RecipeRequest {
  return {
    name: draft.name,
    // A cleared field goes as 0, because the server would default a missing one to 1.
    servings: Number(draft.servings),
    tags: draft.tags.split(","),
    macroOverride: overrideOf(draft),
    ingredients: draft.ingredients.map((row) => ({
      amount: row.amount === "" ? undefined : Number(row.amount),
      unit: row.unit,
      name: row.name,
      foodId: row.food?.id,
      catalogKey: row.product?.key,
      newFood: newFoodOf(row),
      uncounted: row.uncounted,
    })),
    description: draft.description,
    variantGroupId: draft.variantGroupId,
  };
}

export type FieldProblems = Record<string, string>;

type RowField = "amount" | "name" | "foodId" | "catalogKey" | "newFood";

export function rowField(row: IngredientRow, field: RowField) {
  return `ingredient-${row.key}.${field}`;
}

// Turns the server's body paths into form fields, for the rows that were sent.
// A custom row's food has no fields of its own once added, so its problems
// are the row's.
export function fieldProblems(problems: Problem[], rows: IngredientRow[]): FieldProblems {
  const found: FieldProblems = {};
  for (const { location = "", message = "" } of problems) {
    const match = /^ingredients\[(\d+)\]\.(amount|name|foodId|catalogKey|newFood)(?:\.|$)/.exec(location);
    const row = match && rows[Number(match[1])];
    found[row ? rowField(row, match[2] as RowField) : location] = message;
  }
  return found;
}
