import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { isApiError } from "../api/errors";
import { createRowIds } from "./rowIds";
import { savePlan, planKey, plansKey, planViewKey, type Plan } from "./planData";

export type PlanChange = (plan: Plan) => Plan;
export const planChangesScope = (id: number) => ({ id: `plan-${id}` });
const staleMessage = "This plan changed somewhere else, so your change wasn't saved. Here's the latest version.";

// usePlanChanges saves changes one at a time, each on top of the document the one
// before it left, so that changes made in quick succession don't refuse each other
// as stale. A failed save drops the changes queued behind it, because they were
// made on top of it. `attempt` counts those failures: the editor starts again from
// the stored plan when it moves on.
//
// `withUnsaved` puts the changes still on their way on top of the stored plan. An
// editor that can open during a save has to start from that, or its next change
// would write the days or the order from before them. Days and meals added here have
// the editor's IDs in it, as in the changes; saving translates them.
export function usePlanChanges(id: number) {
  const client = useQueryClient();
  const [problem, setProblem] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [unsaved, setUnsaved] = useState<PlanChange[]>([]);
  const failures = useRef(0);
  const [rowIds] = useState(createRowIds);
  const save = useMutation({
    networkMode: "always",
    scope: planChangesScope(id),
    mutationFn: async ({ change, madeIn }: { change: PlanChange; madeIn: number }) => {
      const plan = client.getQueryData<Plan>(planKey(id));
      if (!plan || madeIn !== failures.current) return null;
      const edited = change(plan);
      const saved = await savePlan({ ...edited, days: rowIds.forServer(edited.days) });
      rowIds.learn(edited.days, saved.days);
      return saved;
    },
    onSuccess: (saved, { change }) => {
      if (saved) {
        setProblem(null);
        client.setQueryData(planKey(id), saved);
      }
      setUnsaved((current) => current.filter((waiting) => waiting !== change));
    },
    onError: async (error) => {
      setProblem(isApiError(error, 409) ? staleMessage : error.message);
      if (isApiError(error, 409) || isApiError(error, 404)) {
        await client.invalidateQueries({ queryKey: planKey(id) });
      }
      failures.current += 1;
      setUnsaved([]);
      setAttempt(failures.current);
    },
    onSettled: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: plansKey }),
        client.invalidateQueries({ queryKey: planViewKey(id) }),
      ]),
  });

  function change(change: PlanChange) {
    setUnsaved((current) => [...current, change]);
    return save.mutateAsync({ change, madeIn: failures.current }).catch(() => null);
  }

  function withUnsaved(plan: Plan) {
    const latest = unsaved.reduce((before, change) => change(before), plan);
    return { ...latest, days: rowIds.forEditor(latest.days) };
  }

  return { change, withUnsaved, problem, attempt };
}
