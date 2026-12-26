import type { components } from "../api/schema";
import { customOrderItems, type GroceryItem } from "./groceryViews";
import { applyMove } from "./customOrder";
import { mergePlanAdd } from "./waitingPlanAdd";
import { countChanges, listIdOf, type ListId, type WaitingAdd, type WaitingChange, type WaitingChanges, type WaitingEdit } from "./waitingChanges";
import { savedItemIds, withSavedItemIds } from "./waitingItems";

type ServerList = components["schemas"]["GroceryList"];
type ServerSummary = components["schemas"]["GroceryListSummary"];

// The list as the device shows it: the server's list (or none yet) with the
// device's waiting changes applied in the order they were made. It is the one
// place that applies waiting changes; rows, the to-buy count, list text and the
// sync count all read from it.
export type ShownGroceryList = {
  // The server's name, or the last waiting rename as typed.
  name: string;
  // The list was deleted on the device and is hidden until the server deletes it.
  deleted: boolean;
  // The list was created on the device and the server has no copy of it yet.
  notSavedYet: boolean;
  // The server's items with waiting changes applied, waiting items included
  // (see waitingItems.ts).
  items: GroceryItem[];
  toBuy: number;
  itemCount: number;
  // The items with a change the server doesn't have yet, which carry a "not
  // saved" marker.
  notSaved: ReadonlySet<number>;
  // The items shown as typed, which are edited as their text: waiting adds,
  // and items whose waiting edit is a text.
  typed: ReadonlySet<number>;
  // Changes the server refused, with its reason, until each is dismissed. A
  // refused change shows nothing of itself: the list shows the server's value,
  // except that a refused add stays as typed and a list whose creation was
  // refused stays on the device. Refusals of a check, an add, an edit or a
  // removal show on the row of their item; the others, and those whose item is
  // no longer on the list, show on the list, saying what was refused.
  refusals: { key: string; itemId: number; reason: string }[];
  listRefusals: { key: string; what: string; reason: string }[];
  // The waiting adds the server refused, which the list's text leaves out.
  refusedAdds: ReadonlySet<number>;
  // This list's changes still waiting to be sent, and those the server refused.
  waiting: number;
  refused: number;
};

// The item with an edit's fields. A new amount scales the item's recipe shares,
// as the server will. The device never merges an edited item into another one:
// a rename that matches another item shows as two rows until the server has it.
// A text shows as typed, with no amount or unit, until the server has read it.
function edited(item: GroceryItem, edit: WaitingEdit): GroceryItem {
  const { amount, unit, ...rest } = item;
  if (edit.text !== undefined) return { ...rest, name: edit.text };
  const next: GroceryItem = { ...rest, name: edit.name ?? item.name };
  const nextAmount = edit.amount === undefined ? amount : edit.amount ?? undefined;
  if (nextAmount !== undefined) next.amount = nextAmount;
  const nextUnit = edit.unit === undefined ? unit : edit.unit.trim() || undefined;
  if (nextUnit !== undefined) next.unit = nextUnit;
  if (amount !== undefined && nextAmount !== undefined && nextAmount !== amount)
    next.shares = item.shares.map((share) => ({ ...share, amount: share.amount / amount * nextAmount }));
  return next;
}

// A waiting add as an item: as typed, at the top of the custom order, as the
// server puts it, and hand-added.
function addedItem(items: GroceryItem[], add: WaitingAdd): GroceryItem {
  return { id: add.itemId, name: add.text, position: Math.min(1, ...items.map((item) => item.position)) - 1, checked: add.checked,
    ...(add.checked && add.checkedAt ? { checkedAt: add.checkedAt } : {}), shares: [] };
}

export function shownGroceryList(server: ServerList | undefined, made: WaitingChange[]): ShownGroceryList {
  // A list read names the changes it already holds, so a change whose reply
  // has not reached the device yet is shown once, as saved, while it still
  // waits. A waiting item whose add the server has is the item the read shows
  // for its add key, and the changes naming it apply to that item.
  const applied = new Set(server?.appliedKeys ?? []);
  const changes = withSavedItemIds(made, savedItemIds(made.filter((change) => (change.kind === "add" || change.kind === "plan") && applied.has(change.key)), server));
  let items: GroceryItem[] = server?.items ?? [];
  let name = server?.name ?? "";
  let deleted = false;
  let notSavedYet = false;
  const notSaved = new Set<number>();
  const typed = new Set<number>();
  // Every refusal in the order its change was made; one naming an item sits
  // on that item's row if the list still shows it.
  const refused: { key: string; itemId?: number; what: string; reason: string }[] = [];
  const refusedAdds = new Set<number>();
  const nameOf = (itemId: number) => items.find((item) => item.id === itemId)?.name;
  for (const change of changes) {
    if (change.refused !== undefined) {
      const reason = change.refused;
      switch (change.kind) {
        // A refused add stays as typed, so that it can be retyped and sent again.
        case "add":
          items = [...items, addedItem(items, change)];
          typed.add(change.itemId);
          refusedAdds.add(change.itemId);
          refused.push({ key: change.key, itemId: change.itemId, what: `Adding ${change.text}`, reason });
          break;
        case "check": refused.push({ key: change.key, itemId: change.itemId, what: "A check", reason }); break;
        case "edit": refused.push({ key: change.key, itemId: change.itemId, what: "An edit", reason }); break;
        case "remove": refused.push({ key: change.key, itemId: change.itemId, what: "A removal", reason }); break;
        case "move": {
          const names = change.itemIds.flatMap((itemId) => nameOf(itemId) ?? []);
          refused.push({ key: change.key, what: names.length ? `Moving ${names.join(", ")}` : "A move", reason });
          break;
        }
        case "undo": refused.push({ key: change.key, what: `Undoing the removal of ${change.item.name}`, reason }); break;
        case "plan": refused.push({ key: change.key, what: change.recipeName === undefined ? `Adding the plan ${change.planName}` : `Adding the recipe ${change.recipeName}`, reason }); break;
        case "rename": refused.push({ key: change.key, what: `Renaming the list to ${change.name}`, reason }); break;
        case "delete": refused.push({ key: change.key, what: "Deleting the list", reason }); break;
        // The server has no copy of a list whose creation it refused: the list
        // stays on the device, with the changes made behind it, until dismissed.
        case "create":
          refused.push({ key: change.key, what: "Creating the list", reason });
          if (!server) { name = change.name; notSavedYet = true; }
          break;
      }
      continue;
    }
    switch (change.kind) {
      case "check":
        // A check for an item removed elsewhere is dropped by the server, and
        // shows nothing here.
        items = items.map((item) => item.id !== change.itemId ? item
          : { ...item, checked: change.checked, checkedAt: change.checked ? change.checkedAt ?? item.checkedAt : undefined });
        notSaved.add(change.itemId);
        break;
      case "add":
        if (applied.has(change.key)) break;
        items = [...items, addedItem(items, change)];
        typed.add(change.itemId);
        notSaved.add(change.itemId);
        break;
      case "edit":
        // An edit the server already holds is in the server's item.
        if (applied.has(change.key)) break;
        items = items.map((item) => item.id === change.itemId ? edited(item, change) : item);
        if (change.text !== undefined) typed.add(change.itemId);
        notSaved.add(change.itemId);
        break;
      case "plan": {
        // A plan add merges into the list as the server will merge it; once the
        // server has it, its items are in the server's list. Every row it
        // touches is not saved until then.
        if (applied.has(change.key)) break;
        const merged = mergePlanAdd(items, change);
        items = merged.items;
        for (const itemId of merged.touched) notSaved.add(itemId);
        break;
      }
      case "move": {
        // A move the server already holds shows in its list.
        if (applied.has(change.key)) break;
        const order = applyMove(customOrderItems(items).map((item) => item.id), change.itemIds, change.place);
        items = items.map((item) => ({ ...item, position: order.indexOf(item.id) }));
        for (const itemId of change.itemIds) notSaved.add(itemId);
        break;
      }
      case "remove":
        items = items.filter((item) => item.id !== change.itemId);
        break;
      case "undo":
        // The undo brings back the item as the device showed it, once: a read
        // that already holds the restored item shows that instead. A restored
        // item the server doesn't have back yet is not saved.
        if (!items.some((item) => item.id === change.item.id)) {
          items = [...items, change.item];
          notSaved.add(change.item.id);
        }
        break;
      case "rename":
        name = change.name;
        break;
      case "delete":
        deleted = true;
        break;
      case "create":
        // Once a read has the server's copy, its name is the server's.
        if (!server) { name = change.name; notSavedYet = true; }
        break;
    }
  }
  const shownIds = new Set(items.map((item) => item.id));
  const onRow = (refusal: (typeof refused)[number]): refusal is (typeof refused)[number] & { itemId: number } =>
    refusal.itemId !== undefined && shownIds.has(refusal.itemId);
  return {
    name,
    deleted,
    notSavedYet,
    items,
    notSaved,
    typed,
    refusals: refused.filter(onRow).map(({ key, itemId, reason }) => ({ key, itemId, reason })),
    listRefusals: refused.filter((refusal) => !onRow(refusal)).map(({ key, what, reason }) => ({ key, what, reason })),
    refusedAdds,
    toBuy: items.filter((item) => !item.checked).length,
    itemCount: items.length,
    ...countChanges(changes),
  };
}

// A grocery list in the list picker and on the main page. A list created on
// the device that the server doesn't have yet is named by its list key and
// marked not saved yet.
export type ShownGroceryListSummary = Omit<ServerSummary, "id"> & { id: ListId; notSavedYet?: boolean };

// The grocery lists as the device shows them, in the list picker and on the main
// page: the lists created on the device and not saved yet, newest first, then
// the server's summaries with waiting renames, without the lists deleted on the
// device. While creation waits for a confirming read, the list and its
// waiting changes are shown under its key even if a server summary exists.
export function shownGroceryLists(summaries: ServerSummary[], changes: WaitingChanges): ShownGroceryListSummary[] {
  const created = Object.entries(changes).flatMap(([id, waiting]): ShownGroceryListSummary[] => {
    const creation = waiting[0];
    if (creation?.kind !== "create") return [];
    const shown = shownGroceryList(undefined, waiting);
    if (shown.deleted) return [];
    return [{ id: listIdOf(id), name: shown.name, createdAt: creation.madeAt, version: creation.madeAt, itemsToBuy: shown.toBuy, itemCount: shown.itemCount, notSavedYet: true }];
  }).sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  return [...created, ...summaries.flatMap((summary) => {
    if (summary.key !== undefined && changes[summary.key]?.[0]?.kind === "create") return [];
    const waiting = changes[summary.id];
    if (!waiting?.length) return [summary];
    const shown = shownGroceryList({ ...summary, items: [], appliedKeys: [] }, waiting);
    return shown.deleted ? [] : [{ ...summary, name: shown.name }];
  })];
}
