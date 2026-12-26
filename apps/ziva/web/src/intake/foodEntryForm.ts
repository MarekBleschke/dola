import type { components } from "../api/schema";
import { formatAmount } from "../numbers";
import type { Food } from "../foods/foodForm";
import type { CatalogProduct } from "../foods/foods";

type Macros = components["schemas"]["IntakeMacros"];
type FoodAmountRequest = components["schemas"]["FoodAmount"];
export type IntakeFoodEntry = components["schemas"]["IntakeFoodEntry"];

// What a food entry copies from its food, and all it counts from.
export type FoodCopy = Pick<IntakeFoodEntry, "basis" | "per100" | "portions">;

// How much of a food, as the form holds it: the amount stays text, as typed.
export type FoodAmountForm = { amount: string; unit: string };

export function copyOfFood(food: Food): FoodCopy {
  return { basis: food.basis, per100: food.macros, portions: food.portions };
}

// What an entry will copy from the food a Catalog product becomes when the
// entry is added.
export function copyOfProduct(product: CatalogProduct): FoodCopy {
  return { basis: product.basis, per100: product.macros, portions: product.portions };
}

// One plain number of 0 or more, with a decimal point or a decimal comma.
export function parseAmount(text: string): number | undefined {
  const normal = text.trim().replace(",", ".");
  if (!/^(\d+\.?\d*|\.\d+)$/.test(normal)) return undefined;
  return Number(normal);
}

// A food is eaten in its basis unit or in one of its portions.
export function unitChoices(copy: FoodCopy) {
  return [
    { value: copy.basis, label: copy.basis },
    ...copy.portions.map(({ name, amount }) => ({ value: name, label: `${name} (${formatAmount(amount, copy.basis)})` })),
  ];
}

// The macros of amount in unit, or undefined when unit isn't one the food has.
export function foodEntryMacros(copy: FoodCopy, amount: number, unit: string): Macros | undefined {
  const portion = copy.portions.find(({ name }) => name === unit);
  const quantity = unit === copy.basis ? amount : portion ? amount * portion.amount : undefined;
  if (quantity === undefined) return undefined;
  const { calories, protein, carbs, fat } = copy.per100;
  return { calories: (calories * quantity) / 100, protein: (protein * quantity) / 100, carbs: (carbs * quantity) / 100, fat: (fat * quantity) / 100 };
}

// The request a form makes, or the amount it needs first.
export function toFoodAmountRequest(form: FoodAmountForm): { body: Required<FoodAmountRequest> } | { problems: Record<string, string> } {
  const amount = parseAmount(form.amount);
  if (amount === undefined || amount <= 0) return { problems: { amount: "Enter an amount above 0." } };
  return { body: { amount, unit: form.unit } };
}
