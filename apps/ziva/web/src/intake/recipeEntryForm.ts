import type { components } from "../api/schema";
import { formatServings } from "../numbers";
import { parseAmount } from "./foodEntryForm";

type Macros = components["schemas"]["IntakeMacros"];
type ServingsRequest = components["schemas"]["RecipeServings"];
export type IntakeRecipe = components["schemas"]["IntakeRecipe"];
export type IntakeRecipeEntry = components["schemas"]["IntakeRecipeEntry"];

// The macros of servings of a recipe, or undefined when its macros are
// unknown, which adds nothing.
export function recipeEntryMacros(perServing: Macros | undefined, servings: number): Macros | undefined {
  if (!perServing) return undefined;
  const { calories, protein, carbs, fat } = perServing;
  return { calories: calories * servings, protein: protein * servings, carbs: carbs * servings, fat: fat * servings };
}

// The request the servings typed make, or what they need first.
export function toServingsRequest(text: string): { body: Required<ServingsRequest> } | { problems: Record<string, string> } {
  const servings = parseAmount(text);
  if (servings === undefined || servings <= 0) return { problems: { servings: "Enter servings above 0." } };
  return { body: { servings } };
}

export function servingsLabel(servings: number) {
  return `${formatServings(servings)} ${servings === 1 ? "serving" : "servings"}`;
}
