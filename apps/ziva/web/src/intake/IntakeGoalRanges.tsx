import { Button, EditableValue, List, Message, Row, type NumberFormat, type TypedNumber } from "@marekbleschke/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { useOfflineStatus } from "../offline/offline";
import { useReloadHold } from "../useReloadHold";
import { fetchGoalTolerances, goalTolerancesKey, setGoalTolerances, type Tolerances } from "./dailyGoal";
import { intakeDaysKey } from "./intakeData";

type ApiProblem = components["schemas"]["ErrorModel"];

const rows = [
  { key: "caloriesPercent", name: "Calories ±", label: "Calories tolerance", unit: "%" },
  { key: "proteinGrams", name: "Protein, below goal", label: "Protein tolerance", unit: "g" },
  { key: "fatGrams", name: "Fat ±", label: "Fat tolerance", unit: "g" },
] as const;

const format: NumberFormat = {
  read: (text) => {
    if (text.trim() === "") return null;
    const value = Number(text.replace(",", "."));
    return Number.isFinite(value) ? value : undefined;
  },
  show: String,
};

const check = (value: TypedNumber) => typeof value === "number" && value >= 0 ? undefined : "Enter 0 or more.";

function RangeRows({ saved, offlineReason }: { saved: Tolerances; offlineReason: string }) {
  const client = useQueryClient();
  const { offline } = useOfflineStatus();
  const save = useMutation<Tolerances, ApiProblem, Tolerances>({
    networkMode: "always",
    // One at a time, so that the last change is the one that stays.
    scope: { id: "goal-tolerances" },
    mutationFn: setGoalTolerances,
    onSuccess: (stored) => {
      client.setQueryData(goalTolerancesKey, stored);
      // Every day's goal range status follows the tolerances.
      void client.invalidateQueries({ queryKey: intakeDaysKey });
    },
  });
  useReloadHold(save.isPending || save.isError);
  // A change shows at once, and stays while it couldn't be saved.
  const shown = save.isPending || save.isError ? save.variables : saved;

  return <>
    <List label="Goal ranges">{rows.map(({ key, name, label, unit }) => <Row key={key} name={name}
      value={<EditableValue label={label} value={shown[key]} unit={unit} format={format} check={check} disabled={offline}
        onSave={(value) => { if (value !== null) save.mutate({ ...shown, [key]: value }); }} />} />)}</List>
    {offline && <Message kind="status">{offlineReason}</Message>}
    {save.isError && <Message kind="error" actions={<><Button disabled={offline} onClick={() => save.mutate(save.variables)}>Try again</Button><Button onClick={() => save.reset()}>Give up</Button></>}>
      {problemMessage(save.error, "Couldn't save the ranges.")}
    </Message>}
  </>;
}

// How close to the Daily goal counts as hitting it: one set for every day.
export function GoalRanges({ offlineReason }: { offlineReason: string }) {
  const tolerances = useQuery({ queryKey: goalTolerancesKey, queryFn: fetchGoalTolerances, networkMode: "always", refetchOnMount: "always" });
  return <section className="mt-6 space-y-2 border-t border-ui-line pt-4">
    <h3 className="font-semibold">Goal ranges</h3>
    <p className="text-sm text-ui-muted">Applies to every day, past ones included.</p>
    {tolerances.data ? <RangeRows saved={tolerances.data} offlineReason={offlineReason} />
      : tolerances.isError ? <Message kind="error">Couldn't load the ranges.</Message>
      : <Message kind="status">Loading the ranges…</Message>}
  </section>;
}
