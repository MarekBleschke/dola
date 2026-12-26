import { api } from "../api/client";
import type { components } from "../api/schema";

export type MealType = components["schemas"]["MealType"];

export const mealTypesKey = ["meal-types"];

export async function fetchMealTypes() {
  const { data, error } = await api.GET("/meal-types");
  if (error) throw error;
  return data;
}

export async function addMealType(name: string) {
  const { data, error } = await api.POST("/meal-types", { body: { name } });
  if (error) throw error;
  return data;
}

export async function deleteMealType(id: number, reassignTo?: number) {
  const { error } = await api.DELETE("/meal-types/{id}", { params: { path: { id }, query: { reassignTo } } });
  if (error) throw error;
}

export async function renameMealType(id: number, name: string) {
  const { data, error } = await api.PATCH("/meal-types/{id}", { params: { path: { id } }, body: { name } });
  if (error) throw error;
  return data;
}

export async function reorderMealTypes(list: MealType[]) {
  const { data, error } = await api.PUT("/meal-types/order", { body: { ids: list.map(({ id }) => id) } });
  if (error) throw error;
  return data;
}
