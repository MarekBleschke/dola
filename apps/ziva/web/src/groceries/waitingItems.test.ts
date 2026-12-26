// @vitest-environment jsdom
import { beforeEach, expect, test } from "vitest";
import { shownGroceryList } from "./shownGroceryList";
import { sendingSteps, type WaitingChange } from "./waitingChanges";
import type { GroceryList } from "./groceryLists";
import { buildGroceryView, customOrderItems, type GroceryViewMode } from "./groceryViews";
import { acknowledgeWaitingChanges, discardWaitingChanges, editWaitingItem, noteSending, removeWaitingItem, storeWaitingAdd, storeWaitingMove, waitingChanges } from "./groceryOffline";

// Items not saved yet (waiting adds, and items a waiting plan add brought in)
// are full grocery items on the device, with ids below zero.
const item = (id: number, name: string, extra: Partial<GroceryList["items"][number]> = {}) =>
  ({ id, name, position: id, checked: false, shares: [], ...extra });
const list = (items: GroceryList["items"], appliedKeys: string[] = []): GroceryList =>
  ({ id: 7, name: "Sunday shop", createdAt: "2026-11-14T08:00:00Z", version: "2026-11-14T08:00:00Z", appliedKeys, items });
const add = (key: string, itemId: number, text: string, extra: { checked?: boolean; refused?: string } = {}): WaitingChange =>
  ({ kind: "add", key, madeAt: "2026-11-14T09:00:00Z", itemId, text, checked: extra.checked ?? false, ...extra });
const soup = [{ recipeName: "Soup", planName: "Week", amount: 2 }];
const shop = () => list([item(1, "carrots", { amount: 2, shares: soup }), item(2, "Bread")]);
const shownRows = (changes: WaitingChange[], mode: GroceryViewMode, server = shop()) =>
  buildGroceryView(shownGroceryList(server, changes).items, mode).map((group) => [group.title, group.rows.map((row) => row.item.name)]);

test("waiting adds sit among the items: at the top of Custom order, newest first, by typed text in A–Z, and with the hand-added items in By recipe", () => {
  const changes = [add("a", -1, "apples"), add("b", -2, "250ml milk")];
  expect(shownRows(changes, "custom")).toEqual([[undefined, ["250ml milk", "apples", "carrots", "Bread"]]]);
  expect(shownRows(changes, "az")).toEqual([[undefined, ["250ml milk", "apples", "Bread", "carrots"]]]);
  expect(shownRows(changes, "recipe")).toEqual([["Added by hand", ["250ml milk", "apples", "Bread"]], ["Soup", ["carrots"]]]);
});

test("a waiting add is not saved, shows as typed, and counts towards the items to buy", () => {
  const shown = shownGroceryList(shop(), [add("a", -1, "apples"), add("b", -2, "tea", { checked: true })]);
  expect([...shown.notSaved]).toEqual([-1, -2]);
  expect([...shown.typed]).toEqual([-1, -2]);
  expect([shown.toBuy, shown.itemCount, shown.waiting]).toEqual([3, 4, 2]);
});

test("a refused add stays on the list with the server's reason until dismissed", () => {
  const shown = shownGroceryList(shop(), [add("a", -1, "0 eggs", { refused: "Use an amount greater than zero." })]);
  expect(shown.items.map((entry) => entry.name)).toContain("0 eggs");
  expect(shown.refusals).toEqual([{ key: "a", itemId: -1, reason: "Use an amount greater than zero." }]);
  expect([shown.waiting, shown.refused]).toEqual([0, 1]);
});

test("once the server has an add, the item it became takes the changes that name the waiting item", () => {
  const changes: WaitingChange[] = [add("a", -1, "apples"), { kind: "edit", key: "e", madeAt: "2026-11-14T09:01:00Z", itemId: -1, text: "green apples" }];
  const server = list([item(1, "carrots"), item(3, "apples", { position: -1, addKeys: ["a"] })], ["a"]);
  const shown = shownGroceryList(server, changes);
  expect(shown.items.map((entry) => [entry.id, entry.name])).toEqual([[1, "carrots"], [3, "green apples"]]);
  expect([...shown.notSaved]).toEqual([3]);
});

test("moves involving waiting adds: a waiting add moved among saved items, and a saved item moved after a waiting add", () => {
  const changes: WaitingChange[] = [
    add("a", -1, "apples"),
    { kind: "move", key: "m1", madeAt: "2026-11-14T09:01:00Z", itemIds: [-1], place: { after: 1 } },
    { kind: "move", key: "m2", madeAt: "2026-11-14T09:02:00Z", itemIds: [2], place: { after: -1 } },
  ];
  expect(customOrderItems(shownGroceryList(shop(), changes).items).map((entry) => entry.name)).toEqual(["carrots", "apples", "Bread"]);
  // The server names the waiting add by its add key, as moved item and as anchor.
  expect(sendingSteps(changes).map((step) => step.kind === "move" ? step.move : step.kind)).toEqual([
    "add",
    { key: "m1", items: [{ addKey: "a" }], place: "after", after: 1 },
    { key: "m2", items: [{ id: 2 }], place: "after", afterAddKey: "a" },
  ]);
});

test("an edit or removal of a waiting item after its add was sent names it by its add key, and an item a plan add brought in by its own key", () => {
  const plan: WaitingChange = { kind: "plan", key: "p", madeAt: "2026-11-14T09:00:00Z", planName: "Week", items: [{ id: -5, name: "leeks", amount: 2, shares: soup, checked: false }] };
  const steps = sendingSteps([
    add("a", -1, "apples"),
    plan,
    { kind: "edit", key: "e1", madeAt: "2026-11-14T09:01:00Z", itemId: -1, text: "green apples" },
    { kind: "edit", key: "e2", madeAt: "2026-11-14T09:02:00Z", itemId: -5, amount: 3 },
    { kind: "remove", key: "r", madeAt: "2026-11-14T09:03:00Z", itemId: -5 },
  ]);
  expect(steps.map((step) => step.kind === "edit" ? step.edit : step.kind === "remove" ? step.item : step.kind === "plan" ? step.add.items.map((entry) => entry.key) : step.kind)).toEqual([
    "add", ["p:-5"], { key: "e1", addKey: "a", text: "green apples" }, { key: "e2", addKey: "p:-5", amount: 3 }, { addKey: "p:-5" },
  ]);
});

const server = list([item(1, "carrots")]);
const names = () => shownGroceryList(server, waitingChanges()[7] ?? []).items.map((entry) => entry.name).sort();
const waitingAddOf = () => (waitingChanges()[7] ?? []).find((change) => change.kind === "add");
beforeEach(() => discardWaitingChanges(7));

test("editing a waiting add's text before it's sent changes the add itself", () => {
  storeWaitingAdd(7, "aples");
  const added = waitingAddOf();
  if (added?.kind !== "add") throw new Error("no add");
  editWaitingItem(7, added.itemId, { text: "apples" });
  expect(waitingChanges()[7]?.map((change) => change.kind === "add" ? [change.kind, change.key, change.text] : change.kind)).toEqual([["add", added.key, "apples"]]);
  expect(names()).toEqual(["apples", "carrots"]);
});

test("editing a waiting add once it is being sent waits as an edit naming it", () => {
  storeWaitingAdd(7, "aples");
  const added = waitingAddOf();
  if (added?.kind !== "add") throw new Error("no add");
  noteSending([added.key]);
  editWaitingItem(7, added.itemId, { text: "apples" });
  expect(waitingChanges()[7]?.map((change) => change.kind)).toEqual(["add", "edit"]);
  expect(names()).toEqual(["apples", "carrots"]);
});

test("removing a waiting add before it's sent forgets it and every change naming it", () => {
  storeWaitingAdd(7, "apples");
  const added = waitingAddOf();
  if (added?.kind !== "add") throw new Error("no add");
  storeWaitingMove(7, [added.itemId, 1], "bottom");
  removeWaitingItem(7, added.itemId);
  expect(waitingChanges()[7]?.map((change) => change.kind === "move" ? change.itemIds : change.kind)).toEqual([[1]]);
  expect(names()).toEqual(["carrots"]);
});

test("once the server has an add, changes still waiting name the item by its id", () => {
  storeWaitingAdd(7, "apples");
  const added = waitingAddOf();
  if (added?.kind !== "add") throw new Error("no add");
  const sent = [...waitingChanges()[7] ?? []];
  storeWaitingMove(7, [1], { after: added.itemId });
  acknowledgeWaitingChanges(7, sent, list([item(1, "carrots"), item(4, "apples", { addKeys: [added.key] })], [added.key]));
  expect(waitingChanges()[7]).toMatchObject([{ kind: "move", itemIds: [1], place: { after: 4 } }]);
});
