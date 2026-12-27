import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Button, CloseIcon, DeletePopup, Dropdown, IconButton, ListSection, Message, NumberField, PlusIcon, TextField, Popup, type NumberFormat } from "@marekbleschke/ui";
import { useState } from "react";
import { problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { emptyFoodForm, foodMacroFields, foodProblems, newPortionRow, portionField, toFoodForm, toFoodRequest, type Basis, type Food, type FoodForm } from "./foodForm";
import { currentPlanViewKey } from "../plans/currentPlan";
import { deleteFood, deletionImpact, fetchFood, foodsKey, saveFood } from "./foods";
import { plansKey, planViewsKey } from "../plans/planData";
import { recipesKey } from "../recipes/recipeList";
import { useReloadHold } from "../useReloadHold";
import { useRequestKey } from "../useRequestKey";
import { useOfflineStatus } from "../offline/offline";

type ApiProblem = components["schemas"]["ErrorModel"];

const macroLabels = { calories: "Calories", protein: "Protein", carbs: "Carbs", fat: "Fat" } as const;
const basisOptions = [{ value: "g", label: "per 100 g" }, { value: "ml", label: "per 100 ml" }] satisfies { value: Basis; label: string }[];

const editorNumbers = new Intl.NumberFormat("en", { maximumSignificantDigits: 21, useGrouping: "always" });
const foodNumberFormat: NumberFormat = {
  read: (text) => {
    const trimmed = text.trim();
    if (!trimmed) return null;
    // The comma groups thousands. A period is the decimal separator.
    if (!/^[+-]?(?:(?:\d+|\d{1,3}(?:,\d{3})+)(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i.test(trimmed)) return undefined;
    const value = Number(trimmed.replaceAll(",", ""));
    return Number.isFinite(value) ? value : undefined;
  },
  show: (value) => editorNumbers.format(value),
};

// A new food starts from seed (a scanned barcode, say), and note says why.
// onSaved gets the food as saved, before the sheet closes.
export function FoodSheet({ food: opened, seed, note, onSaved, onClose }: { food?: Food; seed?: Partial<FoodForm>; note?: string; onSaved?: (food: Food) => void; onClose: () => void }) {
  const client = useQueryClient();
  const { offline } = useOfflineStatus();
  // The version the form was filled from, whose revision a save must send.
  const [food, setFood] = useState(opened);
  const [form, setForm] = useState<FoodForm>(() => (food ? toFoodForm(food) : emptyFoodForm(seed)));
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [dirty, setDirty] = useState(seed !== undefined);
  const [deleting, setDeleting] = useState(false);
  const sendOnce = useRequestKey();
  const save = useMutation<Food, ApiProblem, FoodForm>({
    networkMode: "always",
    mutationFn: async (submitted) => {
      const request = toFoodRequest(submitted);
      if ("problems" in request) throw { type: "about:blank", status: 422, detail: "Check the highlighted values.", errors: Object.entries(request.problems).map(([location, message]) => ({ location, message })) } satisfies ApiProblem;
      return saveFood(food, request.body, sendOnce);
    },
    onMutate: () => setProblems({}),
    onSuccess: async (saved) => {
      await client.invalidateQueries({ queryKey: foodsKey });
      onSaved?.(saved);
      onClose();
    },
    onError: (error, submitted) => {
      setProblems(foodProblems(error.errors ?? [], submitted.portions));
      // The list behind the sheet is as old as the form.
      if (error.status === 409) void client.invalidateQueries({ queryKey: foodsKey });
    },
  });
  const changedElsewhere = food !== undefined && save.error?.status === 409;
  // Replaces what was typed, so only when asked.
  const latest = useMutation<Food, ApiProblem>({
    networkMode: "always",
    mutationFn: () => fetchFood(food?.id ?? 0),
    onSuccess: (newer) => {
      setFood(newer);
      setForm(toFoodForm(newer));
      setProblems({});
      setDirty(false);
      save.reset();
    },
  });
  // Asked afresh each time Delete food is pressed, so the count is current.
  const impact = useQuery({
    queryKey: [...foodsKey, food?.id, "deletion"],
    queryFn: () => deleteFood(food?.id ?? 0, true),
    enabled: deleting && food !== undefined,
    gcTime: 0,
    retry: false,
  });
  const remove = useMutation<null, ApiProblem>({
    networkMode: "always",
    mutationFn: async () => { await deleteFood(food?.id ?? 0); return null; },
    onSuccess: async () => {
      // Recipes that used the food compute different macros now.
      for (const queryKey of [["recipe"], recipesKey, plansKey, planViewsKey, currentPlanViewKey]) void client.invalidateQueries({ queryKey });
      await client.invalidateQueries({ queryKey: foodsKey });
      onClose();
    },
  });
  useReloadHold(dirty || save.isPending || remove.isPending);

  function change(part: Partial<FoodForm>) {
    setForm((current) => ({ ...current, ...part }));
    setDirty(true);
  }
  const unit = form.basis;
  const disabled = offline || save.isPending || latest.isPending || remove.isPending;

  return <Popup title={food ? "Edit food" : "New food"} closeLabel={food ? "Close food editor" : "Close new food"}
    onClose={onClose} onSubmit={() => { if (!disabled && !deleting) save.mutate(form); }}
    actions={<>
      <Button kind="main" type="submit" disabled={disabled}>{food ? "Save food" : "Create food"}</Button>
      <Button onClick={onClose}>Cancel</Button>
      {food && <div className="ml-auto"><Button kind="danger" disabled={disabled} onClick={() => { remove.reset(); setDeleting(true); }}>Delete food</Button></div>}
    </>}>
    {note && <Message kind="status">{note}</Message>}
    {offline && <Message kind="status">Editing needs the server.</Message>}
    <TextField label="Food name" value={form.name} error={problems.name} disabled={disabled} onChange={(name) => change({ name })} />
    <Dropdown label="Macros are given" options={basisOptions} value={unit} error={problems.basis} disabled={disabled} onChange={(basis) => change({ basis })} />
    <div className="grid grid-cols-2 gap-3">
      {foodMacroFields.map((field) => <NumberField key={field} label={macroLabels[field]} unit={field === "calories" ? "kcal" : "g"}
        value={form[field]} format={foodNumberFormat} disabled={disabled} error={problems[`macros.${field}`]}
        onChange={(value) => change({ [field]: value })} />)}
    </div>
    <TextField label="Barcode (optional)" inputMode="numeric" value={form.barcode} error={problems.barcode} disabled={disabled} onChange={(barcode) => change({ barcode })} />
    <ListSection title="Portions"
      actions={<IconButton label="Add portion" icon={<PlusIcon />} disabled={disabled} onClick={() => change({ portions: [...form.portions, newPortionRow()] })} />}>
      {form.portions.length === 0 && <Message kind="empty">No portions. Add one for a measure such as łyżka = 10 {unit}.</Message>}
      <div className="grid gap-3 pt-2">
        {form.portions.map((row, index) => <div key={row.key} className="grid grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)] items-start gap-2">
          <TextField label={`Portion ${index + 1} name`} value={row.name} error={problems[portionField(row, "name")]} disabled={disabled}
            onChange={(name) => change({ portions: form.portions.map((other) => other.key === row.key ? { ...other, name } : other) })} />
          <NumberField label={`Portion ${index + 1} amount (${unit})`} unit={unit} value={row.amount} format={foodNumberFormat}
            error={problems[portionField(row, "amount")]} disabled={disabled}
            onChange={(amount) => change({ portions: form.portions.map((other) => other.key === row.key ? { ...other, amount } : other) })}
            actions={<IconButton label={`Remove portion ${index + 1}`} icon={<CloseIcon />} disabled={disabled}
              onClick={() => change({ portions: form.portions.filter((other) => other.key !== row.key) })} />} />
        </div>)}
      </div>
    </ListSection>
    {changedElsewhere && <Message kind="error" actions={<Button disabled={disabled} onClick={() => latest.mutate()}>Show the latest version</Button>}>
      This food changed elsewhere, so your changes weren't saved. The latest version replaces what you typed.
    </Message>}
    {changedElsewhere && latest.isError && <Message kind="error">{problemMessage(latest.error, "Couldn't load the latest version.")}</Message>}
    {save.isError && !changedElsewhere && Object.keys(problems).length === 0 && <Message kind="error">{problemMessage(save.error, "Couldn't save the food.")}</Message>}
    {food && deleting && <DeletePopup title="Delete food" deleteLabel="Delete food" cancelLabel="Cancel" closeLabel="Close confirmation"
      disabled={disabled || !impact.isSuccess} onDelete={() => remove.mutate()} onClose={() => setDeleting(false)}>
      <p>Delete {food.name}? This can't be undone.</p>
      {impact.isPending && <Message kind="status">Checking which recipes use it…</Message>}
      {impact.isSuccess && <Message kind="status">{deletionImpact(impact.data.recipes)}</Message>}
      {impact.isError && <Message kind="error">{problemMessage(impact.error, "Couldn't check which recipes use the food.")}</Message>}
      {remove.isError && <Message kind="error">{problemMessage(remove.error, "Couldn't delete the food.")}</Message>}
      {offline && <Message kind="status">Deleting needs the server.</Message>}
    </DeletePopup>}
  </Popup>;
}
