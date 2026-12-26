import type { components } from "../api/schema";
import { formatMacro } from "../numbers";

export type IntakeEntry = components["schemas"]["IntakeEntry"];
type CalorieEntryRequest = components["schemas"]["CalorieEntryDraft"];
type Macros = components["schemas"]["IntakeMacros"];

export function macroLine(macros: Macros) {
  return `${formatMacro(macros.calories)} kcal · P ${formatMacro(macros.protein)} · F ${formatMacro(macros.fat)} · C ${formatMacro(macros.carbs)}`;
}

// A calorie entry as the form holds it. Numbers stay text, as typed, until
// saved; blank protein, carbs or fat mean unknown, which counts as 0.
export type CalorieEntryFields = { name: string; calories: string; protein: string; carbs: string; fat: string };

export const optionalMacroFields = ["protein", "carbs", "fat"] as const;

export function emptyCalorieEntryFields(): CalorieEntryFields {
  return { name: "", calories: "", protein: "", carbs: "", fat: "" };
}

export function toCalorieEntryFields(entry: IntakeEntry): CalorieEntryFields {
  const text = (value: number | undefined) => (value === undefined ? "" : String(value));
  return { name: entry.name, calories: text(entry.calories), protein: text(entry.protein), carbs: text(entry.carbs), fat: text(entry.fat) };
}

// A calorie entry with no kcal yet, such as a placeholder copied from a plan:
// it adds nothing until they are typed.
export function needsKcal(entry: IntakeEntry) {
  return entry.kind === "calorie" && entry.calories === undefined;
}

// The request a form makes, or the calories it needs first.
export function toCalorieEntryRequest(form: CalorieEntryFields): { body: CalorieEntryRequest } | { problems: Record<string, string> } {
  if (form.calories.trim() === "") return { problems: { calories: "Enter calories." } };
  const body: CalorieEntryRequest = { name: form.name, calories: Number(form.calories) };
  for (const field of optionalMacroFields) {
    if (form[field].trim() !== "") body[field] = Number(form[field]);
  }
  return { body };
}
