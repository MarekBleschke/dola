import type { QueryClient } from "@tanstack/react-query";
import { groceryListKey, type GroceryList, type GroceryRead } from "./groceryLists";
import { newWaitingItemId, storeWaitingList, storeWaitingPlanAdd, waitingChanges } from "./groceryOffline";
import { fetchPlanView, planViewKey, type PlanView } from "../plans/planData";
import { shownGroceryList } from "./shownGroceryList";
import { planAddItems } from "./waitingPlanAdd";
import type { ListId } from "./waitingChanges";

// The plan's view a plan add works from: a fresh one while the server answers,
// or else the device's saved copy (ADR 0006).
async function planViewToAdd(client: QueryClient, planId: number, offline: boolean): Promise<PlanView> {
  const saved = () => client.getQueryData<PlanView>(planViewKey(planId));
  const view = offline && saved() ? saved() : await client.fetchQuery({ queryKey: planViewKey(planId), queryFn: () => fetchPlanView(planId), staleTime: 0, retry: false }).catch(() => saved());
  if (!view) throw new Error("This plan isn't saved on this device. Adding it needs the server.");
  return view;
}

// Adds a plan to a grocery list on the device, online or not: a waiting plan add
// holding the items the device works out from the plan's view, which the list
// shows at once merged in and the server later gets exactly.
export async function addPlanToList(client: QueryClient, listId: ListId, planId: number, offline: boolean) {
  const view = await planViewToAdd(client, planId, offline);
  const read = client.getQueryData<GroceryRead<GroceryList>>(groceryListKey(listId));
  const shown = shownGroceryList(read?.data, waitingChanges()[listId] ?? []);
  const items = planAddItems(view, shown.items, newWaitingItemId);
  if (items.length === 0) throw new Error("This plan has no groceries to add.");
  storeWaitingPlanAdd(listId, view.plan.name, items);
}

// A new grocery list from a plan, made on the device, online or not: a list
// created on the device under the plan's name, with the plan added to it as a
// waiting plan add. It returns the new list's key.
export async function newListFromPlan(client: QueryClient, planId: number, offline: boolean) {
  const view = await planViewToAdd(client, planId, offline);
  const key = storeWaitingList(view.plan.name);
  const items = planAddItems(view, [], newWaitingItemId);
  if (items.length > 0) storeWaitingPlanAdd(key, view.plan.name, items);
  return key;
}
