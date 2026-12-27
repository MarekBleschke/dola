import { api } from "../api/client";
import type { components } from "../api/schema";
import type { SendOnce } from "../useRequestKey";

export type IntakeDay = components["schemas"]["IntakeDay"];
type EntryRequest = components["schemas"]["CalorieEntryDraft"];

// Intake is read from the server only: neither the service worker nor the
// device's saved reads keep it, so offline it says it needs the server.
export const intakeDaysKey = ["intake-days"];

export function intakeDayKey(date: string) {
  return [...intakeDaysKey, date];
}

export async function fetchIntakeDay(date: string) {
  const { data, error } = await api.GET("/intake-days/{date}", { params: { path: { date } } });
  if (error) throw error;
  return data;
}

// Every function that adds entries takes sendOnce, so that sending it again
// after a lost answer adds nothing twice.
export async function addEntry(date: string, mealTypeId: number, entry: EntryRequest, sendOnce: SendOnce) {
  const body = { mealTypeId, ...entry };
  const { data, error } = await sendOnce({ date, ...body }, (header) => api.POST("/intake-days/{date}/entries", { params: { path: { date }, header }, body }));
  if (error) throw error;
  return data;
}

export async function saveEntry(date: string, id: number, body: EntryRequest) {
  const { data, error } = await api.PUT("/intake-days/{date}/entries/{id}", { params: { path: { date, id } }, body });
  if (error) throw error;
  return data;
}

type FoodAmount = { amount: number; unit: string };

// The food a new entry copies: one of mine, a Catalog product, or a new food
// such as a custom food's. Adding the entry turns a product or new food into a
// food first.
export type EntryFood = { foodId: number } | { catalogKey: string } | { newFood: components["schemas"]["IntakeNewFood"] };

// Copies the food into a new entry: later changes to the food never reach it.
export async function addFoodEntry(date: string, mealTypeId: number, food: EntryFood, amount: FoodAmount, sendOnce: SendOnce) {
  const body = { mealTypeId, ...food, ...amount };
  const { data, error } = await sendOnce({ date, ...body }, (header) => api.POST("/intake-days/{date}/food-entries", { params: { path: { date }, header }, body }));
  if (error) throw error;
  return data;
}

// Counts the new amount from the entry's own copy of its food.
export async function changeFoodAmount(date: string, id: number, body: FoodAmount) {
  const { data, error } = await api.PUT("/intake-days/{date}/food-entries/{id}", { params: { path: { date, id } }, body });
  if (error) throw error;
  return data;
}

// My recipes whose names match the query, with their macros per serving now.
export function intakeRecipesKey(query: string) {
  return ["intake-recipes", query.trim()];
}

export async function findRecipes(query: string) {
  const { data, error } = await api.GET("/intake-recipes", { params: { query: query.trim() ? { q: query.trim() } : {} } });
  if (error) throw error;
  return data.recipes;
}

// Copies the recipe's name and macros per serving into a new entry: later
// changes to the recipe never reach it.
export async function addRecipeEntry(date: string, mealTypeId: number, recipeId: number, servings: number, sendOnce: SendOnce) {
  const body = { mealTypeId, recipeId, servings };
  const { data, error } = await sendOnce({ date, ...body }, (header) => api.POST("/intake-days/{date}/recipe-entries", { params: { path: { date }, header }, body }));
  if (error) throw error;
  return data;
}

// Counts the new servings from the entry's own copy of the recipe's macros.
export async function changeRecipeServings(date: string, id: number, servings: number) {
  const { data, error } = await api.PUT("/intake-days/{date}/recipe-entries/{id}", { params: { path: { date, id } }, body: { servings } });
  if (error) throw error;
  return data;
}

// Turns a recipe entry with unknown macros into a calorie entry, in its place.
export async function typeRecipeEntryByHand(date: string, id: number, body: EntryRequest) {
  const { data, error } = await api.POST("/intake-days/{date}/recipe-entries/{id}/calorie-entry", { params: { path: { date, id } }, body });
  if (error) throw error;
  return data;
}

// What was recently added in a meal type: the latest entry of each food,
// recipe or calorie entry name, newest first.
export function intakeRecentKey(mealTypeId: number) {
  return ["intake-recent", mealTypeId];
}

export async function fetchRecent(mealTypeId: number) {
  const { data, error } = await api.GET("/intake-recent", { params: { query: { mealTypeId } } });
  if (error) throw error;
  return data.entries;
}

// Adds a recent entry again: a food or recipe is copied again from its current
// state, or from the entry's own copy once it was deleted.
export async function addRecentAgain(date: string, mealTypeId: number, entryId: number, sendOnce: SendOnce) {
  const body = { mealTypeId, entryId };
  const { data, error } = await sendOnce({ date, ...body }, (header) => api.POST("/intake-days/{date}/recent-entries", { params: { path: { date }, header }, body }));
  if (error) throw error;
  return data;
}

export async function moveEntry(date: string, id: number, mealTypeId: number) {
  const { data, error } = await api.PUT("/intake-days/{date}/entries/{id}/meal-type", { params: { path: { date, id } }, body: { mealTypeId } });
  if (error) throw error;
  return data;
}

// Copies a plan day's meals onto date, after what is there: each entry keeps
// the plan name and the recipe's macros as they are now.
export async function copyPlanDay(date: string, planId: number, dayId: number, sendOnce: SendOnce) {
  const body = { planId, dayId };
  const { data, error } = await sendOnce({ date, ...body }, (header) => api.POST("/intake-days/{date}/plan-day-copies", { params: { path: { date }, header }, body }));
  if (error) throw error;
  return data;
}

// Copies every day of a plan onto consecutive dates from start, and returns
// the day of start.
export async function copyPlan(start: string, planId: number, sendOnce: SendOnce) {
  const body = { planId };
  const { data, error } = await sendOnce({ date: start, ...body }, (header) => api.POST("/intake-days/{date}/plan-copies", { params: { path: { date: start }, header }, body }));
  if (error) throw error;
  return data;
}

// Copies every entry on from onto date, after what is there, with exactly the
// values the entries hold.
export async function copyIntakeDay(date: string, from: string, sendOnce: SendOnce) {
  const body = { fromDate: from };
  const { data, error } = await sendOnce({ date, ...body }, (header) => api.POST("/intake-days/{date}/day-copies", { params: { path: { date }, header }, body }));
  if (error) throw error;
  return data;
}

// Copies one meal type's entries on from into a meal type on date, the same way.
export async function copyIntakeMeal(date: string, mealTypeId: number, from: string, fromMealTypeId: number, sendOnce: SendOnce) {
  const body = { mealTypeId, fromDate: from, fromMealTypeId };
  const { data, error } = await sendOnce({ date, ...body }, (header) => api.POST("/intake-days/{date}/meal-copies", { params: { path: { date }, header }, body }));
  if (error) throw error;
  return data;
}

// Removes every entry on date, in every meal type.
export async function clearDay(date: string) {
  const { data, error } = await api.DELETE("/intake-days/{date}/entries", { params: { path: { date } } });
  if (error) throw error;
  return data;
}

export async function removeEntry(date: string, id: number) {
  const { data, error } = await api.DELETE("/intake-days/{date}/entries/{id}", { params: { path: { date, id } } });
  if (error) throw error;
  return data;
}
