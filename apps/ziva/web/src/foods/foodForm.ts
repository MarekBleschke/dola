import type { TypedNumber } from "@marekbleschke/ui";
import type { components } from "../api/schema";

export type Food = components["schemas"]["Food"];
type FoodRequest = components["schemas"]["FoodDraft"];
type Problem = components["schemas"]["ErrorDetail"];
export type Basis = Food["basis"];

// A row's key outlives its position, so its problems stay with it when another
// row is removed.
export type PortionRow = { key: number; name: string; amount: TypedNumber };

// The fields distinguish a blank number from text that can't be read.
export type FoodForm = {
  name: string;
  basis: Basis;
  calories: TypedNumber;
  protein: TypedNumber;
  carbs: TypedNumber;
  fat: TypedNumber;
  barcode: string;
  portions: PortionRow[];
};

export const foodMacroFields = ["calories", "protein", "fat", "carbs"] as const;

let lastRowKey = 0;

export function newPortionRow(name = "", amount: TypedNumber = null): PortionRow {
  lastRowKey += 1;
  return { key: lastRowKey, name, amount };
}

export function emptyFoodForm(seed: Partial<FoodForm> = {}): FoodForm {
  return { name: "", basis: "g", calories: null, protein: null, carbs: null, fat: null, barcode: "", portions: [], ...seed };
}

export function toFoodForm(food: Food): FoodForm {
  return {
    name: food.name,
    basis: food.basis,
    ...food.macros,
    barcode: food.barcode ?? "",
    portions: food.portions.map(({ name, amount }) => newPortionRow(name, amount)),
  };
}

// The request a form makes, or the fields it needs before sending it.
export function toFoodRequest(form: FoodForm): { body: FoodRequest } | { problems: Record<string, string> } {
  const problems: Record<string, string> = {};
  const macros: FoodRequest["macros"] = { calories: 0, protein: 0, carbs: 0, fat: 0 };
  for (const field of foodMacroFields) {
    const value = form[field];
    if (typeof value === "number") macros[field] = value;
    else problems[`macros.${field}`] = value === null ? "Enter a value." : "Enter a number.";
  }
  const portions = form.portions.map((row) => {
    if (row.amount === undefined) problems[portionField(row, "amount")] = "Enter a number.";
    return typeof row.amount === "number" ? { name: row.name, amount: row.amount } : { name: row.name };
  });
  if (Object.keys(problems).length > 0) return { problems };
  const body: FoodRequest = { name: form.name, basis: form.basis, macros, portions };
  if (form.barcode.trim() !== "") body.barcode = form.barcode;
  return { body };
}

export function portionField(row: PortionRow, field: "name" | "amount") {
  return `portion-${row.key}.${field}`;
}

// Turns the server's body paths into form fields, for the portion rows that were sent.
export function foodProblems(problems: Problem[], rows: PortionRow[]): Record<string, string> {
  const found: Record<string, string> = {};
  for (const { location = "", message = "" } of problems) {
    const path = location.replace(/^body\./, "");
    const match = /^portions\[(\d+)\]\.(name|amount)$/.exec(path);
    const row = match && rows[Number(match[1])];
    found[row ? portionField(row, match[2] as "name" | "amount") : path] = message;
  }
  return found;
}
