import type { components } from "../api/schema";
import type { WaitingPlanAdd, WaitingPlanItem } from "./waitingPlanAdd";
import type { WaitingChange } from "./waitingChanges";

// Waiting items: grocery items the server doesn't have yet, which the device
// shows as full items with ids made on the device, below zero. They are waiting
// adds (from quick add or a paste) and the items a waiting plan add brought
// in. Changes made to one name it by that id. The server names it by the key of
// the add that brought it in, so a change sent after the add names the item by
// that key; once a read shows the item the key went into, the id the server
// gave it takes over.

type ItemRef = components["schemas"]["GroceryItemRef"];

// Whether an item id is one the device made for a waiting item.
export const isWaitingItem = (itemId: number) => itemId < 0;

// The key a plan add's item is sent with, which names it on the server.
export const planItemKey = (add: Pick<WaitingPlanAdd, "key">, item: Pick<WaitingPlanItem, "id">) => `${add.key}:${item.id}`;

// The add key behind each waiting item among a list's changes. An item that
// several waiting plan adds hold is named by the first one's key.
export function addKeysOf(changes: readonly WaitingChange[]): Map<number, string> {
  const keys = new Map<number, string>();
  for (const change of changes) {
    if (change.kind === "add") keys.set(change.itemId, change.key);
    if (change.kind === "plan") for (const item of change.items) if (!keys.has(item.id)) keys.set(item.id, planItemKey(change, item));
  }
  return keys;
}

// How the server names an item: a waiting item by its add key, any other by
// its id. A waiting item with no add left keeps its id, which names nothing on
// the server, so the change is skipped there as for an item removed elsewhere.
export function itemRef(keys: ReadonlyMap<number, string>, itemId: number): ItemRef {
  const addKey = isWaitingItem(itemId) ? keys.get(itemId) : undefined;
  return addKey !== undefined ? { addKey } : { id: itemId };
}

// The ids the server gave the waiting items whose adds it has, read from the
// add keys behind each item of a list read.
export function savedItemIds(changes: readonly WaitingChange[], server: { items: { id: number; addKeys?: string[] }[] } | undefined): Map<number, number> {
  const ids = new Map<number, number>();
  if (!server) return ids;
  const byKey = new Map(server.items.flatMap((item) => (item.addKeys ?? []).map((key) => [key, item.id] as const)));
  for (const [itemId, key] of addKeysOf(changes)) {
    const id = byKey.get(key);
    if (id !== undefined) ids.set(itemId, id);
  }
  return ids;
}

// The changes with waiting items named by the ids the server gave them. The
// adds themselves, and plan adds, keep the ids they were made with.
export function withSavedItemIds(changes: WaitingChange[], ids: ReadonlyMap<number, number>): WaitingChange[] {
  if (ids.size === 0) return changes;
  const id = (itemId: number) => ids.get(itemId) ?? itemId;
  return changes.map((change): WaitingChange => {
    switch (change.kind) {
      case "check": case "edit": case "remove":
        return ids.has(change.itemId) ? { ...change, itemId: id(change.itemId) } : change;
      case "move": {
        const { place } = change;
        return { ...change, itemIds: change.itemIds.map(id), place: typeof place === "object" ? { after: id(place.after) } : place };
      }
      case "undo":
        return ids.has(change.item.id) ? { ...change, item: { ...change.item, id: id(change.item.id) } } : change;
      default:
        return change;
    }
  });
}

// The changes without any naming this waiting item, for an item forgotten
// before its add was sent: a move keeps its other items, or goes with none.
export function withoutChangesNaming(changes: WaitingChange[], itemId: number): WaitingChange[] {
  return changes.flatMap((change): WaitingChange[] => {
    if ((change.kind === "check" || change.kind === "edit" || change.kind === "remove") && change.itemId === itemId) return [];
    if (change.kind === "move" && change.itemIds.includes(itemId)) {
      const itemIds = change.itemIds.filter((other) => other !== itemId);
      return itemIds.length > 0 ? [{ ...change, itemIds }] : [];
    }
    return [change];
  });
}
