import type { QueryClient } from "@tanstack/react-query";
import { groceryListKey, type GroceryList, type GroceryRead } from "./groceryLists";
import { newWaitingItemId, storeWaitingList, storeWaitingRecipeAdd, waitingChanges } from "./groceryOffline";
import { recipeGroceriesKey, recipeGroceriesQuery, type RecipeGroceries } from "../recipes/recipeGroceries";
import { shownGroceryList } from "./shownGroceryList";
import { recipeAddItems } from "./waitingPlanAdd";
import type { ListId } from "./waitingChanges";

// The recipe's groceries an add works from: fresh while the server answers, or
// else the device's saved copy (ADR 0006).
async function groceriesToAdd(client: QueryClient, recipeId: number, offline: boolean): Promise<RecipeGroceries> {
  const saved = () => client.getQueryData<RecipeGroceries[]>(recipeGroceriesKey);
  const all = offline && saved() ? saved() : await client.fetchQuery({ ...recipeGroceriesQuery, staleTime: 0 }).catch(() => saved());
  if (!all) throw new Error("This recipe isn't saved on this device. Adding it needs the server.");
  const recipe = all.find(({ id }) => id === recipeId);
  if (!recipe) throw new Error("This recipe no longer exists.");
  if (recipe.items.length === 0) throw new Error("This recipe has no ingredients to add.");
  return recipe;
}

// Adds servings of a recipe to a grocery list on the device, online or not, as a
// waiting recipe add (see planListAdds.ts for plans).
export async function addRecipeToList(client: QueryClient, listId: ListId, recipeId: number, servings: number, offline: boolean) {
  const recipe = await groceriesToAdd(client, recipeId, offline);
  const read = client.getQueryData<GroceryRead<GroceryList>>(groceryListKey(listId));
  const shown = shownGroceryList(read?.data, waitingChanges()[listId] ?? []);
  storeWaitingRecipeAdd(listId, recipe.name, recipeAddItems(recipe, servings, shown.items, newWaitingItemId));
}

// A new grocery list from a recipe, made on the device under the recipe's name.
// It returns the new list's key.
export async function newListFromRecipe(client: QueryClient, recipeId: number, servings: number, offline: boolean) {
  const recipe = await groceriesToAdd(client, recipeId, offline);
  const key = storeWaitingList(recipe.name);
  storeWaitingRecipeAdd(key, recipe.name, recipeAddItems(recipe, servings, [], newWaitingItemId));
  return key;
}
