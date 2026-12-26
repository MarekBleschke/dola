import { useSyncExternalStore } from "react";
import { noteRead, serverUnreachable } from "../offline/reachability";
import { checkPlanItem, type WaitingPlanAdd, type WaitingPlanItem } from "./waitingPlanAdd";
import type { BlockPlace } from "../ui/dropPlace";
import type { GroceryItem } from "./groceryViews";
import type { GroceryList } from "./groceryLists";
import { isWaitingItem, savedItemIds, withoutChangesNaming, withSavedItemIds } from "./waitingItems";
import { countChanges, earlierAddsKey, earlierChecksKey, isRefused, restoreEarlierChanges, withoutSent, type ItemFields, type WaitingAdd, type WaitingChange, type WaitingChanges, type ListId, type WaitingCheck, type WaitingCreate, type WaitingDelete, type WaitingEdit, type WaitingMove, type WaitingRemove, type WaitingRename, type WaitingUndo } from "./waitingChanges";

// savedAs holds the server's id of each list created on the device, by its list
// key, once the server has it, so the list's page under its key keeps working.
type State = { changes: WaitingChanges; unavailable: boolean; fetchedAt?: string; savedAs: Record<string, number> };
const changesStorageKey = "grocery-waiting-changes-v1";
const savedAsStorageKey = "grocery-list-ids-v1";
// The record without the entry for one grocery list.
function withoutList<T>(record: Record<ListId, T>, id: ListId): Record<ListId, T> {
  return Object.fromEntries(Object.entries(record).filter(([listId]) => listId !== String(id)));
}
function restoreSavedAs(): Record<string, number> {
  try {
    const stored: Record<string, unknown> = JSON.parse(localStorage.getItem(savedAsStorageKey) ?? "{}");
    return Object.fromEntries(Object.entries(stored).filter(([, id]) => typeof id === "number")) as Record<string, number>;
  } catch { return {}; }
}
// Waiting adds stored before they were shown as items have no item id; they
// get one on restore.
function restoreStoredChanges(): WaitingChanges {
  try {
    const stored: Record<string, unknown> = JSON.parse(localStorage.getItem(changesStorageKey) ?? "{}");
    return Object.fromEntries(Object.entries(stored).filter(([, changes]) => Array.isArray(changes)).map(([id, changes]) => [id, (changes as Partial<WaitingChange>[])
      .filter((change) => typeof change?.key === "string" && ["check", "add", "edit", "move", "remove", "undo", "plan", "rename", "delete", "create"].includes(change.kind ?? ""))
      .map((change) => change.kind === "add" && typeof change.itemId !== "number" ? { ...change, itemId: restoredItemId() } : change) as WaitingChange[]]));
  } catch { return {}; }
}
let restoredItems = 0;
const restoredItemId = () => -(++restoredItems);
// Waiting checks and waiting adds stored by earlier bundles join the sequence
// once, after any changes already in it, and their old keys are cleared.
function restoreWaitingChanges(): WaitingChanges {
  const changes = restoreStoredChanges();
  const earlierChecks = localStorage.getItem(earlierChecksKey);
  const earlierAdds = localStorage.getItem(earlierAddsKey);
  if (earlierChecks === null && earlierAdds === null) return changes;
  const earlier = restoreEarlierChanges(earlierChecks, earlierAdds, () => crypto.randomUUID(), restoredItemId);
  for (const [id, restored] of Object.entries(earlier)) changes[Number(id)] = [...(changes[Number(id)] ?? []), ...restored];
  try {
    localStorage.setItem(changesStorageKey, JSON.stringify(changes));
    localStorage.removeItem(earlierChecksKey);
    localStorage.removeItem(earlierAddsKey);
  } catch { /* The earlier keys stay and are restored again next time. */ }
  return changes;
}
let state: State = { changes: restoreWaitingChanges(), unavailable: false, savedAs: restoreSavedAs() };
const listeners = new Set<() => void>();
function update(next: State) {
  // Persist before publishing: a failed write must never look like a saved change.
  localStorage.setItem(changesStorageKey, JSON.stringify(next.changes));
  if (next.savedAs !== state.savedAs) localStorage.setItem(savedAsStorageKey, JSON.stringify(next.savedAs));
  state = next;
  listeners.forEach((listener) => listener());
}
export function useGroceryOffline() {
  return useSyncExternalStore((listener) => { listeners.add(listener); return () => listeners.delete(listener); }, () => state);
}
// The number of waiting changes on every grocery list, and of refused ones.
export function useWaitingCounts() {
  return countChanges(Object.values(useGroceryOffline().changes).flat());
}
const noChanges: WaitingChange[] = [];
// A grocery list's waiting changes, in the order they were made.
export function useWaitingChangesOf(id: ListId) {
  return useGroceryOffline().changes[id] ?? noChanges;
}
export function noteGroceryRead(response: Response, fetchedAt?: string) {
  const fromCache = noteRead(response);
  if (state.unavailable !== fromCache || state.fetchedAt !== fetchedAt) {
    state = { ...state, unavailable: fromCache, fetchedAt };
    listeners.forEach((listener) => listener());
  }
  return fromCache;
}
export function groceryUnavailable() {
  serverUnreachable();
  if (!state.unavailable) {
    state = { ...state, unavailable: true };
    listeners.forEach((listener) => listener());
  }
}
// Every grocery list's waiting changes, refused ones included.
export function waitingChanges() { return state.changes; }
function changeList(id: ListId, change: (changes: WaitingChange[]) => WaitingChange[]) {
  const changes = change(state.changes[id] ?? []);
  update({ ...state, changes: changes.length ? { ...state.changes, [id]: changes } : withoutList(state.changes, id) });
}
function changeWaiting(id: ListId, key: string, change: Partial<WaitingChange>) {
  changeList(id, (changes) => changes.map((waiting) => waiting.key === key ? { ...waiting, ...change } as WaitingChange : waiting));
}
// A check made now on the device: a checked one keeps the time it was made.
function checkMadeNow(checked: boolean) {
  return { checked, checkedAt: checked ? new Date().toISOString() : undefined };
}
function made() {
  return { key: crypto.randomUUID(), madeAt: new Date().toISOString() };
}
// Every change is written here first, so it survives a reload or a lost reply.
// A new check of an item replaces its earlier waiting check, which the server
// would overwrite anyway.
export function storeWaitingCheck(listId: ListId, itemId: number, checked: boolean) {
  const check: WaitingCheck = { kind: "check", ...made(), itemId, ...checkMadeNow(checked) };
  changeList(listId, (changes) => [...changes.filter((change) => change.kind !== "check" || change.itemId !== itemId || isRefused(change)), check]);
}
export function storeWaitingAdd(listId: ListId, text: string) {
  storeWaitingAdds(listId, [text]);
}
// Several adds at once, such as a list pasted offline: one waiting add per line, in order.
export function storeWaitingAdds(listId: ListId, texts: string[]) {
  const adds = texts.map((text): WaitingAdd => ({ kind: "add", ...made(), itemId: newWaitingItemId(), text, checked: false }));
  changeList(listId, (changes) => [...changes, ...adds]);
}
// A move in the Custom order: the moved items in the order they land, and where.
export function storeWaitingMove(listId: ListId, itemIds: number[], place: BlockPlace<number>) {
  const move: WaitingMove = { kind: "move", ...made(), itemIds, place };
  changeList(listId, (changes) => [...changes, move]);
}
// A removal made on the device. Its key names it for an Undo.
export function storeWaitingRemoval(listId: ListId, itemId: number) {
  const removal: WaitingRemove = { kind: "remove", ...made(), itemId };
  changeList(listId, (changes) => [...changes, removal]);
  return removal.key;
}
// The keys of waiting changes the device has started sending. The server may
// have such a change, even across a reload, so it is no longer withdrawn,
// retyped or forgotten in place: later changes wait as changes of their own,
// naming it by its key. The keys are stored before the request goes, and only
// those of changes still on the device are kept.
const sendingStorageKey = "grocery-sending-v1";
function restoreSending(): Set<string> {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(sendingStorageKey) ?? "[]");
    return new Set(Array.isArray(stored) ? stored.filter((key): key is string => typeof key === "string") : []);
  } catch { return new Set(); }
}
let sending = restoreSending();
export function noteSending(keys: string[]) {
  const kept = new Set(Object.values(state.changes).flat().map((change) => change.key));
  const next = new Set([...sending, ...keys].filter((key) => kept.has(key)));
  localStorage.setItem(sendingStorageKey, JSON.stringify([...next]));
  sending = next;
}
// The keys the device has started sending: no change that isn't is merged into
// them before sending (see sendingSteps).
export function sendingKeys(): ReadonlySet<string> { return sending; }
// Undo of a removal: while it still waits it is withdrawn, so the server never
// sees it. Once it may have reached the server, a waiting undo follows it,
// holding the item as the device showed it, and the server's undo restores it.
export function undoWaitingRemoval(listId: ListId, removal: string, item: GroceryItem) {
  const waiting = (state.changes[listId] ?? []).some((change) => change.key === removal && !isRefused(change));
  if (waiting && !sending.has(removal)) return withdrawWaitingChange(listId, removal);
  const undo: WaitingUndo = { kind: "undo", ...made(), removal, item };
  changeList(listId, (changes) => [...changes, undo]);
}
// An edit of a grocery item made on the device, holding only the fields changed.
export function storeWaitingEdit(listId: ListId, itemId: number, fields: ItemFields) {
  const edit: WaitingEdit = { kind: "edit", ...made(), itemId, ...fields };
  changeList(listId, (changes) => [...changes, edit]);
}
// A rename carries only the name, as typed.
export function storeWaitingRename(listId: ListId, name: string) {
  const rename: WaitingRename = { kind: "rename", ...made(), name };
  changeList(listId, (changes) => [...changes, rename]);
}
// A delete hides the list on the device at once and is sent after the list's
// earlier changes. A list created on the device and never sent is just
// forgotten, with every change behind it: the server never hears of it.
export function storeWaitingDelete(listId: ListId) {
  const creation = state.changes[listId]?.[0];
  if (creation?.kind === "create" && !sending.has(creation.key)) return discardWaitingChanges(listId);
  const deletion: WaitingDelete = { kind: "delete", ...made() };
  changeList(listId, (changes) => [...changes, deletion]);
}
// An empty grocery list created on the device, named by the list key it returns
// until the server's id is known.
export function storeWaitingList(name = "Groceries") {
  const creation: WaitingCreate = { kind: "create", ...made(), name };
  changeList(creation.key, () => [creation]);
  return creation.key;
}
// The server's id of a list created on the device, once a read has it.
export function useSavedAs(key: ListId): number | undefined {
  const { savedAs } = useGroceryOffline();
  return typeof key === "string" ? savedAs[key] : undefined;
}
// A check on a waiting add travels inside the add, so the item arrives checked.
export function checkWaitingAdd(listId: ListId, key: string, checked: boolean) {
  changeWaiting(listId, key, checkMadeNow(checked));
}
// A plan added on the device, as the items it worked out from its saved copy of
// the plan's view (see waitingPlanAdd.ts).
export function storeWaitingPlanAdd(listId: ListId, planName: string, items: WaitingPlanItem[]) {
  const add: WaitingPlanAdd = { kind: "plan", ...made(), planName, items };
  changeList(listId, (changes) => [...changes, add]);
}
// A recipe added on the device, in the same shape.
export function storeWaitingRecipeAdd(listId: ListId, recipeName: string, items: WaitingPlanItem[]) {
  const add: WaitingPlanAdd = { kind: "plan", ...made(), planName: "", recipeName, items };
  changeList(listId, (changes) => [...changes, add]);
}
// A check on an item a waiting plan add brought in travels inside that add.
export function checkWaitingPlanItem(listId: ListId, itemId: number, checked: boolean) {
  changeList(listId, (changes) => checkPlanItem(changes, itemId, checked, new Date().toISOString()));
}
// An edit of a grocery item, waiting items included. A waiting add not sent
// yet, or refused, takes its new text itself, so the server gets the add as
// last typed; a refused one is then sent again. Any other edit waits as one.
export function editWaitingItem(listId: ListId, itemId: number, fields: ItemFields) {
  const add = (state.changes[listId] ?? []).find((change): change is WaitingAdd => change.kind === "add" && change.itemId === itemId);
  if (add && fields.text !== undefined && (isRefused(add) || !sending.has(add.key))) {
    const retyped: WaitingAdd = { ...add, text: fields.text };
    delete retyped.refused;
    return changeList(listId, (changes) => changes.map((change) => change === add ? retyped : change));
  }
  storeWaitingEdit(listId, itemId, fields);
}
// Removing a grocery item, waiting items included. A waiting item whose add
// is not being sent yet is forgotten with every change naming it, so the server
// never hears of it; it has no Undo. Any other removal waits, and its key is
// returned for an Undo.
export function removeWaitingItem(listId: ListId, itemId: number): string | undefined {
  const changes = state.changes[listId] ?? [];
  const holders = changes.filter((change) => (change.kind === "add" && change.itemId === itemId) || (change.kind === "plan" && change.items.some((item) => item.id === itemId)));
  if (isWaitingItem(itemId) && holders.length > 0 && holders.every((change) => !sending.has(change.key) || isRefused(change))) {
    changeList(listId, (all) => withoutChangesNaming(all.flatMap((change): WaitingChange[] => {
      if (change.kind === "add" && change.itemId === itemId) return [];
      if (change.kind !== "plan" || !change.items.some((item) => item.id === itemId)) return [change];
      const items = change.items.filter((item) => item.id !== itemId);
      return items.length > 0 ? [{ ...change, items }] : [];
    }), itemId));
    return undefined;
  }
  return storeWaitingRemoval(listId, itemId);
}
// A check of a grocery item, waiting items included: a check on a waiting
// item travels inside the add that brings it in.
export function checkWaitingItem(listId: ListId, itemId: number, checked: boolean) {
  const add = (state.changes[listId] ?? []).find((change): change is WaitingAdd => change.kind === "add" && change.itemId === itemId);
  if (add) return checkWaitingAdd(listId, add.key, checked);
  if (isWaitingItem(itemId)) return checkWaitingPlanItem(listId, itemId, checked);
  storeWaitingCheck(listId, itemId, checked);
}
// A new id for an item a waiting plan add brings in: below zero, so it never
// names an item the server has, and below every id given before.
let lastWaitingItemId = 0;
export function newWaitingItemId() {
  const lowest = Math.min(0, ...Object.values(state.changes).flat().flatMap((change) => change.kind === "plan" ? change.items.map((item) => item.id) : change.kind === "add" ? [change.itemId] : []));
  lastWaitingItemId = Math.min(lowest, lastWaitingItemId, -Date.now()) - 1;
  return lastWaitingItemId;
}
// The server refused this waiting change (a 422). It stays on the device with the
// reason until it is dismissed, and is not sent again.
export function refuseWaitingChange(listId: ListId, key: string, reason: string) {
  changeWaiting(listId, key, { refused: reason });
}
// Withdraws a waiting change before the server has it, or dismisses a refused
// one: it is forgotten without sending anything. Without its creation a list
// made on the device can't be sent at all, so dismissing a refused creation
// forgets the list with every change behind it.
export function withdrawWaitingChange(listId: ListId, key: string) {
  if (state.changes[listId]?.[0]?.kind === "create" && state.changes[listId][0].key === key) return discardWaitingChanges(listId);
  changeList(listId, (changes) => changes.filter((change) => change.key !== key));
}
// Discards a grocery list's waiting changes, for a list that is gone.
export function discardWaitingChanges(id: ListId) {
  update({ ...state, changes: withoutList(state.changes, id) });
}
// Called once a fresh read has followed the successful writes of these changes.
// Changes made since, or changed since they were sent, stay to be sent. Those
// naming a waiting item whose add the read has name it by the id the server
// gave it from now on.
export function acknowledgeWaitingChanges(id: ListId, sent: WaitingChange[], read?: GroceryList) {
  if (sent.length === 0) return;
  const ids = savedItemIds(sent, read);
  const remaining = (changes: WaitingChange[]) => withSavedItemIds(withoutSent(changes, sent), ids);
  if (typeof id !== "string" || !read || !sent.some((change) => change.kind === "create")) {
    changeList(id, remaining);
    return;
  }
  // Confirm creation and publish the new address together with its queue.
  const changes = withoutList(state.changes, id);
  const merged = [...remaining(state.changes[id] ?? []), ...(changes[read.id] ?? [])];
  update({ ...state, changes: merged.length ? { ...changes, [read.id]: merged } : changes, savedAs: { ...state.savedAs, [id]: read.id } });
}
