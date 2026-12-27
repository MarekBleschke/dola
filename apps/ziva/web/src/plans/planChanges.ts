import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { isApiError } from "../api/errors";
import { newKey } from "../useRequestKey";
import { DeletedElsewhereError, type PlanChange } from "./planEdits";
import { createRowIds } from "./rowIds";
import { planKey, plansKey, planViewKey, type Plan } from "./planData";

export const planChangesScope = (id: number) => ({ id: `plan-${id}` });

const staleMessage = "This plan changed somewhere else, so your change wasn't saved. Here's the latest version.";
const deletedMessage = (what: string) => `This plan changed somewhere else: a ${what} was deleted, so your change wasn't saved. Here's the latest version.`;

// Says why a change wasn't saved, and whether it is because the stored plan is no
// longer the one shown here.
function refusal(error: Error, { names }: PlanChange) {
  if (error instanceof DeletedElsewhereError || isApiError(error, 404)) return { message: deletedMessage(names), outdated: true };
  // 410 is for an add tried again, when what it made was deleted since.
  if (isApiError(error, 409) || isApiError(error, 410)) return { message: staleMessage, outdated: true };
  return { message: error.message, outdated: false };
}

// usePlanChanges saves changes one at a time, and shows the plan each save answers
// with, changes made elsewhere included. A failed save drops the changes queued
// behind it, because they were made on top of it.
//
// `withUnsaved` puts the changes still on their way on top of the stored plan, which
// is what an editor shows. Days and meals added here have the editor's IDs in it, as
// in the changes; saving translates them.
export function usePlanChanges(id: number) {
  const client = useQueryClient();
  const [problem, setProblem] = useState<string | null>(null);
  const [unsaved, setUnsaved] = useState<PlanChange[]>([]);
  const failures = useRef(0);
  const [rowIds] = useState(createRowIds);
  // The request keys of adds, by what they add and to which revision of the plan.
  // While the plan here is the same, an identical add is one whose answer was lost,
  // tried again. A newer plan shows whether that one was saved, so from then on it
  // is another add.
  const [addKeys] = useState(() => new Map<string, string>());

  function keyFor(revision: number, content: unknown) {
    const add = JSON.stringify([revision, content]);
    const key = addKeys.get(add) ?? newKey();
    addKeys.set(add, key);
    return key;
  }

  const save = useMutation({
    networkMode: "always",
    scope: planChangesScope(id),
    mutationFn: async ({ change, madeIn }: { change: PlanChange; madeIn: number }) => {
      const plan = client.getQueryData<Plan>(planKey(id));
      if (!plan || madeIn !== failures.current) return null;
      return change.save({
        plan: { ...plan, days: rowIds.forEditor(plan.days) },
        rowIds,
        keyFor: (content) => keyFor(plan.revision, content),
      });
    },
    onSuccess: (saved, { change }) => {
      if (saved) {
        setProblem(null);
        client.setQueryData(planKey(id), saved);
      }
      setUnsaved((current) => current.filter((waiting) => waiting !== change));
    },
    onError: async (error, { change }) => {
      const { message, outdated } = refusal(error, change);
      setProblem(message);
      if (outdated) await client.invalidateQueries({ queryKey: planKey(id) });
      failures.current += 1;
      setUnsaved([]);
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
    return unsaved.reduce((latest, change) => change.apply(latest), { ...plan, days: rowIds.forEditor(plan.days) });
  }

  return { change, withUnsaved, problem };
}
