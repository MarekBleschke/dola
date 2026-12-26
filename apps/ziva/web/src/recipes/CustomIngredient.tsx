import { Button, TextField } from "@marekbleschke/ui";
import { useState, type ReactNode } from "react";
import { DraftNumberField } from "./DraftNumberField";
import { IngredientFields } from "./IngredientFields";
import { asksPerUnit, customBasis, macroFields, newRow, type IngredientRow } from "./recipeDraft";

const macroLabels = { calories: "Calories", protein: "Protein", carbs: "Carbs", fat: "Fat" } as const;

type Values = Record<"name" | "amount" | "unit" | "perUnit" | (typeof macroFields)[number], string>;
// The form's fields, by which its problems are located.
export type CustomField = keyof Values;
type Problems = Partial<Record<CustomField, string>>;

// What the form says, where it adds something other than a recipe ingredient.
export type CustomWording = { name: string; note: string; add: string };

const ingredientWording: CustomWording = {
  name: "Ingredient name",
  note: "Optional. With them, saving the recipe adds this ingredient to your foods.",
  add: "Add",
};

const blank: Values = { name: "", amount: "", unit: "", perUnit: "", calories: "", protein: "", carbs: "", fat: "" };

// The row the form describes, or the problems that stop it being added. The
// macros are all four or none; without them the row is a plain ingredient.
function customRow(values: Values): { row: IngredientRow } | { problems: Problems } {
  const problems: Problems = {};
  if (values.name.trim() === "") problems.name = "Enter an ingredient name.";
  if (values.amount === "NaN") problems.amount = "Enter a number.";
  const missing = macroFields.filter((field) => values[field].trim() === "");
  const withMacros = missing.length < macroFields.length;
  if (withMacros) {
    for (const field of missing) problems[field] = "Enter all four, or none.";
    for (const field of macroFields) {
      if (values[field].trim() !== "" && !(Number(values[field]) >= 0)) problems[field] = "Enter 0 or more.";
    }
  }
  const perUnit = asksPerUnit(values.unit) && values.perUnit.trim() !== "" ? Number(values.perUnit) : undefined;
  if (perUnit !== undefined && !(perUnit > 0)) problems.perUnit = "Enter an amount above 0, or leave it empty.";
  if (Object.keys(problems).length > 0) return { problems };
  const { name, amount, unit } = values;
  const macros = { calories: Number(values.calories), protein: Number(values.protein), carbs: Number(values.carbs), fat: Number(values.fat) };
  return { row: newRow({ name: name.trim(), amount, unit: unit.trim(), custom: withMacros ? { macros, perUnit } : undefined }) };
}

// A custom ingredient: name, amount and unit, and optional macros per 100 g or
// ml that saving the recipe turns into a new food. It sits inside the recipe
// form, so it is no form of its own, and Enter adds the ingredient. Intake
// reuses it for a custom food, with its own wording and the problems the
// server found, shown where the form itself found none.
export function CustomIngredient({ onAdd, wording = ingredientWording, problems: found = {}, disabled = false, secondaryAction }: {
  onAdd: (row: IngredientRow) => void;
  wording?: CustomWording;
  problems?: Problems;
  disabled?: boolean;
  secondaryAction?: ReactNode;
}) {
  const [values, setValues] = useState(blank);
  const [problems, setProblems] = useState<Problems>({});
  const basis = customBasis(values.unit);
  const unit = values.unit.trim();

  function add() {
    const result = customRow(values);
    if ("problems" in result) {
      setProblems(result.problems);
      return;
    }
    setProblems({});
    onAdd(result.row);
  }

  function field(name: keyof Values) {
    return {
      value: values[name],
      error: problems[name] ?? found[name],
      disabled,
      onChange: (value: string) => setValues((current) => ({ ...current, [name]: value })),
      onEnter: add,
    };
  }

  return (
    <div className="shared-ui grid gap-3 text-ui-body text-ui-content">
      <IngredientFields>
        <DraftNumberField label="Amount" {...field("amount")} />
        <TextField label="Unit" {...field("unit")} />
        <TextField label={wording.name} {...field("name")} />
      </IngredientFields>
      <fieldset>
        <legend className="text-ui-label font-semibold">Macros per 100 {basis}</legend>
        <p className="text-ui-small text-ui-muted">{wording.note}</p>
        <div className="mt-1 grid grid-cols-2 gap-3 sm:grid-cols-4">
          {macroFields.map((name) => (
            <DraftNumberField key={name} label={macroLabels[name]} {...field(name)} />
          ))}
        </div>
      </fieldset>
      {asksPerUnit(values.unit) && (
        <DraftNumberField label={`Grams in one ${unit}`} {...field("perUnit")} />
      )}
      <div className="flex items-start gap-2">
        <Button kind="main" disabled={disabled} onClick={add}>{wording.add}</Button>
        {secondaryAction}
      </div>
    </div>
  );
}
