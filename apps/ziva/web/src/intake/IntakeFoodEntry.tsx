import { Button, Dropdown, Message, TextField } from "@marekbleschke/ui";
import { useMutation } from "@tanstack/react-query";
import { useState, type ReactNode, type SubmitEvent } from "react";
import { problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { formatMacro } from "../numbers";
import { foodEntryMacros, parseAmount, toFoodAmountRequest, unitChoices, type FoodAmountForm, type FoodCopy } from "./foodEntryForm";
import { type IntakeDay } from "./intakeData";
import { macroLine } from "./intakeEntryForm";
import { useReloadHold } from "../useReloadHold";
import { useOfflineStatus } from "../offline/offline";

type ApiProblem = components["schemas"]["ErrorModel"];
type FoodAmount = { amount: number; unit: string };

// How much of a food: an amount, with a decimal comma or point, in the food's
// basis unit or one of its portions, and the macros that makes as it's typed.
// The food is the entry's copy, or the food being copied in. save sends the
// amount; children go above the save button (a meal type choice, say).
export function FoodEntryForm({ name, copy, initial, submitLabel, offlineReason, save: send, onSaved, children, secondaryAction, changed = false }: {
  name: string;
  copy: FoodCopy;
  initial: FoodAmountForm;
  submitLabel: string;
  offlineReason: string;
  save: (amount: FoodAmount) => Promise<IntakeDay>;
  onSaved: (day: IntakeDay) => void;
  children?: (disabled: boolean) => ReactNode;
  secondaryAction?: ReactNode;
  changed?: boolean;
}) {
  const { offline } = useOfflineStatus();
  const [form, setForm] = useState<FoodAmountForm>(initial);
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [dirty, setDirty] = useState(false);
  const save = useMutation<IntakeDay, ApiProblem, FoodAmountForm>({
    networkMode: "always",
    mutationFn: async (submitted) => {
      const request = toFoodAmountRequest(submitted);
      if ("problems" in request) throw { type: "about:blank", status: 422, detail: "Enter an amount.", errors: Object.entries(request.problems).map(([location, message]) => ({ location, message })) } satisfies ApiProblem;
      return send(request.body);
    },
    onMutate: () => setProblems({}),
    onSuccess: onSaved,
    onError: (error) => setProblems(Object.fromEntries((error.errors ?? []).map(({ location, message }) => [location ?? "", message ?? ""]))),
  });
  useReloadHold(dirty || changed || save.isPending);

  function change(part: Partial<FoodAmountForm>) {
    setForm((current) => ({ ...current, ...part }));
    setDirty(true);
  }
  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!offline && !save.isPending) save.mutate(form);
  }
  const amount = parseAmount(form.amount);
  const macros = amount !== undefined && amount > 0 ? foodEntryMacros(copy, amount, form.unit) : undefined;
  return <form noValidate className="space-y-4" onSubmit={submit}>
    <div>
      <p className="text-lg font-semibold">{name}</p>
      <p className="text-sm text-ui-muted">{formatMacro(copy.per100.calories)} kcal per 100 {copy.basis}</p>
    </div>
    <fieldset disabled={offline || save.isPending} className="min-w-0 space-y-4">
      <div className="grid grid-cols-2 items-start gap-3">
        <TextField label="Amount" inputMode="decimal" value={form.amount} error={problems.amount}
          onChange={(amount) => change({ amount })} />
        <Dropdown label="Unit" value={form.unit} error={problems.unit} options={unitChoices(copy)}
          disabled={offline || save.isPending} onChange={(unit) => change({ unit })} />
      </div>
      <output className="block rounded-lg bg-ui-tint px-3 py-2 text-sm">{macros ? macroLine(macros) : "Enter an amount to see its macros."}</output>
      {children?.(offline || save.isPending)}
    </fieldset>
    <div className="flex items-start gap-2">
      <Button type="submit" kind="main" disabled={offline || save.isPending}>{submitLabel}</Button>
      {secondaryAction}
    </div>
    {offline && <Message kind="status">{offlineReason}</Message>}
    {save.isError && Object.keys(problems).length === 0 && <Message kind="error">{problemMessage(save.error, "Couldn't save the entry.")}</Message>}
  </form>;
}
