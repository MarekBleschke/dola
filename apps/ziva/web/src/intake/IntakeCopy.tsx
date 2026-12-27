import { Button, Message, Popup, TextField } from "@marekbleschke/ui";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState, type SubmitEvent } from "react";
import { useNavigate } from "react-router";
import { problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { copyIntakeDay, copyIntakeMeal, intakeDayKey, type IntakeDay } from "./intakeData";
import { addDays, dayPath, isCalendarDate, longDateLabel } from "./intakeDates";
import { MealTypeChoice } from "./IntakeMealTypeChoice";
import { useOfflineStatus } from "../offline/offline";
import { useReloadHold } from "../useReloadHold";
import { useRequestKey } from "../useRequestKey";

type ApiProblem = components["schemas"]["ErrorModel"];
type Target = { date: string; mealTypeId: number };

// Copies an intake meal, or the whole day without one, then opens the day it
// went to. It goes to the day after the copied one unless another is chosen.
export function IntakeCopySheet({ day, meal, today, offlineReason, onClose }: { day: IntakeDay; meal?: IntakeDay["mealTypes"][number]; today: string; offlineReason: string; onClose: () => void }) {
  const client = useQueryClient();
  const navigate = useNavigate();
  const { offline } = useOfflineStatus();
  const [target, setTarget] = useState<Target>(() => ({ date: addDays(day.date, 1), mealTypeId: meal?.mealTypeId ?? 0 }));
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [dirty, setDirty] = useState(false);
  const sendOnce = useRequestKey();
  const run = useMutation<IntakeDay, ApiProblem, Target>({
    networkMode: "always",
    mutationFn: (submitted) => {
      if (!isCalendarDate(submitted.date)) throw { type: "about:blank", status: 422, detail: "Choose a date.", errors: [{ location: "date", message: "Choose a date." }] } satisfies ApiProblem;
      return meal ? copyIntakeMeal(submitted.date, submitted.mealTypeId, day.date, meal.mealTypeId, sendOnce) : copyIntakeDay(submitted.date, day.date, sendOnce);
    },
    onMutate: () => setProblems({}),
    onSuccess: (copied) => {
      client.setQueryData(intakeDayKey(copied.date), copied);
      onClose();
      if (copied.date !== day.date) void navigate(dayPath(copied.date, today));
    },
    onError: (error) => setProblems(Object.fromEntries((error.errors ?? []).map(({ location, message }) => [location ?? "", message ?? ""]))),
  });
  useReloadHold(dirty || run.isPending);

  function change(part: Partial<Target>) {
    setTarget((current) => ({ ...current, ...part }));
    setDirty(true);
  }
  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!offline && !run.isPending) run.mutate(target);
  }
  const count = (meal ? [meal] : day.mealTypes).reduce((sum, group) => sum + group.entries.length, 0);
  const title = meal ? `Copy ${meal.name}` : "Copy day";
  return <Popup title={title} closeLabel="Close" onClose={onClose}>
    <form noValidate className="space-y-4" onSubmit={submit}>
      <p className="text-sm text-ui-muted">{count} {count === 1 ? "entry" : "entries"} from {longDateLabel(day.date)}.</p>
      <fieldset disabled={offline || run.isPending} className="min-w-0 space-y-4">
        <TextField label="Onto date" type="date" value={target.date} error={problems.date ?? problems.fromDate} onChange={(date) => change({ date })} />
        {meal && <MealTypeChoice value={target.mealTypeId} mealTypes={day.mealTypes} disabled={offline || run.isPending} error={problems.mealTypeId} onChange={(mealTypeId) => change({ mealTypeId })} />}
        {isCalendarDate(target.date) && <p className="text-sm text-ui-muted">Added to what's already on {longDateLabel(target.date)}.</p>}
        <Button type="submit" kind="main">{title}</Button>
      </fieldset>
      {offline && <Message kind="status">{offlineReason}</Message>}
      {run.isError && Object.keys(problems).length === 0 && <Message kind="error">{problemMessage(run.error, "Couldn't copy the entries.")}</Message>}
    </form>
  </Popup>;
}
