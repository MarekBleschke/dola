import type { components } from "../api/schema";
import type { GroceryItem } from "./groceryViews";
import type { PlanView } from "../plans/planData";
import type { RecipeGroceries } from "../recipes/recipeGroceries";
import { isWaitingItem, planItemKey } from "./waitingItems";

type GroceryShare = components["schemas"]["GroceryShare"];

// A plan added to a grocery list on the device (ADR 0006): the items the device
// worked out from its saved copy of the plan's view at the moment of adding,
// with their recipe shares. The server later gets exactly these items, not the
// plan as it is by then (ADR 0003). Each item has an id made on the device,
// below zero, which names it while it waits; a check on it travels inside the
// plan add, so the item arrives checked.
// A waiting recipe add is one too, with the recipe's name in place of a plan's
// and shares that name no plan.
export type WaitingPlanItem = { id: number; name: string; amount: number; unit?: string; shares: GroceryShare[]; checked: boolean; checkedAt?: string };
export type WaitingPlanAdd = { kind: "plan"; key: string; madeAt: string; refused?: string; planName: string; recipeName?: string; items: WaitingPlanItem[] };

// The one place the device merges grocery items as the server does: same name
// ignoring case, same unit (see MatchesGroceryItem on the server).
const sameItem = (a: { name: string; unit?: string }, b: { name: string; unit?: string }) =>
  a.name.toLocaleLowerCase() === b.name.toLocaleLowerCase() && (a.unit ?? "") === (b.unit ?? "");

// The items with a waiting plan add merged in, as the server will merge them:
// amounts are summed, shares appended, and an item is checked only while all it
// holds is checked, so a checked item that gains an amount goes back to the
// items to buy. Items that match nothing go to the bottom in the plan's order.
// It also names the ids of every item the add touched.
export function mergePlanAdd(items: GroceryItem[], add: WaitingPlanAdd): { items: GroceryItem[]; touched: number[] } {
  const merged = [...items];
  const touched: number[] = [];
  let bottom = Math.max(-1, ...items.map((entry) => entry.position)) + 1;
  for (const planItem of add.items) {
    const index = merged.findIndex((entry) => sameItem(entry, planItem));
    const existing = merged[index];
    if (!existing) {
      merged.push({ id: planItem.id, name: planItem.name, amount: planItem.amount, ...(planItem.unit ? { unit: planItem.unit } : {}), position: bottom++, checked: planItem.checked,
        ...(planItem.checked && planItem.checkedAt ? { checkedAt: planItem.checkedAt } : {}), shares: planItem.shares });
      touched.push(planItem.id);
      continue;
    }
    const checked = existing.checked && planItem.checked;
    const times = [existing.checkedAt, planItem.checkedAt].filter((at): at is string => at !== undefined).sort();
    merged[index] = { ...existing, amount: (existing.amount ?? 0) + planItem.amount, checked, checkedAt: checked ? times.at(-1) : undefined, shares: [...existing.shares, ...planItem.shares] };
    touched.push(existing.id);
  }
  return { items: merged, touched };
}

// The items a plan adds, from the device's saved copy of its view. An item that
// will merge into an item from another waiting plan add takes that item's id,
// so the shown row and its check stay one; any other gets a new id from newId.
export function planAddItems(view: PlanView, shown: GroceryItem[], newId: () => number): WaitingPlanItem[] {
  return addItems(view.groceries.items.map((entry) => ({
    ...entry, shares: entry.recipes.map((share) => ({ recipeName: share.recipeName, planName: view.plan.name, amount: share.amount })),
  })), shown, newId);
}

// The items that servings of a recipe add, from the device's saved copy of its
// groceries, which are for the recipe's own serving count.
export function recipeAddItems(recipe: RecipeGroceries, servings: number, shown: GroceryItem[], newId: () => number): WaitingPlanItem[] {
  return addItems(recipe.items.map((entry) => {
    const amount = entry.amount * servings / recipe.servings;
    return { ...entry, amount, shares: [{ recipeName: recipe.name, planName: "", amount }] };
  }), shown, newId);
}

function addItems(entries: { name: string; amount: number; unit?: string; shares: GroceryShare[] }[], shown: GroceryItem[], newId: () => number): WaitingPlanItem[] {
  return entries.map(({ name, amount, unit, shares }) => {
    const waiting = shown.find((item) => isWaitingItem(item.id) && sameItem(item, { name, unit }));
    return { id: waiting?.id ?? newId(), name, amount, ...(unit ? { unit } : {}), shares, checked: false };
  });
}

// The changes with a check made on the device for a waiting plan item: it is
// set on every waiting plan add's item with that id.
export function checkPlanItem<Change extends { kind: string }>(changes: Change[], id: number, checked: boolean, checkedAt: string): Change[] {
  return changes.map((change) => {
    if (change.kind !== "plan") return change;
    const add = change as unknown as WaitingPlanAdd;
    if (!add.items.some((entry) => entry.id === id)) return change;
    return { ...change, items: add.items.map((entry) => entry.id !== id ? entry : { ...entry, checked, checkedAt: checked ? checkedAt : undefined }) };
  });
}

// The request that sends a waiting plan add, each item with the key that names
// it on the server (see waitingItems.ts).
export function planItemsToSend(add: WaitingPlanAdd): components["schemas"]["GroceryPlanItems"] {
  return { key: add.key, items: add.items.map((entry) => ({ key: planItemKey(add, entry), name: entry.name, amount: entry.amount, ...(entry.unit ? { unit: entry.unit } : {}), shares: entry.shares, checked: entry.checked, ...(entry.checked && entry.checkedAt ? { checkedAt: entry.checkedAt } : {}) })) };
}
