import { api } from "../api/client";
import { ApiError } from "../api/errors";
import type { components } from "../api/schema";
import { serviceWorkerReady } from "../pwa";

export type RecipeGroceries = components["schemas"]["RecipeGroceries"];

// Every recipe's grocery items, part of the device's offline copy so that any
// recipe can be added to a grocery list offline.
export const recipeGroceriesKey = ["recipe-groceries"];

// Read through the worker, which keeps a copy and answers from it offline.
export async function fetchRecipeGroceries() {
  await serviceWorkerReady;
  const { data, error, response } = await api.GET("/recipe-groceries");
  if (error) throw new ApiError(response.status, error);
  return data;
}

export const recipeGroceriesQuery = { queryKey: recipeGroceriesKey, queryFn: fetchRecipeGroceries, retry: false, networkMode: "always" as const };
