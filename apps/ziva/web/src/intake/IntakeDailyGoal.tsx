import { Button, ChipGroup, List, Message, Popup, Row, Tabs, TextField } from "@marekbleschke/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type SubmitEvent } from "react";
import { problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { formatSummaryNumber } from "../numbers";
import { useOfflineStatus } from "../offline/offline";
import { useReloadHold } from "../useReloadHold";
import { carbsFollow, changeGoalForm, copyToWeekdays, dailyGoalsKey, fetchGoalVersions, goalFields, goalForms, macroMismatch, removeOneDayGoal, restCarbs, setOneDayGoal, setRegularGoal, startingWay, toGoalRequest, toRegularGoalRequest, weekdays, type GoalForm, type GoalForms, type GoalVersion, type GoalWay, type GoalWeekForm, type Weekday } from "./dailyGoal";
import { intakeDaysKey, type IntakeDay } from "./intakeData";
import { longDateLabel } from "./intakeDates";
import { GoalRanges } from "./IntakeGoalRanges";

type ApiProblem = components["schemas"]["ErrorModel"];
type SheetProps = { day: IntakeDay; today: string; offlineReason: string; onClose: () => void };

function missingValues(problems: Record<string, string>): ApiProblem {
  return { type: "about:blank", status: 422, detail: "Enter every value.", errors: Object.entries(problems).map(([location, message]) => ({ location, message })) };
}

// The four values of one goal. Problems are named prefix and field. Carbs fill
// the rest of the calories until they are typed.
function GoalFields({ form, problems, prefix = "", onChange }: { form: GoalForm; problems: Record<string, string>; prefix?: string; onChange: (form: GoalForm) => void }) {
  const mismatch = macroMismatch(form);
  return <>
    {goalFields.map(({ key, label, unit }) => <TextField key={key} label={`${label} (${unit})`} type="number" step="any" inputMode="decimal"
      value={form[key]} error={problems[prefix + key]} onChange={(value) => onChange(changeGoalForm(form, key, value))} />)}
    {!carbsFollow(form) && restCarbs(form) !== "" && <div><Button onClick={() => onChange({ ...form, carbs: restCarbs(form) })}>Fill the rest</Button></div>}
    {mismatch && <Message kind="caution">Macros add up to {formatSummaryNumber(mismatch.macroCalories)} kcal, {formatSummaryNumber(Math.abs(mismatch.difference))} {mismatch.difference > 0 ? "over" : "under"} the goal.</Message>}
  </>;
}

// Changes one weekday's goal in the open draft, and copies it to the other
// weekdays that are ticked.
function WeekdayPopup({ weekday, goal, onDone, onClose }: { weekday: (typeof weekdays)[number]; goal: GoalForm; onDone: (goal: GoalForm, to: Weekday[]) => void; onClose: () => void }) {
  const [form, setForm] = useState(goal);
  const [others, setOthers] = useState<Weekday[]>([]);
  const [problems, setProblems] = useState<Record<string, string>>({});
  const choices = weekdays.filter(({ key }) => key !== weekday.key);
  function done() {
    const request = toGoalRequest(form);
    if ("problems" in request) setProblems(request.problems);
    else onDone(form, [weekday.key, ...others]);
  }
  return <Popup title={weekday.label} closeLabel="Close" onClose={onClose} onSubmit={done}
    actions={<><Button type="submit" kind="main">Done</Button><Button onClick={onClose}>Cancel</Button></>}>
    <GoalFields form={form} problems={problems} onChange={setForm} />
    <ChipGroup label="Also use for" columns={3} values={others} onChange={setOthers}
      options={choices.map(({ key, label, shortLabel }) => ({ value: key, label: shortLabel, spokenLabel: label }))} />
    <div><Button onClick={() => setOthers(choices.map(({ key }) => key))}>All days</Button></div>
  </Popup>;
}

function WeekdayList({ week, problems, disabled, onOpen }: { week: GoalWeekForm; problems: Record<string, string>; disabled: boolean; onOpen: (weekday: Weekday) => void }) {
  return <List label="Weekdays">{weekdays.map(({ key, label }) => {
    const request = toGoalRequest(week[key]);
    const goal = "body" in request ? request.body : undefined;
    const wrong = goalFields.flatMap((field) => problems[`byWeekday.${key}.${field.key}`] ?? []);
    return <Row key={key} name={label} openLabel={`Edit: ${label}`} openDisabled={disabled} onOpen={() => onOpen(key)}
      detail={goal && `P ${formatSummaryNumber(goal.protein ?? 0)} · F ${formatSummaryNumber(goal.fat ?? 0)} · C ${formatSummaryNumber(goal.carbs ?? 0)}`}
      value={goal ? `${formatSummaryNumber(goal.calories ?? 0)} kcal` : null}
      notes={wrong.length > 0 && <span className="text-ui-danger">{wrong.join(" ")}</span>} />;
  })}</List>;
}

function GoalForm({ versions, day, today, offlineReason, onClose }: SheetProps & { versions: GoalVersion[] }) {
  const client = useQueryClient();
  const { offline } = useOfflineStatus();
  const [way, setWay] = useState<GoalWay>(() => startingWay(versions, day, today));
  const [forms, setForms] = useState<GoalForms>(() => goalForms(versions, day, today));
  const [weekday, setWeekday] = useState<Weekday>();
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [dirty, setDirty] = useState(false);
  const save = useMutation<unknown, ApiProblem, GoalWay | "regular">({
    networkMode: "always",
    mutationFn: async (submitted) => {
      if (submitted === "regular") return removeOneDayGoal(day.date);
      if (submitted === "oneDay") {
        const request = toGoalRequest(forms.oneDay);
        if ("problems" in request) throw missingValues(request.problems);
        return setOneDayGoal(day.date, request.body);
      }
      const request = toRegularGoalRequest(submitted, forms);
      if ("problems" in request) throw missingValues(request.problems);
      return setRegularGoal(today, request.body);
    },
    onMutate: () => setProblems({}),
    onSuccess: async () => {
      // A regular goal changes every day from today on, so every day read is stale. The
      // goals are read again too, or this sheet opened again at once would start from the old ones.
      await Promise.all([client.invalidateQueries({ queryKey: intakeDaysKey }), client.invalidateQueries({ queryKey: dailyGoalsKey })]);
      onClose();
    },
    onError: (error) => setProblems(Object.fromEntries((error.errors ?? []).map(({ location, message }) => [location ?? "", message ?? ""]))),
  });
  useReloadHold(dirty || save.isPending);
  const busy = offline || save.isPending;

  function change(part: Partial<GoalForms>) {
    setForms((current) => ({ ...current, ...part }));
    setDirty(true);
  }
  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!busy) save.mutate(way);
  }
  const regularNote = <p className="text-sm text-ui-muted">Applies from {longDateLabel(today)} onward. Earlier days keep the goal they had.
    {day.oneDayGoal && ` ${longDateLabel(day.date)} keeps its own goal.`}</p>;
  const opened = weekdays.find(({ key }) => key === weekday);
  return <>
    <form noValidate className="space-y-4" onSubmit={submit}>
      <Tabs<GoalWay> label="How the goal is set" value={way} onChange={(chosen) => { setWay(chosen); setProblems({}); save.reset(); }} tabs={[
        { id: "sameEveryDay", label: "Same every day", content: <fieldset disabled={busy} className="min-w-0 space-y-4">
          {regularNote}
          <GoalFields form={forms.sameEveryDay} problems={problems} prefix="sameEveryDay." onChange={(sameEveryDay) => change({ sameEveryDay })} />
        </fieldset> },
        { id: "byWeekday", label: "By weekday", content: <div className="space-y-4">
          {regularNote}
          <WeekdayList week={forms.byWeekday} problems={problems} disabled={busy} onOpen={setWeekday} />
        </div> },
        { id: "oneDay", label: "Only this day", content: <fieldset disabled={busy} className="min-w-0 space-y-4">
          <p className="text-sm text-ui-muted">Only {longDateLabel(day.date)}. Other days keep their goals.</p>
          <GoalFields form={forms.oneDay} problems={problems} onChange={(oneDay) => change({ oneDay })} />
        </fieldset> },
      ]} />
      <div className="flex flex-wrap gap-2">
        <Button type="submit" kind="main" disabled={busy}>Save goal</Button>
        {way === "oneDay" && day.oneDayGoal && <Button disabled={busy} onClick={() => save.mutate("regular")}>Use the regular goal</Button>}
      </div>
      {offline && <Message kind="status">{offlineReason}</Message>}
      {save.isError && Object.keys(problems).length === 0 && <Message kind="error">{problemMessage(save.error, "Couldn't save the goal.")}</Message>}
    </form>
    {opened && <WeekdayPopup key={opened.key} weekday={opened} goal={forms.byWeekday[opened.key]} onClose={() => setWeekday(undefined)}
      onDone={(goal, to) => { change({ byWeekday: copyToWeekdays(forms.byWeekday, goal, to) }); setProblems({}); setWeekday(undefined); }} />}
  </>;
}

// Sets the Daily goal: the regular one from today on, in one of its two ways,
// or the day's own.
export function GoalSheet(props: SheetProps) {
  const { offline } = useOfflineStatus();
  // Read afresh each time, as the form keeps the values it starts with.
  const versions = useQuery({ queryKey: dailyGoalsKey, queryFn: fetchGoalVersions, networkMode: "always", retry: offline ? false : 1, staleTime: 0, gcTime: 0 });
  return <Popup title="Daily goal" closeLabel="Close" onClose={props.onClose}>
    {versions.data ? <GoalForm {...props} versions={versions.data} />
      : versions.isError ? <Message kind="error">{offline ? `${props.offlineReason} Try again when you're online.` : "Couldn't load the goal."}</Message>
      : <Message kind="status">Loading the goal…</Message>}
    <GoalRanges offlineReason={props.offlineReason} />
  </Popup>;
}
