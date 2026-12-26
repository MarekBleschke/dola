import { api } from "../api/client";
import type { components } from "../api/schema";
import type { IntakeDay } from "./intakeData";
import { weekOf } from "./intakeDates";

type Macros = components["schemas"]["IntakeMacros"];
type GoalRequest = components["schemas"]["DailyGoalDraft"];
type RegularGoalRequest = Omit<components["schemas"]["RegularGoalDraft"], "$schema">;
export type GoalVersion = components["schemas"]["DailyGoalVersion"];

export const goalFields = [
  { key: "calories", label: "Calories", unit: "kcal" },
  { key: "protein", label: "Protein", unit: "g" },
  { key: "fat", label: "Fat", unit: "g" },
  { key: "carbs", label: "Carbs", unit: "g" },
] as const;

// The Daily goal as the form holds it: numbers stay text, as typed, until saved.
export type GoalForm = Record<(typeof goalFields)[number]["key"], string>;

export function emptyGoalForm(): GoalForm {
  return { calories: "", protein: "", carbs: "", fat: "" };
}

export function toGoalForm(goal: Macros | undefined): GoalForm {
  if (!goal) return emptyGoalForm();
  return { calories: String(goal.calories), protein: String(goal.protein), carbs: String(goal.carbs), fat: String(goal.fat) };
}

const filled = (...values: string[]) => values.every((value) => value.trim() !== "");

// The calories left after protein and fat, as whole grams of carbs. Empty until
// all three are typed.
export function restCarbs({ calories, protein, fat }: GoalForm): string {
  if (!filled(calories, protein, fat)) return "";
  return String(Math.max(0, Math.round((Number(calories) - 4 * Number(protein) - 9 * Number(fat)) / 4)));
}

// Carbs follow the other values while they are empty or equal to the rest.
export function carbsFollow(form: GoalForm): boolean {
  return form.carbs === "" || form.carbs === restCarbs(form);
}

export function changeGoalForm(form: GoalForm, field: keyof GoalForm, value: string): GoalForm {
  const changed = { ...form, [field]: value };
  return field !== "carbs" && carbsFollow(form) ? { ...changed, carbs: restCarbs(changed) } : changed;
}

// How far the macros are from the calories, when it is more than rounding and
// label figures explain.
export function macroMismatch({ calories, protein, carbs, fat }: GoalForm) {
  if (!filled(calories, protein, carbs, fat)) return undefined;
  const macroCalories = Math.round(4 * Number(protein) + 4 * Number(carbs) + 9 * Number(fat));
  const difference = macroCalories - Number(calories);
  return Math.abs(difference) > 25 ? { macroCalories, difference } : undefined;
}

// The request a form makes, or the values it still needs.
export function toGoalRequest(form: GoalForm): { body: GoalRequest } | { problems: Record<string, string> } {
  const problems: Record<string, string> = {};
  for (const { key, label } of goalFields) {
    if (form[key].trim() === "") problems[key] = `Enter ${label.toLowerCase()}.`;
  }
  if (Object.keys(problems).length > 0) return { problems };
  return { body: { calories: Number(form.calories), protein: Number(form.protein), carbs: Number(form.carbs), fat: Number(form.fat) } };
}

// Monday first, as weekOf has them.
export const weekdays = [
  { key: "monday", label: "Monday", shortLabel: "Mon" },
  { key: "tuesday", label: "Tuesday", shortLabel: "Tue" },
  { key: "wednesday", label: "Wednesday", shortLabel: "Wed" },
  { key: "thursday", label: "Thursday", shortLabel: "Thu" },
  { key: "friday", label: "Friday", shortLabel: "Fri" },
  { key: "saturday", label: "Saturday", shortLabel: "Sat" },
  { key: "sunday", label: "Sunday", shortLabel: "Sun" },
] as const;

export type Weekday = (typeof weekdays)[number]["key"];
export type GoalWeekForm = Record<Weekday, GoalForm>;

// The two ways to set the regular goal, and the goal of one date alone.
export type RegularWay = "sameEveryDay" | "byWeekday";
export type GoalWay = RegularWay | "oneDay";
export type GoalForms = { sameEveryDay: GoalForm; byWeekday: GoalWeekForm; oneDay: GoalForm };

type GoalDay = Pick<IntakeDay, "date" | "goal" | "oneDayGoal">;

function weekOfGoals(goalFor: (weekday: Weekday) => GoalForm): GoalWeekForm {
  return Object.fromEntries(weekdays.map(({ key }) => [key, goalFor(key)])) as GoalWeekForm;
}

// The version in force on a date. The server lists the earliest first.
function versionOn(versions: GoalVersion[], date: string) {
  return versions.findLast((version) => version.start <= date);
}

function regularGoalOn(versions: GoalVersion[], date: string): Macros | undefined {
  const version = versionOn(versions, date);
  const weekday = weekdays[weekOf(date).indexOf(date)];
  return version?.sameEveryDay ?? (weekday && version?.byWeekday?.[weekday.key]);
}

// The way the day's goal is set, or today's on a day before any goal.
export function startingWay(versions: GoalVersion[], day: GoalDay, today: string): GoalWay {
  if (day.oneDayGoal) return "oneDay";
  return (versionOn(versions, day.date) ?? versionOn(versions, today))?.byWeekday ? "byWeekday" : "sameEveryDay";
}

// What each way starts with. The regular ways apply from today, so they start
// from today's regular goal, even when the day shown had another.
export function goalForms(versions: GoalVersion[], day: GoalDay, today: string): GoalForms {
  const sameEveryDay = toGoalForm(regularGoalOn(versions, today));
  const week = versionOn(versions, today)?.byWeekday;
  return {
    sameEveryDay,
    byWeekday: weekOfGoals((weekday) => (week ? toGoalForm(week[weekday]) : sameEveryDay)),
    oneDay: toGoalForm(day.oneDayGoal ? day.goal : regularGoalOn(versions, day.date)),
  };
}

// Gives the same values to several weekdays. It copies them once: changing one
// of the weekdays later leaves the others.
export function copyToWeekdays(week: GoalWeekForm, goal: GoalForm, to: readonly Weekday[]): GoalWeekForm {
  return weekOfGoals((weekday) => (to.includes(weekday) ? goal : week[weekday]));
}

// The request for the regular goal set in one way, or the values it still
// needs, named as the server names them.
export function toRegularGoalRequest(way: RegularWay, forms: Pick<GoalForms, RegularWay>): { body: RegularGoalRequest } | { problems: Record<string, string> } {
  const problems: Record<string, string> = {};
  const read = (form: GoalForm, prefix: string): GoalRequest => {
    const request = toGoalRequest(form);
    if ("body" in request) return request.body;
    for (const [field, message] of Object.entries(request.problems)) problems[`${prefix}.${field}`] = message;
    return {};
  };
  const body = way === "sameEveryDay"
    ? { sameEveryDay: read(forms.sameEveryDay, way) }
    : { byWeekday: Object.fromEntries(weekdays.map(({ key }) => [key, read(forms.byWeekday[key], `${way}.${key}`)])) };
  return Object.keys(problems).length > 0 ? { problems } : { body };
}

export type Tolerances = Omit<components["schemas"]["GoalTolerances"], "$schema">;
export type RangeStatus = "below" | "in" | "above";

// Where an eaten value is against its goal range. Carbs have no range.
export function rangeStatus(key: keyof GoalForm, eaten: number, goal: number, tolerances: Tolerances): RangeStatus | undefined {
  if (key === "carbs") return undefined;
  const tolerance = key === "calories" ? goal * tolerances.caloriesPercent / 100 : key === "protein" ? tolerances.proteinGrams : tolerances.fatGrams;
  // Eaten values are sums of decimals, which land a hair off an exact edge.
  const slack = 1e-6;
  if (eaten < goal - tolerance - slack) return "below";
  return key !== "protein" && eaten > goal + tolerance + slack ? "above" : "in";
}

// One row per macro: what was eaten against the goal, and how much is left or
// over. Undefined before any goal.
export function goalComparison(day: { totals: Macros; goal?: Macros; remaining?: Macros }) {
  const { goal, remaining } = day;
  if (!goal || !remaining) return undefined;
  return goalFields.map(({ key, label, unit }) => ({
    key, label, unit, eaten: day.totals[key], goal: goal[key],
    left: Math.max(remaining[key], 0), over: Math.max(-remaining[key], 0),
  }));
}

export const dailyGoalsKey = ["daily-goals"];

export async function fetchGoalVersions() {
  const { data, error } = await api.GET("/daily-goals");
  if (error) throw error;
  return data.versions;
}

// Setting the regular goal changes it from `start` on: the device's own today.
export async function setRegularGoal(start: string, body: RegularGoalRequest) {
  const { data, error } = await api.PUT("/daily-goals/{start}", { params: { path: { start } }, body });
  if (error) throw error;
  return data;
}

// A one-day goal is used on its date in place of the regular goal.
export async function setOneDayGoal(date: string, body: GoalRequest) {
  const { data, error } = await api.PUT("/intake-days/{date}/goal", { params: { path: { date } }, body });
  if (error) throw error;
  return data;
}

export async function removeOneDayGoal(date: string) {
  const { data, error } = await api.DELETE("/intake-days/{date}/goal", { params: { path: { date } } });
  if (error) throw error;
  return data;
}

export const goalTolerancesKey = ["goal-tolerances"];

export async function fetchGoalTolerances(): Promise<Tolerances> {
  const { data, error } = await api.GET("/goal-tolerances");
  if (error) throw error;
  return data;
}

export async function setGoalTolerances(body: Tolerances): Promise<Tolerances> {
  const { data, error } = await api.PUT("/goal-tolerances", { body });
  if (error) throw error;
  return data;
}
