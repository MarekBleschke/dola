import { api } from "../api/client";
import { ApiError } from "../api/errors";
import type { components } from "../api/schema";
import type { LibraryContents, VariantGroup } from "./variantGroupData";

export type RecipeBook = components["schemas"]["RecipeBook"];

// A book as the list of books shows it.
export type RecipeBookSummary = components["schemas"]["RecipeBookSummary"];

export type RecipeBookDocument = components["schemas"]["RecipeBookDocument"];

// Covers the list of books and, as their keys start with it, every book read.
export const recipeBooksKey = ["recipe-books"];
export const recipeBookKey = (id: number) => [...recipeBooksKey, id];

export const recipeBooksPath = "/recipes/books";
export const recipeBookPath = (id: number) => `${recipeBooksPath}/${id}`;

// Every book, sorted by name.
export async function fetchRecipeBooks() {
  const { data, error, response } = await api.GET("/recipe-books");
  if (error) throw new ApiError(response.status, error);
  return data ?? [];
}

// One book with the ids of the recipes and variant groups filed in it.
export async function fetchRecipeBook(id: number) {
  const { data, error, response } = await api.GET("/recipe-books/{id}", { params: { path: { id } } });
  if (error) throw new ApiError(response.status, error);
  return data;
}

// Both refuse a blank name (422) or one another book has, ignoring case (409),
// with an ApiError whose message says so.
export async function createRecipeBook(name: string) {
  const { data, error, response } = await api.POST("/recipe-books", { body: { name } });
  if (error) throw new ApiError(response.status, error);
  return data;
}

export async function renameRecipeBook(id: number, name: string) {
  const { data, error, response } = await api.PATCH("/recipe-books/{id}", { params: { path: { id } }, body: { name } });
  if (error) throw new ApiError(response.status, error);
  return data;
}

// Deletes the book and keeps its recipes and variant groups.
export async function deleteRecipeBook(id: number) {
  const { error, response } = await api.DELETE("/recipe-books/{id}", { params: { path: { id } } });
  if (error) throw new ApiError(response.status, error);
}

// Filing a recipe where it already is, or taking out one that isn't there,
// changes nothing. Both answer 404 for a book or recipe that is gone.
export async function addRecipeToBook(id: number, recipeId: number) {
  const { error, response } = await api.PUT("/recipe-books/{id}/recipes/{recipeId}", { params: { path: { id, recipeId } } });
  if (error) throw new ApiError(response.status, error);
}

export async function removeRecipeFromBook(id: number, recipeId: number) {
  const { error, response } = await api.DELETE("/recipe-books/{id}/recipes/{recipeId}", { params: { path: { id, recipeId } } });
  if (error) throw new ApiError(response.status, error);
}

// The same for a whole variant group.
export async function addVariantGroupToBook(id: number, groupId: number) {
  const { error, response } = await api.PUT("/recipe-books/{id}/variant-groups/{groupId}", { params: { path: { id, groupId } } });
  if (error) throw new ApiError(response.status, error);
}

export async function removeVariantGroupFromBook(id: number, groupId: number) {
  const { error, response } = await api.DELETE("/recipe-books/{id}/variant-groups/{groupId}", { params: { path: { id, groupId } } });
  if (error) throw new ApiError(response.status, error);
}

// What a book's list shows, out of the whole library: the groups filed in it
// with the recipes they have now, and the recipes filed one by one, a variant
// too. One filed both ways is only in its group.
export function bookContents<Recipe extends { id: number; variantGroup?: VariantGroup | null }>(
  book: Pick<RecipeBookDocument, "recipeIds" | "variantGroupIds">,
  library: Recipe[],
  groups: VariantGroup[],
): LibraryContents<Recipe> {
  const filed = new Set(book.recipeIds);
  const filedGroups = new Set(book.variantGroupIds);
  const isGrouped = ({ variantGroup }: Recipe) => !!variantGroup && filedGroups.has(variantGroup.id);
  return {
    groups: groups.filter(({ id }) => filedGroups.has(id)),
    grouped: library.filter(isGrouped),
    individual: library.filter((recipe) => filed.has(recipe.id) && !isGrouped(recipe)),
  };
}

// Whether the book contains the recipe, on its own or through its group.
export function isInBook(book: Pick<RecipeBookDocument, "recipeIds" | "variantGroupIds">, recipe: { id: number; variantGroup?: VariantGroup | null }) {
  return book.recipeIds.includes(recipe.id) || (!!recipe.variantGroup && book.variantGroupIds.includes(recipe.variantGroup.id));
}

// A recipe's own screen. Opened from a book, its address names the book, so
// that the way back outlives a reload.
export function recipePath(id: number, bookId?: number) {
  return bookId === undefined ? `/recipes/${id}` : `/recipes/${id}?book=${bookId}`;
}

export function recipeCountLabel(count: number) {
  return `${count} ${count === 1 ? "recipe" : "recipes"}`;
}
