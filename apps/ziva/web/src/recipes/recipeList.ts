import { api } from "../api/client";
import type { components } from "../api/schema";
import { formatServings } from "../numbers";

export type RecipeSummary = components["schemas"]["RecipeSummary"];

export const recipesKey = ["recipes"];

export async function fetchRecipes() {
  const { data, error } = await api.GET("/recipes");
  if (error) throw error;
  return data;
}

export async function fetchRecipe(id: number) {
  const { data, error } = await api.GET("/recipes/{id}", { params: { path: { id } } });
  if (error) throw error;
  return data;
}

export function servingsText(servings: number) {
  return `${formatServings(servings)} ${servings === 1 ? "serving" : "servings"}`;
}

export function isRecipeNotFound(error: unknown) {
  return typeof error === "object" && error !== null && "status" in error && error.status === 404;
}
