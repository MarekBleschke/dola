import { Button, DeletePopup, IconButton, Message, MoreIcon, Popup, TextLink } from "@marekbleschke/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router";
import { currentPlanKey, deletePlan, duplicatePlan, fetchCurrentPlan, planKey, plansKey, setCurrentPlan, type Plan } from "./planData";
import { planChangesScope } from "./planChanges";
import { changePlan, type PlanChange } from "./planEdits";
import { useOfflineStatus } from "../offline/offline";
import { useRequestKey } from "../useRequestKey";
import { PlanNameSheet } from "./PlanNameSheet";
import { GenerateGroceryListSheet } from "../groceries/GenerateGroceryListSheet";

type Action = "menu" | "rename" | "delete" | "generate" | null;

export function PlanActions({ plan, onChange, problem }: { plan: Plan; problem: string | null; onChange: (change: PlanChange) => Promise<Plan | null> }) {
  const [action, setAction] = useState<Action>(null);
  const { offline } = useOfflineStatus();
  const client = useQueryClient();
  const navigate = useNavigate();
  const current = useQuery({ queryKey: currentPlanKey, queryFn: fetchCurrentPlan });
  const close = () => setAction(null);
  const mark = useMutation({ networkMode: "always", mutationFn: () => setCurrentPlan(plan.id), onSuccess: async saved => {
    client.setQueryData(currentPlanKey, saved);
    await client.invalidateQueries({ queryKey: plansKey });
    close();
  } });
  const sendOnce = useRequestKey();
  const duplicate = useMutation({ networkMode: "always", scope: planChangesScope(plan.id), mutationFn: () => duplicatePlan(plan.id, sendOnce), onSuccess: async copy => {
    client.setQueryData(planKey(copy.id), copy);
    await client.invalidateQueries({ queryKey: plansKey });
    close(); navigate(`/plans/${copy.id}`);
  } });
  const remove = useMutation({ networkMode: "always", scope: planChangesScope(plan.id), mutationFn: () => deletePlan(plan.id), onSuccess: async () => {
    await Promise.all([client.invalidateQueries({ queryKey: plansKey }), client.invalidateQueries({ queryKey: currentPlanKey })]);
    client.removeQueries({ queryKey: planKey(plan.id) });
    navigate("/plans");
  } });
  const pending = mark.isPending || duplicate.isPending || remove.isPending;
  return <>
    <IconButton label="Plan actions" icon={<MoreIcon />} onClick={() => { mark.reset(); duplicate.reset(); remove.reset(); setAction("menu"); }} />

    {current.isError && <Message kind="error">Couldn't load the current plan.</Message>}
    {action === "menu" && <Popup title="Plan actions" closeLabel="Close" onClose={close} actions={<Button onClick={close}>Cancel</Button>}>
      <div className="grid gap-2">
        <Button disabled={offline || pending || current.data?.planId === plan.id || !current.data} onClick={() => mark.mutate()}>Make current</Button>
        <Button disabled={pending} onClick={() => setAction("generate")}>Generate grocery list</Button>
        <Button disabled={offline || pending} onClick={() => setAction("rename")}>Rename</Button>
        <Button disabled={offline || pending} onClick={event => { if (event.detail <= 1) duplicate.mutate(); }}>Duplicate</Button>
        <div><TextLink href="/meal-types" onNavigate={navigate}>Meal types</TextLink></div>
        <Button kind="danger" disabled={offline || pending} onClick={() => setAction("delete")}>Delete</Button>
        {offline && <p className="text-ui-small text-ui-muted">Editing needs the server.</p>}
        {(mark.error || duplicate.error) && <Message kind="error">{(mark.error || duplicate.error)?.message}</Message>}
      </div>
    </Popup>}
    {action === "generate" && <GenerateGroceryListSheet planId={plan.id} onClose={close} />}
    {action === "rename" && <PlanNameSheet title="Rename plan" saveProblem={problem} name={plan.name} action="Save" onClose={close} onSave={async name => { const saved = await onChange(changePlan(latest => ({ ...latest, name }))); if (saved) close(); }} />}
    {action === "delete" && <DeletePopup title="Delete this plan?" closeLabel="Close" deleteLabel="Delete plan" cancelLabel="Cancel"
      disabled={offline || pending} onDelete={() => remove.mutate()} onClose={close}>
      <p>Delete “{plan.name}”? This cannot be undone.</p>
      {offline && <p className="text-ui-small text-ui-muted">Editing needs the server.</p>}
      {remove.error && <Message kind="error">{remove.error.message}</Message>}
    </DeletePopup>}
  </>;
}
