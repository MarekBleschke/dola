import type { components } from "../api/schema";
import { planItemsToSend, type WaitingPlanAdd } from "./waitingPlanAdd";
import type { BlockPlace } from "../ui/dropPlace";
import { addKeysOf, itemRef } from "./waitingItems";

// A waiting change: a change to a grocery list made on the device and kept there
// until the server has it (see the meal prep glossary and ADR 0006). Every change has a key
// made on the device, which names it while it waits, and the time it was made.
// A change the server refused holds the server's reason: it is kept until
// dismissed, never sent again and no longer counts as waiting.
//
// A new kind of change adds a member here, a case where the list as the device
// shows it applies it (shownGroceryList.ts) and a case where it is sent
// (sendingSteps below).
type Made = { key: string; madeAt: string; refused?: string };
// A grocery check. A checked one keeps the time it was made on the device, which
// places the item in the cart; checks stored by earlier bundles have none.
export type WaitingCheck = Made & { kind: "check"; itemId: number; checked: boolean; checkedAt?: string };
// An item added with quick add, kept as typed and parsed by the server. Its key
// makes sending it again harmless, and names the item on the server. On the
// device it is a full item with an id made there, below zero (see
// waitingItems.ts). A check on it travels inside the add, so the item arrives
// checked.
export type WaitingAdd = Made & { kind: "add"; itemId: number; text: string; checked: boolean; checkedAt?: string };
// An edit of a grocery item's name, amount or unit, holding only the fields
// that were changed: an amount of null removes it, and an empty unit means none.
// An item shown as typed (a waiting add) is edited as its text instead, which
// the server reads as quick add reads it.
export type ItemFields = { name?: string; amount?: number | null; unit?: string; text?: string };
export type WaitingEdit = Made & { kind: "edit"; itemId: number } & ItemFields;
// A relative move: the moved items, in the order they land, and where they go.
// Every other item keeps its place, so items added elsewhere meanwhile stay put.
export type WaitingMove = Made & { kind: "move"; itemIds: number[]; place: BlockPlace<number> };
// A grocery item removed on the device. Undo while it waits withdraws it, so the
// server never sees it.
export type WaitingRemove = Made & { kind: "remove"; itemId: number };
// Undo of a removal the server may already have, naming the removal by its key.
// It holds the item as the device showed it, which shows until a read has it.
export type WaitingUndo = Made & { kind: "undo"; removal: string; item: components["schemas"]["GroceryItem"] };
// A plan added on the device, as the items it showed (see waitingPlanAdd.ts).
export type { WaitingPlanAdd };
// A rename of the list, carrying only the name, kept as typed. Its key makes
// sending it again harmless: the server applies it once.
export type WaitingRename = Made & { kind: "rename"; name: string };
// A delete of the list. The device hides the list at once; on reconnect it is
// deleted whatever was added to it elsewhere, and a list already gone counts
// as deleted (ADR 0006).
export type WaitingDelete = Made & { kind: "delete" };
// An empty grocery list created on the device. Its key is the list key, which
// names the list on the device and, once the server has created it, on the
// server too, wherever its id does. It comes first in the list's changes and is
// sent first; deleting the list before it was ever sent just forgets it.
export type WaitingCreate = Made & { kind: "create"; name: string };
export type WaitingChange = WaitingCheck | WaitingAdd | WaitingEdit | WaitingMove | WaitingRemove | WaitingUndo | WaitingPlanAdd | WaitingRename | WaitingDelete | WaitingCreate;
// A grocery list on the device: the server's id, or the list key the device made
// when it created the list, until the server's id is known.
export type ListId = number | string;
// Stored and object keys are strings: a list's id is one made of digits.
export const listIdOf = (stored: string): ListId => /^\d+$/.test(stored) ? Number(stored) : stored;
// Each grocery list's waiting changes, in the order they were made.
export type WaitingChanges = Record<ListId, WaitingChange[]>;

export const isRefused = (change: WaitingChange) => change.refused !== undefined;

// The number of a list's changes still waiting to be sent, and of refused ones.
export function countChanges(changes: WaitingChange[]) {
  const refused = changes.filter(isRefused).length;
  return { waiting: changes.length - refused, refused };
}

// One request that sends waiting changes, with the changes it carries.
// Repeated changes are merged here, just before sending, where the end result
// on the server is the same (see sendingSteps).
export type SendingStep =
  | { kind: "checks"; changes: WaitingCheck[]; checks: components["schemas"]["GroceryCheck"][] }
  | { kind: "add"; changes: [WaitingAdd]; add: components["schemas"]["GroceryAdd"] }
  | { kind: "edit"; changes: WaitingEdit[]; edit: components["schemas"]["GroceryItemChange"] }
  | { kind: "move"; changes: WaitingMove[]; move: components["schemas"]["GroceryMove"] }
  | { kind: "remove"; changes: [WaitingRemove]; item: components["schemas"]["GroceryItemRef"]; key: string }
  | { kind: "undo"; changes: [WaitingUndo]; undo: components["schemas"]["GroceryUndo"] }
  | { kind: "plan"; changes: [WaitingPlanAdd]; add: components["schemas"]["GroceryPlanItems"] }
  | { kind: "rename"; changes: WaitingRename[]; name: string; key: string }
  | { kind: "delete"; changes: [WaitingDelete]; key: string }
  | { kind: "create"; changes: [WaitingCreate]; create: { name: string; key: string } };

export const editFields = ({ name, amount, unit, text }: ItemFields): ItemFields =>
  ({ ...(name !== undefined ? { name } : {}), ...(amount !== undefined ? { amount } : {}), ...(unit !== undefined ? { unit } : {}), ...(text !== undefined ? { text } : {}) });
function itemChange(key: string, item: components["schemas"]["GroceryItemRef"], fields: ItemFields): components["schemas"]["GroceryItemChange"] {
  const { amount, ...rest } = editFields(fields);
  return { key, ...(item.addKey !== undefined ? { addKey: item.addKey } : { itemId: item.id }), ...rest, ...(amount === null ? { clearAmount: true } : amount !== undefined ? { amount } : {}) };
}
const sentCheck = (change: WaitingCheck) =>
  ({ id: change.itemId, checked: change.checked, ...(change.checked && change.checkedAt ? { checkedAt: change.checkedAt } : {}) });
// A waiting item is named by the key of the add that brought it in (see
// waitingItems.ts).
type Ref = (itemId: number) => components["schemas"]["GroceryItemRef"];
function sentMove(change: WaitingMove, ref: Ref): components["schemas"]["GroceryMove"] {
  const { place } = change;
  const after = typeof place === "object" ? ref(place.after) : undefined;
  return { key: change.key, items: change.itemIds.map(ref), ...(after ? { place: "after", ...(after.addKey !== undefined ? { afterAddKey: after.addKey } : { after: after.id }) } : { place: place as "top" | "bottom" }) };
}
// The item an edit or removal step names on the device.
const stepItem = (step: { changes: { itemId: number }[] }) => step.changes[0]?.itemId;
// A rename or a new unit may merge the item with another on the server, so
// nothing moves past it.
const mayMergeItems = (edit: ItemFields) => edit.name !== undefined || edit.unit !== undefined;
const sameIds = (a: readonly number[], b: readonly number[]) => a.length === b.length && a.every((id, index) => id === b[index]);

// Whether a later change may be sent before this step instead of after it,
// with the same end result. Checks and amount edits only touch their own item,
// and moves only the order, so they go past steps that touch neither. Adds,
// undos, renames and new units may bring together entries of other items, so
// nothing goes past them; nor does a move go past a removal, which could take
// its anchor.
function goesPast(step: SendingStep, change: WaitingChange): boolean {
  switch (change.kind) {
    case "check":
    case "edit": {
      const itemId = change.itemId;
      switch (step.kind) {
        case "checks": return !step.checks.some((check) => check.id === itemId);
        case "edit": return stepItem(step) !== itemId && !mayMergeItems(step.edit);
        case "move":
        case "rename": return true;
        case "remove": return stepItem(step) !== itemId;
        default: return false;
      }
    }
    case "move": return step.kind === "checks" || step.kind === "rename" || (step.kind === "edit" && !mayMergeItems(step.edit));
    // A rename of the list changes none of its items; the list must exist first.
    case "rename": return step.kind !== "delete" && step.kind !== "create";
    default: return false;
  }
}

// Folds a later change into this step if the step sent then gives the same end
// result as the step and the change sent one by one, and returns whether it did.
function absorbs(step: SendingStep, change: WaitingChange, ref: Ref): boolean {
  if (step.kind === "checks" && change.kind === "check") {
    step.changes.push(change);
    step.checks = [...step.checks.filter((earlier) => earlier.id !== change.itemId), sentCheck(change)];
    return true;
  }
  if (step.kind === "edit" && change.kind === "edit" && stepItem(step) === change.itemId) {
    step.changes.push(change);
    step.edit = itemChange(change.key, ref(change.itemId), Object.assign({}, ...step.changes.map(editFields)));
    return true;
  }
  // A move to the top or bottom lands in the same place whatever came before;
  // a move after an item lands differently if the server no longer has it, so
  // it only folds into the same move.
  if (step.kind === "move" && change.kind === "move" && sameIds(step.changes[0]?.itemIds ?? [], change.itemIds)) {
    const last = step.changes.at(-1)?.place;
    const same = typeof change.place === "object" ? typeof last === "object" && last.after === change.place.after : true;
    if (!same) return false;
    step.changes.push(change);
    step.move = sentMove(change, ref);
    return true;
  }
  if (step.kind === "rename" && change.kind === "rename") {
    step.changes.push(change);
    step.name = change.name;
    step.key = change.key;
    return true;
  }
  return false;
}

function stepOf(change: WaitingChange, ref: Ref): SendingStep {
  switch (change.kind) {
    case "check": return { kind: "checks", changes: [change], checks: [sentCheck(change)] };
    case "add": return { kind: "add", changes: [change], add: { text: change.text, key: change.key, checked: change.checked, ...(change.checked && change.checkedAt ? { checkedAt: change.checkedAt } : {}) } };
    case "edit": return { kind: "edit", changes: [change], edit: itemChange(change.key, ref(change.itemId), change) };
    case "move": return { kind: "move", changes: [change], move: sentMove(change, ref) };
    case "remove": return { kind: "remove", changes: [change], item: ref(change.itemId), key: change.key };
    case "undo": return { kind: "undo", changes: [change], undo: { removal: change.removal, key: change.key } };
    case "plan": return { kind: "plan", changes: [change], add: planItemsToSend(change) };
    case "rename": return { kind: "rename", changes: [change], name: change.name, key: change.key };
    case "delete": return { kind: "delete", changes: [change], key: change.key };
    case "create": return { kind: "create", changes: [change], create: { name: change.name, key: change.key } };
  }
}

// The requests that send a list's waiting changes. After a long time offline a
// list may hold hundreds of changes, so repeated ones are merged where the end
// result on the server is the same: checks go in one check write, holding each
// item's last check; edits of one item go as one edit holding every field
// changed, each at its last value, under the last edit's key; and moves of the
// same items to the top or bottom go as the last one; renames of the list go
// as the last one. A change folds into an
// earlier request only past requests it doesn't interact with (see goesPast);
// a rename or new unit folds only into edits of its item right before it.
// Changes made while a send is in flight are never in that send: each round of
// sending takes the changes waiting when it starts. An edit this page has
// already started sending may be on the server, and sent again with a later
// edit's key it would apply its fields a second time, over changes made
// elsewhere meanwhile, so it never merges with an edit that wasn't being sent.
// (Checks carry no key and win anyway, and a later move to the top or bottom
// overrides an earlier one.) Refused changes are left out: they are never sent
// again. A removal still waiting is withdrawn by its Undo before anything is
// sent. A waiting item is named by the key of the add that brought it in. A
// list whose creation the server refused has nothing to send: the server has
// no list to send its changes to.
// When replay rebuilds its plan, only its eligible keys can be sent. The whole
// list still provides the add keys for references to waiting items.
export function sendingSteps(changes: WaitingChange[], sending: ReadonlySet<string> = new Set(), eligible?: ReadonlySet<string>): SendingStep[] {
  if (changes[0]?.kind === "create" && isRefused(changes[0])) return [];
  const steps: SendingStep[] = [];
  const keys = addKeysOf(changes);
  const ref = (itemId: number) => itemRef(keys, itemId);
  for (const change of changes) {
    if (isRefused(change) || (eligible && !eligible.has(change.key))) continue;
    const isSending = sending.has(change.key);
    const sameSending = (step: SendingStep) => change.kind !== "edit" || step.changes.every((earlier) => sending.has(earlier.key) === isSending);
    let folded = false;
    for (const step of [...steps].reverse()) {
      if (sameSending(step) && absorbs(step, change, ref)) { folded = true; break; }
      if (change.kind === "edit" && mayMergeItems(change)) break;
      if (!goesPast(step, change)) break;
    }
    if (!folded) steps.push(stepOf(change, ref));
  }
  return steps;
}

// The list's waiting changes once the server has these sent ones. A change that
// was changed after it was sent (a waiting add checked meanwhile, say) carries
// something the server may not have, so it stays to be sent again; sending a
// change twice is harmless.
export function withoutSent(changes: WaitingChange[], sent: WaitingChange[]): WaitingChange[] {
  const carried = new Map(sent.map((change) => [change.key, JSON.stringify(change)]));
  return changes.filter((change) => carried.get(change.key) !== JSON.stringify(change));
}

// Devices in the field hold waiting checks and waiting adds stored by earlier
// bundles under these keys: checks per list (earlier still with a base version
// and a change time, which are no longer needed), and adds per list. They were
// sent adds first, oldest first, then checks, so they are restored in that order.
export const earlierChecksKey = "grocery-check-queues-v1";
export const earlierAddsKey = "grocery-waiting-adds-v1";
type EarlierCheck = { id?: unknown; checked?: unknown; checkedAt?: unknown };
type EarlierAdd = { key?: unknown; text?: unknown; madeAt?: unknown; checked?: unknown; checkedAt?: unknown; refused?: unknown };
export function restoreEarlierChanges(checksJSON: string | null, addsJSON: string | null, makeKey: () => string, makeItemId: () => number): WaitingChanges {
  const restored: WaitingChanges = {};
  const parse = (json: string | null): Record<string, unknown> => {
    try { const parsed: unknown = JSON.parse(json ?? "{}"); return parsed && typeof parsed === "object" ? parsed as Record<string, unknown> : {}; } catch { return {}; }
  };
  for (const [id, adds] of Object.entries(parse(addsJSON))) {
    if (!Array.isArray(adds)) continue;
    const valid = (adds as EarlierAdd[]).filter((add) => typeof add?.key === "string" && typeof add.text === "string" && typeof add.madeAt === "string");
    restored[Number(id)] = valid.sort((a, b) => String(a.madeAt).localeCompare(String(b.madeAt))).map((add) => ({
      kind: "add", key: String(add.key), itemId: makeItemId(), text: String(add.text), madeAt: String(add.madeAt), checked: add.checked === true,
      ...(typeof add.checkedAt === "string" ? { checkedAt: add.checkedAt } : {}), ...(typeof add.refused === "string" ? { refused: add.refused } : {}),
    }));
  }
  for (const [id, waiting] of Object.entries(parse(checksJSON))) {
    const checks = (waiting as { checks?: unknown } | null)?.checks;
    if (!Array.isArray(checks)) continue;
    const valid = (checks as EarlierCheck[]).filter((check) => typeof check?.id === "number" && typeof check.checked === "boolean");
    restored[Number(id)] = [...(restored[Number(id)] ?? []), ...valid.map((check): WaitingCheck => ({
      kind: "check", key: makeKey(), madeAt: typeof check.checkedAt === "string" ? check.checkedAt : new Date().toISOString(), itemId: Number(check.id), checked: check.checked === true,
      ...(typeof check.checkedAt === "string" ? { checkedAt: check.checkedAt } : {}),
    }))];
  }
  return Object.fromEntries(Object.entries(restored).filter(([, changes]) => changes.length > 0));
}
