import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { Button, IconButton, List, Message, PlusIcon, Row, StatusPill, TextLink } from "@marekbleschke/ui";
import { PlanNameSheet } from "./PlanNameSheet";
import { useNavigate } from "react-router";
import { useState } from "react";
import { GenerateGroceryListSheet } from "../groceries/GenerateGroceryListSheet";
import { useOfflineStatus } from "../offline/offline";
import { useRequestKey } from "../useRequestKey";
import { comparePlans, createPlan, planKey, fetchPlans, fetchPlanView, plansKey, planViewKey, type PlanView } from "./planData";
import { formatSummaryNumber } from "../numbers";
import { ZivaPage } from "../ZivaPage";

type Macros = PlanView["summary"]["averagePerDay"];

function DailyAverage({ macros }: { macros: Macros }) {
  const whole = (value: number) => formatSummaryNumber(Math.round(value));
  return <span className="tabular-nums">
    Daily average · {whole(macros.calories)} kcal · {whole(macros.protein)} g protein · {whole(macros.fat)} g fat · {whole(macros.carbs)} g carbs
  </span>;
}

export function Plans() {
  const client = useQueryClient();
  const navigate = useNavigate();
  const { offline } = useOfflineStatus();
  const [creating, setCreating] = useState(false);
  const sendOnce = useRequestKey();
  const create = useMutation({ networkMode: "always", mutationFn: (name: string) => createPlan(name, sendOnce), onSuccess: async plan => {
    client.setQueryData(planKey(plan.id), plan);
    await client.invalidateQueries({ queryKey: plansKey });
    navigate(`/plans/${plan.id}`);
  } });
  const [generatingPlanId, setGeneratingPlanId] = useState<number | null>(null);
  const plans = useQuery({ queryKey: plansKey, queryFn: fetchPlans });
  const views = useQueries({ queries: (plans.data ?? []).map((plan) => ({ queryKey: planViewKey(plan.id), queryFn: () => fetchPlanView(plan.id) })) });
  const planViews = new Map((plans.data ?? []).map((plan, index) => [plan.id, views[index]]));
  const ordered = [...(plans.data ?? [])].sort(comparePlans);
  return <ZivaPage title="Plans" actions={<>
    <TextLink href="/meal-types" onNavigate={navigate}>Meal types</TextLink>
    <IconButton kind="main" label="New plan" icon={<PlusIcon />} disabled={offline} onClick={() => setCreating(true)} />
  </>}>
    {offline && <p className="text-ui-small text-ui-muted">Editing needs the server.</p>}
    {creating && <PlanNameSheet title="New plan" action="Create plan" onSave={name => create.mutateAsync(name)} onClose={() => setCreating(false)} />}
    {plans.isPending && <Message kind="status">Loading plans…</Message>}
    {plans.isError && <Message kind="error">Couldn't load plans.</Message>}
    {plans.isSuccess && !ordered.length && <Message kind="empty">No plans yet. Create one to start cooking.</Message>}
    {plans.isSuccess && ordered.length > 0 && <>
      {!ordered.some((plan) => plan.current) && <p className="text-ui-small text-ui-muted">No current plan. Open any plan to cook from it.</p>}
      <List label="Plans">
        {ordered.map((plan) => {
          const view = planViews.get(plan.id);
          const average = view?.data?.summary.averagePerDay;
          return <Row key={plan.id} name={plan.name} link={{ href: `/plans/${plan.id}`, onNavigate: navigate }}
            detail={<div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              {plan.current && <StatusPill kind="ok">Current plan</StatusPill>}
              <span>{plan.dayCount} {plan.dayCount === 1 ? "day" : "days"}</span>
            </div>}
            notes={plan.dayCount > 0 && (average ? <DailyAverage macros={average} /> : view?.isError ? "Couldn't load nutrition." : "Loading nutrition…")}
            actions={<Button kind="text" onClick={() => setGeneratingPlanId(plan.id)}>Generate grocery list</Button>} />;
        })}
      </List>
    </>}
    {generatingPlanId !== null && <GenerateGroceryListSheet planId={generatingPlanId} onClose={() => setGeneratingPlanId(null)} />}
  </ZivaPage>;
}
