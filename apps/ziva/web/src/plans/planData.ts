import { ApiError } from "../api/errors";
import { api } from "../api/client";
import type { components } from "../api/schema";
import type { SendOnce } from "../useRequestKey";

export type Plan = components["schemas"]["PlanDocument"];
export type PlanView = components["schemas"]["PlanView"];
type PlanRow = components["schemas"]["PlanRow"];

// Device plan lists put the current plan first, then the most recently edited.
export function comparePlans(a: PlanRow, b: PlanRow) {
  return Number(b.current) - Number(a.current) || Date.parse(b.updatedAt) - Date.parse(a.updatedAt) || b.id - a.id;
}

// The list and a document are separate keys, so that refreshing the list never
// reloads a document being edited.
export const plansKey = ["plans"];
export const planDocumentsKey = ["plan"];
export const planKey = (id: number) => [...planDocumentsKey, id];
// What a plan yields is only ever read, so unlike the document it may refresh
// whenever it likes. Every saved change to the plan has to invalidate it.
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
