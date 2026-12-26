import { expect, type APIRequestContext } from "@playwright/test";
import { createPlan, firstMealTypeId, savePlan, uniqueName } from "./plans";

type List = { id: number; items: { id: number; name: string }[] };

async function recipe(request: APIRequestContext, name: string, ingredients: { name: string; amount: number; unit?: string }[]) {
  const response = await request.post("/api/recipes", { data: { name, servings: 1, ingredients } });
  return (await response.json() as { id: number }).id;
}

// A list from a plan with soup and pancakes and a hand-added item, in the
// custom order napkins, milk, flour, eggs, leeks. Eggs are checked, then leeks,
// so leeks are on top of the cart.
export async function shoppingList(request: APIRequestContext) {
  const soup = await recipe(request, "Soup", [{ name: "Milk", amount: 400, unit: "ml" }, { name: "Leeks", amount: 2 }]);
  const pancakes = await recipe(request, "Pancakes", [{ name: "Milk", amount: 600, unit: "ml" }, { name: "Eggs", amount: 4 }, { name: "Flour", amount: 1500, unit: "g" }]);
  const plan = await createPlan(request, uniqueName("Copy week"));
  const mealTypeId = await firstMealTypeId(request);
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId, recipeId: soup, servings: 1 }, { mealTypeId, recipeId: pancakes, servings: 1 }] }] });
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Corner shop", planId: plan.id } })).json() as List;
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "napkins" } })).json() as List;
  const id = (name: string) => list.items.find(entry => entry.name === name)?.id;
  expect((await request.post(`/api/grocery-lists/${list.id}/moves`, { data: { key: "order", ids: ["napkins", "milk", "flour", "eggs", "leeks"].map(id), place: "top" } })).ok()).toBeTruthy();
  for (const name of ["eggs", "leeks"]) {
    expect((await request.put(`/api/grocery-lists/${list.id}/checks`, { data: { checks: [{ id: id(name), checked: true }] } })).ok()).toBeTruthy();
  }
  return list;
}

const cart = ["In the cart", "- [x] leeks 2", "- [x] eggs 4"];
// The shopping list's text in each view mode, by the name of the view's tab.
export const shoppingListText: Record<string, string> = {
  "A–Z": ["Corner shop", "", "- flour 1.5 kg", "- milk 1 L", "- napkins", "", ...cart].join("\n"),
  "By recipe": ["Corner shop", "", "Added by hand", "- napkins", "", "Pancakes", "- flour 1.5 kg of 1.5 kg", "- milk 600 ml of 1 L", "", "Soup", "- milk 400 ml of 1 L", "", ...cart].join("\n"),
  "Custom": ["Corner shop", "", "- napkins", "- milk 1 L", "- flour 1.5 kg", "", ...cart].join("\n"),
};
