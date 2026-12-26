import { Button, List, Message, Row } from "@marekbleschke/ui";
import { useQueries, useQuery } from "@tanstack/react-query";
import { serviceWorkerReady } from "../pwa";
import { comparePlans, fetchPlans, fetchPlanView, planCounts, plansKey, planViewKey } from "./planData";

// Why a plan can't be picked offline: the device has no saved copy of its view.
export const planNotSavedReason = "Not saved on this device. Adding it needs the server.";

// Sheet content shared by flows that select a plan. The caller owns the
// operation, its pending/error state, and the surrounding sheet's navigation.
// With savedOnly, as offline, only plans whose view the device has saved can be
// picked; the others show why not.
export function PlanPicker({ onPick, disabled = false, savedOnly = false, emptyText = "No plans yet. You can create an empty list instead." }: { onPick: (planId: number) => void; disabled?: boolean; savedOnly?: boolean; emptyText?: string }) {
  const plans = useQuery({ queryKey: plansKey, queryFn: fetchPlans });
  const ordered = [...(plans.data ?? [])].sort(comparePlans);
  // Read through the worker, which answers from its copy while offline.
  const views = useQueries({ queries: savedOnly ? ordered.map((plan) => ({ queryKey: planViewKey(plan.id), queryFn: async () => { await serviceWorkerReady; return fetchPlanView(plan.id); }, retry: false, staleTime: Infinity, networkMode: "always" as const })) : [] });
  return <div className="shared-ui text-ui-body text-ui-content">
    {plans.isPending && <Message kind="status">Loading plans…</Message>}
    {plans.isError && <Message kind="error" actions={<Button kind="text" onClick={() => void plans.refetch()}>Try again</Button>}>Couldn't load plans.</Message>}
    {plans.isSuccess && ordered.length === 0 && <Message kind="empty">{emptyText}</Message>}
    <List label="Plans">{ordered.map((plan, index) => {
      const view = views[index];
      const unavailable = savedOnly && !view?.data && !view?.isPending;
      const detail = plan.current ? `Current plan · ${planCounts(plan)}` : planCounts(plan);
      return <Row key={plan.id} name={plan.name} detail={detail} notes={unavailable ? planNotSavedReason : undefined}
        openDisabled={disabled || (savedOnly && !view?.data)} onOpen={() => onPick(plan.id)} />;
    })}</List>
  </div>;
}
