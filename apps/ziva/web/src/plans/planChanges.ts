import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { isApiError } from "../api/errors";
import { savePlan, planKey, plansKey, planViewKey, type Plan } from "./planData";

export type PlanChange = (plan: Plan) => Plan;
export const planChangesScope = (id: number) => ({ id: `plan-${id}` });
const staleMessage = "This plan changed somewhere else, so your change wasn't saved. Here's the latest version.";

// usePlanChanges saves changes one at a time, each on top of the document the one
// before it left, so that changes made in quick succession don't refuse each other
// as stale. A failed save drops the changes queued behind it, because they were
// made on top of it. `attempt` counts those failures: the editor starts again from
// the stored plan when it moves on.
export function usePlanChanges(id: number) {
  const client = useQueryClient();
  const [problem, setProblem] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  const failures = useRef(0);
  const save = useMutation({
    networkMode: "always",
    scope: planChangesScope(id),
    mutationFn: async ({ change, madeIn }: { change: PlanChange; madeIn: number }) => {
      const plan = client.getQueryData<Plan>(planKey(id));
      if (!plan || madeIn !== failures.current) return null;
      return savePlan(change(plan));
    },
    onSuccess: (saved) => {
      if (!saved) return;
      setProblem(null);
      client.setQueryData(planKey(id), saved);
    },
    onError: async (error) => {
      setProblem(isApiError(error, 409) ? staleMessage : error.message);
      if (isApiError(error, 409) || isApiError(error, 404)) {
        await client.invalidateQueries({ queryKey: planKey(id) });
      }
      failures.current += 1;
      setAttempt(failures.current);
    },
    onSettled: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: plansKey }),
        client.invalidateQueries({ queryKey: planViewKey(id) }),
      ]),
  });

  function change(change: PlanChange) {
    return save.mutateAsync({ change, madeIn: failures.current }).catch(() => null);
  }

  return { change, problem, attempt };
}
