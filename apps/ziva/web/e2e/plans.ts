import { randomUUID } from "node:crypto";
import { expect, type APIRequestContext, type Page } from "@playwright/test";
import type { components } from "../src/api/schema";

export type PlanDocument = components["schemas"]["PlanDocument"];

// Tests share one server, so each of them tells its own plans apart by name.
export function uniqueName(name: string) {
  return `${name} ${randomUUID().slice(0, 8)}`;
}

export async function createPlan(request: APIRequestContext, name: string): Promise<PlanDocument> {
  const response = await request.post("/api/plans", { data: { name } });
  expect(response.status()).toBe(201);
  return response.json();
}

export async function savePlan(request: APIRequestContext, plan: PlanDocument): Promise<PlanDocument> {
  const response = await request.put(`/api/plans/${plan.id}`, { data: plan });
  expect(response.status()).toBe(200);
  return response.json();
}

// Matches every address that changes a plan: its own, and those of its days and meals.
export const planChanges = (id: number) => new RegExp(`/api/plans/${id}(/(days|meals)(/.*)?)?$`);

// Keeps saves from reaching the server until the returned function is called, so
// that the changes made in the meantime queue up behind the first.
export async function holdSaves(page: Page, id: number) {
  let release = () => {};
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(planChanges(id), async (route) => {
    if (route.request().method() !== "GET") await held;
    await route.continue();
  });
  return release;
}

export async function firstMealTypeId(request: APIRequestContext): Promise<number> {
  const response = await request.get("/api/meal-types");
  const mealTypes: { id: number }[] = await response.json();
  const first = mealTypes[0];
  if (!first) throw new Error("the database has no meal types");
  return first.id;
}

export const zeroMacros = { calories: 0, protein: 0, carbs: 0, fat: 0 };

export async function createRecipe(request: APIRequestContext, name: string, servings: number): Promise<number> {
  // Zeros, not unknown macros, which would raise warnings of their own.
  const response = await request.post("/api/recipes", { data: { name, servings, macroOverride: zeroMacros } });
  expect(response.status()).toBe(201);
  const recipe: { id: number } = await response.json();
  return recipe.id;
}
