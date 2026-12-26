import { Button, Message, TextField } from "@marekbleschke/ui";
import { useMutation } from "@tanstack/react-query";
import { useState, type ReactNode, type SubmitEvent } from "react";
import { problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { formatMacro } from "../numbers";
import { parseAmount } from "./foodEntryForm";
import { type IntakeDay } from "./intakeData";
import { macroLine } from "./intakeEntryForm";
import { recipeEntryMacros, toServingsRequest } from "./recipeEntryForm";
import { useReloadHold } from "../useReloadHold";
import { useOfflineStatus } from "../offline/offline";

type ApiProblem = components["schemas"]["ErrorModel"];
type Macros = components["schemas"]["IntakeMacros"];

// How many servings of a recipe, fractions allowed with a decimal comma or
// point, and the macros that makes as it's typed. perServing is the entry's
// copy, or the recipe's macros being copied in; undefined when unknown. save
// sends the servings; children go above the save button.
export function RecipeEntryForm({ name, perServing, initial, submitLabel, offlineReason, save: send, onSaved, children, secondaryAction, changed = false }: {
  name: string;
  perServing: Macros | undefined;
  initial: string;
  submitLabel: string;
  offlineReason: string;
  save: (servings: number) => Promise<IntakeDay>;
  onSaved: (day: IntakeDay) => void;
  children?: (disabled: boolean) => ReactNode;
  secondaryAction?: ReactNode;
  changed?: boolean;
}) {
  const { offline } = useOfflineStatus();
  const [servings, setServings] = useState(initial);
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [dirty, setDirty] = useState(false);
  const save = useMutation<IntakeDay, ApiProblem, string>({
    networkMode: "always",
    mutationFn: async (submitted) => {
      const request = toServingsRequest(submitted);
      if ("problems" in request) throw { type: "about:blank", status: 422, detail: "Enter servings.", errors: Object.entries(request.problems).map(([location, message]) => ({ location, message })) } satisfies ApiProblem;
      return send(request.body.servings);
    },
    onMutate: () => setProblems({}),
    onSuccess: onSaved,
    onError: (error) => setProblems(Object.fromEntries((error.errors ?? []).map(({ location, message }) => [location ?? "", message ?? ""]))),
  });
  useReloadHold(dirty || changed || save.isPending);

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!offline && !save.isPending) save.mutate(servings);
  }
  const count = parseAmount(servings);
  const macros = count !== undefined && count > 0 ? recipeEntryMacros(perServing, count) : undefined;
  return <form noValidate className="space-y-4" onSubmit={submit}>
    <div>
      <p className="text-lg font-semibold">{name}</p>
      <p className="text-sm text-ui-muted">{perServing ? `${formatMacro(perServing.calories)} kcal per serving` : "Unknown macros"}</p>
    </div>
    <fieldset disabled={offline || save.isPending} className="min-w-0 space-y-4">
      <TextField label="Servings" type="text" inputMode="decimal" value={servings} error={problems.servings}
        onChange={(value) => { setServings(value); setDirty(true); }} />
      {perServing
        ? <output className="block rounded-lg bg-ui-tint px-3 py-2 text-sm">{macros ? macroLine(macros) : "Enter servings to see their macros."}</output>
        : <p className="rounded-lg bg-ui-tint px-3 py-2 text-sm">Its macros are unknown, so this entry will add nothing until you type its kcal by hand.</p>}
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
