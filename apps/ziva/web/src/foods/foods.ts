import { api } from "../api/client";
import type { components } from "../api/schema";
import type { SendOnce } from "../useRequestKey";

type FoodRequest = components["schemas"]["FoodDraft"];

// Foods are read from the server only: neither the service worker nor the
// device's saved reads keep them.
export const foodsKey = ["foods"];

export async function fetchFoods(query = "") {
  const { data, error } = await api.GET("/foods", { params: { query: query.trim() ? { q: query.trim() } : {} } });
  if (error) throw error;
  return data ?? [];
}

export async function fetchFood(id: number) {
  const { data, error } = await api.GET("/foods/{id}", { params: { path: { id } } });
  if (error) throw error;
  return data;
}

// Creates a food, or saves one over the version that was read. A newer version
// refuses the save (409).
export async function saveFood(existing: { id: number; revision: number } | undefined, body: FoodRequest, sendOnce: SendOnce) {
  const { data, error } = existing === undefined
    ? await sendOnce(body, (header) => api.POST("/foods", { params: { header }, body }))
    : await api.PUT("/foods/{id}", { params: { path: { id: existing.id } }, body: { ...body, revision: existing.revision } });
  if (error) throw error;
  return data;
}

export type FoodSearch = components["schemas"]["FoodSearch"];
export type CatalogProduct = components["schemas"]["CatalogProduct"];

// Under foodsKey, so saving a food refreshes searches too.
export function foodSearchKey(query: string) {
  return [...foodsKey, "search", query.trim()];
}

// The user's foods first, then Catalog products (the Catalog only for two
// letters or more), and whether a Catalog is installed at all.
export async function searchFoods(query: string): Promise<FoodSearch> {
  const { data, error } = await api.GET("/food-search", { params: { query: query.trim() ? { q: query.trim() } : {} } });
  if (error) throw error;
  return data;
}

export type FoodBarcode = components["schemas"]["FoodBarcode"];

// What a scanned barcode leads to: the Food that has it, else the Catalog's
// product, else neither. Nothing is copied.
export async function findScannedBarcode(code: string): Promise<FoodBarcode> {
  const { data, error } = await api.GET("/food-barcodes/{code}", { params: { path: { code } } });
  if (error) throw error;
  return data;
}

export type FoodDeletion = components["schemas"]["FoodDeletion"];

// Deletes the food, unlinking the ingredients linked to it; a dry run only
// counts their recipes.
export async function deleteFood(id: number, dryRun = false): Promise<FoodDeletion> {
  const { data, error } = await api.DELETE("/foods/{id}", { params: { path: { id }, query: dryRun ? { dryRun } : {} } });
  if (error) throw error;
  return data;
}

// What deleting a food does to the recipes that use it.
export function deletionImpact(recipes: number) {
  if (recipes === 0) return "No recipes use it.";
  const used = recipes === 1 ? "1 recipe uses it. Its ingredients keep their names but are unlinked, so its" : `${recipes} recipes use it. Their ingredients keep their names but are unlinked, so their`;
  return `${used} computed macros change.`;
}
