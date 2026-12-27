import { Message } from "@marekbleschke/ui";
import { useMutation } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { CustomIngredient, type CustomField } from "../recipes/CustomIngredient";
import { parseAmount } from "./foodEntryForm";
import { addFoodEntry, type IntakeDay } from "./intakeData";
import { newFoodOf, type IngredientRow } from "../recipes/recipeDraft";
import { useReloadHold } from "../useReloadHold";
import { useRequestKey } from "../useRequestKey";
import { useOfflineStatus } from "../offline/offline";

type ApiProblem = components["schemas"]["ErrorModel"];

const wording = {
  name: "Name",
  note: "Optional. With them, adding the entry adds this food to your foods. Without them, you type its kcal next.",
  add: "Add entry",
};

// Where the form shows what the server found wrong with the entry or its new
// food.
const fields: Record<string, CustomField> = {
  amount: "amount",
  unit: "unit",
  "newFood.name": "name",
  "newFood.basis": "unit",
  "newFood.macros.calories": "calories",
  "newFood.macros.protein": "protein",
  "newFood.macros.carbs": "carbs",
  "newFood.macros.fat": "fat",
  "newFood.portion.name": "unit",
  "newFood.portion.amount": "perUnit",
};

// A custom food: name, amount and unit, and optional macros per 100 g or ml.
// With macros, adding the entry creates a food from them and an entry copying
// it, both at once. Without them, there is nothing to copy, so it goes on to
// a calorie entry of that name.
export function CustomFoodForm({ date, mealTypeId, offlineReason, secondaryAction, onSaved, onWithoutMacros }: {
  date: string;
  mealTypeId: number;
  offlineReason: string;
  secondaryAction: ReactNode;
  onSaved: (day: IntakeDay) => void;
  onWithoutMacros: (name: string) => void;
}) {
  const { offline } = useOfflineStatus();
  const [problems, setProblems] = useState<Partial<Record<CustomField, string>>>({});
  const sendOnce = useRequestKey();
  const save = useMutation<IntakeDay, ApiProblem, IngredientRow>({
    networkMode: "always",
    mutationFn: async (row) => {
      const described = newFoodOf(row);
      const amount = parseAmount(row.amount);
      if (!described || amount === undefined || amount <= 0) {
        throw { type: "about:blank", status: 422, detail: "Enter an amount.", errors: [{ location: "amount", message: "Enter an amount above 0." }] } satisfies ApiProblem;
      }
      const { portion, ...rest } = described;
      const newFood = { ...rest, portion: portion?.name && portion.amount !== undefined ? { name: portion.name, amount: portion.amount } : undefined };
      return addFoodEntry(date, mealTypeId, { newFood }, { amount, unit: row.unit || newFood.basis }, sendOnce);
    },
    onMutate: () => setProblems({}),
    onSuccess: onSaved,
    onError: (error) => setProblems(Object.fromEntries((error.errors ?? []).flatMap(({ location, message }) => {
      const field = fields[location ?? ""];
      return field ? [[field, message ?? ""]] : [];
    }))),
  });
  useReloadHold(save.isPending);
  return <div className="space-y-4">
    <CustomIngredient wording={wording} problems={problems} secondaryAction={secondaryAction} disabled={offline || save.isPending}
      onAdd={(row) => (row.custom ? save.mutate(row) : onWithoutMacros(row.name))} />
    {offline && <Message kind="status">{offlineReason}</Message>}
    {save.isError && Object.keys(problems).length === 0 && <Message kind="error">{problemMessage(save.error, "Couldn't add the entry.")}</Message>}
  </div>;
}
