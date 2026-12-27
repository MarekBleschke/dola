import { ApiError } from "../api/errors";
import { api } from "../api/client";
import type { components } from "../api/schema";
import type { SendOnce } from "../useRequestKey";

export type Plan = components["schemas"]["PlanDocument"];
export type PlanView = components["schemas"]["PlanView"];
export type MealChange = components["schemas"]["PlanMealChange"];
type PlanRow = components["schemas"]["PlanRow"];
type NewPlanDay = components["schemas"]["NewPlanDay"];
type NewPlanMeal = components["schemas"]["NewPlanMeal"];
type DayPlace = components["schemas"]["DayPlace"];

// Device plan lists put the current plan first, then the most recently edited.
export function comparePlans(a: PlanRow, b: PlanRow) {
  return Number(b.current) - Number(a.current) || Date.parse(b.updatedAt) - Date.parse(a.updatedAt) || b.id - a.id;
}

// The list and a document are separate keys, so that refreshing the list never
// reloads a document being edited.
export const plansKey = ["plans"];
export const planDocumentsKey = ["plan"];
export const planKey = (id: number) => [...planDocumentsKey, id];
// What a plan yields is only ever read, so it may refresh whenever it likes,
// unlike the document, which waits for the changes on their way. Every saved change to the plan has to invalidate it.
export const planViewsKey = ["plan-view"];
export const planViewKey = (id: number) => [...planViewsKey, id];
// Which plan is current has a key of its own too, so that a mark moving from one
// plan to another reloads no document.
export const currentPlanKey = ["current-plan"];

export async function fetchPlans() {
  const { data, error, response } = await api.GET("/plans");
  if (error) throw new ApiError(response.status, error);
  return data;
}

export async function fetchPlan(id: number) {
  const { data, error, response } = await api.GET("/plans/{id}", { params: { path: { id } } });
  if (error) throw new ApiError(response.status, error);
  return data;
}

export async function fetchPlanView(id: number) {
  const { data, error, response } = await api.GET("/plans/{id}/view", { params: { path: { id } } });
  if (error) throw new ApiError(response.status, error);
  return data;
}

export async function createPlan(name: string, sendOnce: SendOnce) {
  const { data, error, response } = await sendOnce({ name }, (header) => api.POST("/plans", { params: { header }, body: { name } }));
  if (error) throw new ApiError(response.status, error);
  return data;
}

export async function savePlan(plan: Plan) {
  const { data, error, response } = await api.PUT("/plans/{id}", { params: { path: { id: plan.id } }, body: plan });
  if (error) throw new ApiError(response.status, error);
  return data;
}

// The operations that change one day or meal. Each returns the whole plan as it is
// now, with changes made elsewhere.

type PlanAnswer = { data?: Plan; error?: components["schemas"]["ErrorModel"]; response: Response };

function planFrom({ data, error, response }: PlanAnswer) {
  if (!data) throw new ApiError(response.status, error ?? {});
  return data;
}

// The new ID belongs to the answer and not to the plan, which is kept and sent back.
function addedFrom(answer: PlanAnswer) {
  const { addedId, ...saved } = planFrom(answer);
  return { saved, addedId };
}

export async function addPlanDay(id: number, day: NewPlanDay, key: string) {
  return addedFrom(await api.POST("/plans/{id}/days", { params: { path: { id }, header: { "Request-Key": key } }, body: day }));
}

export async function renamePlanDay(id: number, dayId: number, label: string) {
  return planFrom(await api.PATCH("/plans/{id}/days/{dayId}", { params: { path: { id, dayId } }, body: { label } }));
}

export async function movePlanDay(id: number, dayId: number, place: DayPlace) {
  return planFrom(await api.POST("/plans/{id}/days/{dayId}/move", { params: { path: { id, dayId } }, body: place }));
}

export async function removePlanDay(id: number, dayId: number) {
  return planFrom(await api.DELETE("/plans/{id}/days/{dayId}", { params: { path: { id, dayId } } }));
}

export async function addPlanMeal(id: number, dayId: number, meal: NewPlanMeal, key: string) {
  return addedFrom(await api.POST("/plans/{id}/days/{dayId}/meals", { params: { path: { id, dayId }, header: { "Request-Key": key } }, body: meal }));
}

export async function changePlanMeal(id: number, mealId: number, change: MealChange) {
  return planFrom(await api.PATCH("/plans/{id}/meals/{mealId}", { params: { path: { id, mealId } }, body: change }));
}

export async function removePlanMeal(id: number, mealId: number) {
  return planFrom(await api.DELETE("/plans/{id}/meals/{mealId}", { params: { path: { id, mealId } } }));
}

export async function duplicatePlan(id: number, sendOnce: SendOnce) {
  const { data, error, response } = await sendOnce({ id }, (header) => api.POST("/plans/{id}/duplicate", { params: { header, path: { id } } }));
  if (error) throw new ApiError(response.status, error);
  return data;
}

export async function deletePlan(id: number) {
  const { error, response } = await api.DELETE("/plans/{id}", { params: { path: { id } } });
  if (error) throw new ApiError(response.status, error);
}

export async function fetchCurrentPlan() {
  const { data, error, response } = await api.GET("/current-plan");
  if (error) throw new ApiError(response.status, error);
  return data;
}

export async function setCurrentPlan(planId: number) {
  const { data, error, response } = await api.PUT("/current-plan", { body: { planId } });
  if (error) throw new ApiError(response.status, error);
  return data;
}

function count(amount: number, noun: string) {
  return `${amount} ${noun}${amount === 1 ? "" : "s"}`;
}

export function planCounts({ dayCount, recipeCount, warningCount }: Pick<PlanRow, "dayCount" | "recipeCount" | "warningCount">) {
  return [count(dayCount, "day"), count(recipeCount, "recipe"), count(warningCount, "warning")].join(" · ");
}

// The saved plan's counterpart of isDayIncomplete, which judges a day in the editor.
export function isSummaryDayIncomplete({ meals }: { meals: Pick<PlanView["summary"]["days"][number]["meals"][number], "placeholder" | "macros">[] }) {
  return meals.some(({ placeholder, macros }) => placeholder || macros === null);
}
