import { Button, Dropdown, Message, Popup, TextField } from "@marekbleschke/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type SubmitEvent } from "react";
import { useNavigate } from "react-router";
import { problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { copyPlan, copyPlanDay, intakeDayKey, intakeDaysKey, type IntakeDay } from "./intakeData";
import { dayPath, isCalendarDate, longDateLabel } from "./intakeDates";
import { lastCopiedDate, planDayChoices } from "./planCopy";
import { fetchPlan } from "../plans/planData";
import { useReloadHold } from "../useReloadHold";
import { useRequestKey } from "../useRequestKey";
import { useOfflineStatus } from "../offline/offline";
import { PlanPicker } from "../plans/PlanPicker";

type ApiProblem = components["schemas"]["ErrorModel"];
// No day is chosen until one is picked, and the first is offered until then.
type Copy = { whole: boolean; date: string; dayId?: number };

// The form for one chosen plan: one of its days onto a date, or all of them
// onto consecutive dates from a start date.
function CopyForm({ planId, date, offlineReason, onCopied, onBack }: { planId: number; date: string; offlineReason: string; onCopied: (day: IntakeDay) => void; onBack: () => void }) {
  const { offline } = useOfflineStatus();
  // Read fresh: the server copies the plan as it is now.
  const plan = useQuery({ queryKey: ["intake-plan", planId], queryFn: () => fetchPlan(planId), staleTime: 0, gcTime: 0, networkMode: "always", retry: offline ? false : 1 });
  const [copy, setCopy] = useState<Copy>({ whole: true, date });
  const [problems, setProblems] = useState<Record<string, string>>({});
  const sendOnce = useRequestKey();
  const run = useMutation<IntakeDay, ApiProblem, Copy & { dayId: number }>({
    networkMode: "always",
    mutationFn: (submitted) => {
      if (!isCalendarDate(submitted.date)) throw { type: "about:blank", status: 422, detail: "Choose a date.", errors: [{ location: "date", message: "Choose a date." }] } satisfies ApiProblem;
      return submitted.whole ? copyPlan(submitted.date, planId, sendOnce) : copyPlanDay(submitted.date, planId, submitted.dayId, sendOnce);
    },
    onMutate: () => setProblems({}),
    onSuccess: onCopied,
    onError: (error) => {
      const found = Object.fromEntries((error.errors ?? []).map(({ location, message }) => [location ?? "", message ?? ""]));
      setProblems(found);
      // The plan changed since it was read, so offer the days it has now.
      if (found.dayId) void plan.refetch();
    },
  });
  useReloadHold(run.isPending);

  const days = planDayChoices(plan.data?.days ?? []);
  const dayId = copy.dayId ?? days[0]?.id ?? 0;

  function change(part: Partial<Copy>) {
    setCopy((current) => ({ ...current, ...part }));
  }
  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!offline && !run.isPending) run.mutate({ ...copy, dayId });
  }
  if (plan.isPending) return <Message kind="status">Loading the plan…</Message>;
  if (plan.isError) return <Message kind="error">{offline ? offlineReason : "Couldn't load the plan."}</Message>;
  const dateProblem = problems.date ?? problems.planId;
  return <form noValidate className="space-y-4" onSubmit={submit}>
    <p className="font-medium">{plan.data.name}</p>
    {days.length === 0
      ? <p className="text-ui-muted">This plan has no days to copy.</p>
      : <fieldset disabled={offline || run.isPending} className="min-w-0 space-y-4">
        {days.length > 1 && <div role="group" aria-label="What to add" className="flex flex-wrap gap-2">
          <Button isPressed={copy.whole} onClick={() => change({ whole: true })}>The whole plan ({days.length} days)</Button>
          <Button isPressed={!copy.whole} onClick={() => change({ whole: false })}>One day</Button>
        </div>}
        {!copy.whole && <Dropdown label="Plan day" value={dayId} error={problems.dayId} disabled={offline || run.isPending}
          options={days.map(({ id, label }) => ({ value: id, label }))} onChange={(dayId) => change({ dayId })} />}
        <TextField label={copy.whole ? "Start date" : "Onto date"} type="date" value={copy.date} error={dateProblem} onChange={(date) => change({ date })} />
        {copy.whole && isCalendarDate(copy.date) && <p className="text-sm text-ui-muted">
          Day 1 goes onto {longDateLabel(copy.date)}, and the last day onto {longDateLabel(lastCopiedDate(copy.date, days.length))}.
        </p>}
        <p className="text-sm text-ui-muted">Entries are added to what's already on those dates.</p>
        <Button type="submit" kind="main">{copy.whole ? "Add plan" : "Add day"}</Button>
      </fieldset>}
    <Button onClick={onBack}>Choose another plan</Button>
    {offline && <Message kind="status">{offlineReason}</Message>}
    {run.isError && Object.keys(problems).length === 0 && <Message kind="error">{problemMessage(run.error, "Couldn't add the plan.")}</Message>}
  </form>;
}

// Copies a plan into intake, the most recently edited plan offered first, then
// opens the day the copy starts on.
export function PlanCopySheet({ date, today, offlineReason, onClose }: { date: string; today: string; offlineReason: string; onClose: () => void }) {
  const client = useQueryClient();
  const navigate = useNavigate();
  const { offline } = useOfflineStatus();
  const [planId, setPlanId] = useState<number>();
  async function copied(day: IntakeDay) {
    // A whole plan reaches dates beyond the one returned.
    await client.invalidateQueries({ queryKey: intakeDaysKey });
    client.setQueryData(intakeDayKey(day.date), day);
    onClose();
    void navigate(dayPath(day.date, today));
  }
  return <Popup title="Add plan" closeLabel="Close" onClose={onClose}>
    {planId === undefined
      ? <PlanPicker disabled={offline} emptyText="No plans yet." onPick={setPlanId} />
      : <CopyForm planId={planId} date={date} offlineReason={offlineReason} onCopied={(day) => void copied(day)} onBack={() => setPlanId(undefined)} />}
  </Popup>;
}
