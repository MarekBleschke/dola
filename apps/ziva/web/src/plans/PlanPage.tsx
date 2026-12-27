import { Button, Message, StatusPill, Tabs } from "@marekbleschke/ui";
import { useQuery } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { useParams } from "react-router";
import { isApiError } from "../api/errors";
import { PrepGuideContent } from "./PrepGuideContent";
import { usePlanChanges } from "./planChanges";
import { currentPlanKey, fetchCurrentPlan, fetchPlan, fetchPlanView, planKey, planViewKey } from "./planData";
import { useOfflineStatus } from "../offline/offline";
import { PlanDays } from "./PlanDays";
import { PlanActions } from "./PlanActions";
import { CookOrder } from "./CookOrder";
import { PlanMacros } from "./PlanMacros";
import { GenerateGroceryListSheet } from "../groceries/GenerateGroceryListSheet";
import { ZivaPage } from "../ZivaPage";

function OpenPlan({ id }: { id: number }) {
  const { change, withUnsaved, problem, mayRefresh } = usePlanChanges(id);
  const { offline } = useOfflineStatus();
  const plan = useQuery({ queryKey: planKey(id), queryFn: () => fetchPlan(id), refetchOnWindowFocus: mayRefresh, refetchOnReconnect: mayRefresh, retry: (failures, error) => !isApiError(error, 404) && failures < 3 });
  const current = useQuery({ queryKey: currentPlanKey, queryFn: fetchCurrentPlan });
  const view = useQuery({ queryKey: planViewKey(id), queryFn: () => fetchPlanView(id) });
  const viewStatus = (name: string) => <Message kind={view.isError ? "error" : "status"}>{view.isError ? `Couldn't load the ${name}.` : `Loading the ${name}…`}</Message>;
  const notFound = isApiError(plan.error, 404);
  const title = notFound ? "Plan not found" : plan.data?.name ?? view.data?.plan.name ?? "Plan";
  return <ZivaPage title={title} actions={plan.data && !notFound ? <PlanActions key={id} plan={plan.data} onChange={change} problem={problem} /> : undefined}>
    {notFound ? problem && <Message kind="error">{problem}</Message> : plan.data ? <>
      {current.data?.planId === id && <div><StatusPill kind="ok">Current plan</StatusPill></div>}
      {problem && <div className="sticky top-0 z-20 bg-ui-surface"><Message kind="error">{problem}</Message></div>}
      {offline && <p className="text-ui-small text-ui-muted">Editing needs the server.</p>}
      <Tabs label="Plan views" tabs={[
        { id: "guide", label: "Guide", content: view.data ? <PrepGuideContent view={view.data} /> : viewStatus("prep guide") },
        { id: "days", label: "Days", content: <PlanDays plan={withUnsaved(plan.data)} onChange={change} disabled={offline} problem={problem} /> },
        { id: "cook-order", label: "Cook order", content: view.data ? <CookOrder plan={withUnsaved(plan.data)} view={view.data} onChange={change} disabled={offline} /> : viewStatus("prep guide") },
        { id: "macros", label: "Macros", content: view.data ? <PlanMacros summary={view.data.summary} /> : viewStatus("macros") },
      ]} />
    </> : view.data && (offline || plan.isError) ? <SavedPlanCopy planId={id}><PrepGuideContent view={view.data} /></SavedPlanCopy>
      : <Message kind={plan.isError ? "error" : "status"}>{plan.isError ? "Couldn't load this plan." : "Loading plan…"}</Message>}
  </ZivaPage>;
}

// A plan the device never opened while the server answered still has its saved
// view, which every load of the grocery lists keeps (ADR 0006). Offline the
// page shows that copy: its prep guide, and generating a grocery list from it,
// which works from the same copy.
function SavedPlanCopy({ planId, children }: { planId: number; children: ReactNode }) {
  const [generating, setGenerating] = useState(false);
  return <>
    <p className="text-ui-small text-ui-muted">The device's saved copy of this plan. Editing needs the server.</p>
    <div><Button onClick={() => setGenerating(true)}>Generate grocery list</Button></div>
    {generating && <GenerateGroceryListSheet planId={planId} onClose={() => setGenerating(false)} />}
    <section aria-label="Prep guide">{children}</section>
  </>;
}

export function PlanPage() {
  const { id } = useParams();
  return <OpenPlan key={id} id={Number(id)} />;
}
