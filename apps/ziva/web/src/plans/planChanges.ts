import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { isApiError } from "../api/errors";
import { createAddKeys } from "./addKeys";
import { DeletedElsewhereError, type PlanChange } from "./planEdits";
import { createRowIds } from "./rowIds";
import { planKey, plansKey, planViewKey, type Plan } from "./planData";

export const planChangesScope = (id: number) => ({ id: `plan-${id}` });

const staleMessage = "This plan changed somewhere else, so your change wasn't saved. Here's the latest version.";
const deletedMessage = (what: string) => `This plan changed somewhere else: a ${what} was deleted, so your change wasn't saved. Here's the latest version.`;
const planDeletedMessage = "This plan was deleted somewhere else, so your change wasn't saved.";

// Whether a change wasn't saved because the stored plan is no longer the one shown
// here. 410 is for an add tried again, when what it made was deleted since.
const isOutdated = (error: Error) => error instanceof DeletedElsewhereError || [404, 409, 410].some((status) => isApiError(error, status));

// Says why a change wasn't saved. `planDeleted` says whether the plan is gone.
function refusal(error: Error, { missingPart }: PlanChange, planDeleted: boolean) {
  if (planDeleted) return planDeletedMessage;
  if (error instanceof DeletedElsewhereError || isApiError(error, 404)) return missingPart ? deletedMessage(missingPart) : planDeletedMessage;
  return isOutdated(error) ? staleMessage : error.message;
}

// usePlanChanges saves changes one at a time, and shows the plan each save answers
// with, changes made elsewhere included. A failed save drops the changes queued
// behind it, because they were made on top of it.
//
// `withUnsaved` puts the changes still on their way on top of the stored plan, which
// is what an editor shows. Days and meals added here have the editor's IDs in it, as
// in the changes; saving translates them.
//
// The stored plan isn't read again while changes are on their way: that read could
// show an added row twice, or arrive after a newer answer. `mayRefresh` tells the
// plan's query so, and a read that was held back is made once they are done.
export function usePlanChanges(id: number) {
  const client = useQueryClient();
  const [problem, setProblem] = useState<string | null>(null);
  const [unsaved, setUnsaved] = useState<PlanChange[]>([]);
  const failures = useRef(0);
  const [rowIds] = useState(createRowIds);
  const [addKeys] = useState(createAddKeys);
  const waiting = useRef(0);
  const refreshHeldBack = useRef(false);

  function mayRefresh() {
    if (waiting.current) refreshHeldBack.current = true;
    return !waiting.current;
  }

  async function holdBackRefresh() {
    const read = { queryKey: planKey(id), exact: true };
    if (!client.isFetching(read)) return;
    refreshHeldBack.current = true;
    await client.cancelQueries(read);
  }

  const save = useMutation({
    networkMode: "always",
    scope: planChangesScope(id),
    mutationFn: async ({ change, madeIn }: { change: PlanChange; madeIn: number }) => {
      await holdBackRefresh();
      const plan = client.getQueryData<Plan>(planKey(id));
      if (!plan || madeIn !== failures.current) return null;
      let key: string | undefined;
      const forgetKey = () => { if (key) addKeys.forget(key); };
      try {
        const saved = await change.save({
          plan: { ...plan, days: rowIds.forEditor(plan.days) },
          rowIds,
          keyFor: (rowId, content) => (key = addKeys.keyFor(rowId, plan.revision, content)),
        });
        forgetKey();
        return saved;
      } catch (error) {
        if (isApiError(error, 410)) forgetKey();
        throw error;
      }
    },
    onSuccess: (saved, { change }) => {
      if (saved) {
        setProblem(null);
        client.setQueryData(planKey(id), saved);
      }
      setUnsaved((current) => current.filter((waiting) => waiting !== change));
    },
    onError: async (error, { change }) => {
      if (isOutdated(error)) await client.invalidateQueries({ queryKey: planKey(id) });
      setProblem(refusal(error, change, isApiError(client.getQueryState(planKey(id))?.error, 404)));
      failures.current += 1;
      setUnsaved([]);
    },
    onSettled: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: plansKey }),
        client.invalidateQueries({ queryKey: planViewKey(id) }),
      ]),
  });

  async function change(change: PlanChange) {
    setUnsaved((current) => [...current, change]);
    waiting.current += 1;
    try {
      return await save.mutateAsync({ change, madeIn: failures.current });
    } catch {
      return null;
    } finally {
      waiting.current -= 1;
      if (!waiting.current && refreshHeldBack.current) {
        refreshHeldBack.current = false;
        void client.invalidateQueries({ queryKey: planKey(id) });
      }
    }
  }

  function withUnsaved(plan: Plan) {
    return unsaved.reduce((latest, change) => change.apply(latest), { ...plan, days: rowIds.forEditor(plan.days) });
  }

  return { change, withUnsaved, problem, mayRefresh };
}
