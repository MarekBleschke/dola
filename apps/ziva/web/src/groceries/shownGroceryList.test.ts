import { expect, test } from "vitest";
import { shownGroceryList, shownGroceryLists } from "./shownGroceryList";
import type { WaitingChange } from "./waitingChanges";
import type { GroceryList } from "./groceryLists";
import type { BlockPlace } from "../ui/dropPlace";
import { customOrderItems } from "./groceryViews";

const item = (id: number, name: string, extra: { checked?: boolean; checkedAt?: string } = {}) =>
  ({ id, name, position: id, checked: extra.checked ?? false, shares: [], ...extra });
const list = (items: GroceryList["items"], appliedKeys: string[] = []): GroceryList =>
  ({ id: 7, name: "Sunday shop", createdAt: "2026-11-14T08:00:00Z", version: "2026-11-14T08:00:00Z", appliedKeys, items });
let made = 0;
const check = (itemId: number, checked: boolean, extra: { checkedAt?: string; refused?: string } = {}): WaitingChange =>
  ({ kind: "check", key: `check-${++made}`, madeAt: "2026-11-14T09:00:00Z", itemId, checked, ...extra });
let addedItems = 0;
const add = (key: string, text: string, extra: { checked?: boolean; checkedAt?: string; refused?: string } = {}): WaitingChange =>
  ({ kind: "add", key, madeAt: "2026-11-14T09:00:00Z", itemId: -(++addedItems), text, checked: extra.checked ?? false, ...extra });
const move = (itemIds: number[], place: BlockPlace<number>, extra: { key?: string; refused?: string } = {}): WaitingChange =>
  ({ kind: "move", key: extra.key ?? `move-${++made}`, madeAt: "2026-11-14T09:00:00Z", itemIds, place, ...(extra.refused ? { refused: extra.refused } : {}) });
const order = (shown: ReturnType<typeof shownGroceryList>) => customOrderItems(shown.items).map((entry) => entry.name).join(" ");
const shop = () => list([item(1, "A"), item(2, "B"), item(3, "C"), item(4, "D"), item(5, "E")]);
const states = (shown: ReturnType<typeof shownGroceryList>) => shown.items.map((entry) => [entry.name, entry.checked, entry.checkedAt]);

test("with no waiting changes the device shows the server's list, and everything is saved", () => {
  const shown = shownGroceryList(list([item(1, "Apples"), item(2, "Bread", { checked: true, checkedAt: "2026-11-14T08:30:00Z" })]), []);
  expect(shown.name).toBe("Sunday shop");
  expect(states(shown)).toEqual([["Apples", false, undefined], ["Bread", true, "2026-11-14T08:30:00Z"]]);
  expect([shown.toBuy, shown.itemCount, shown.waiting, shown.refused]).toEqual([1, 2, 0, 0]);
});

test("a waiting check puts the item in the cart by when it was made on the device, and an uncheck takes it out", () => {
  const shown = shownGroceryList(list([item(1, "Apples"), item(2, "Bread", { checked: true, checkedAt: "2026-11-14T08:30:00Z" })]), [
    check(1, true, { checkedAt: "2026-11-14T09:05:00Z" }),
    check(2, false),
  ]);
  expect(states(shown)).toEqual([["Apples", true, "2026-11-14T09:05:00Z"], ["Bread", false, undefined]]);
  expect([shown.toBuy, shown.waiting]).toEqual([1, 2]);
});

test("a waiting check stored without a time, as earlier bundles did, keeps the server's time", () => {
  const shown = shownGroceryList(list([item(1, "Apples", { checked: true, checkedAt: "2026-11-14T08:30:00Z" })]), [check(1, true)]);
  expect(states(shown)).toEqual([["Apples", true, "2026-11-14T08:30:00Z"]]);
});

test("a waiting check for an item removed elsewhere shows nothing but still waits", () => {
  const shown = shownGroceryList(list([item(1, "Apples")]), [check(9, true, { checkedAt: "2026-11-14T09:05:00Z" })]);
  expect(states(shown)).toEqual([["Apples", false, undefined]]);
  expect(shown.waiting).toBe(1);
});

test("waiting checks apply in the order they were made", () => {
  const shown = shownGroceryList(list([item(1, "Apples")]), [check(1, true, { checkedAt: "2026-11-14T09:05:00Z" }), check(1, false)]);
  expect(states(shown)).toEqual([["Apples", false, undefined]]);
});

test("waiting adds show as typed in the order they were made and count towards the items to buy", () => {
  const shown = shownGroceryList(list([item(1, "Apples")]), [add("a", "250ml milk"), check(1, true, { checkedAt: "2026-11-14T09:05:00Z" }), add("b", "2 lemons")]);
  expect(shown.items.filter((entry) => entry.id < 0).map((entry) => [entry.name, entry.checked])).toEqual([["250ml milk", false], ["2 lemons", false]]);
  expect([shown.toBuy, shown.itemCount, shown.waiting]).toEqual([2, 3, 3]);
});

test("a checked waiting add is in the cart with the time it was checked", () => {
  const shown = shownGroceryList(list([item(1, "Apples")]), [add("a", "tea", { checked: true, checkedAt: "2026-11-14T09:05:00Z" })]);
  expect(shown.items.filter((entry) => entry.id < 0).map((entry) => [entry.name, entry.checked, entry.checkedAt])).toEqual([["tea", true, "2026-11-14T09:05:00Z"]]);
  expect([shown.toBuy, shown.itemCount]).toEqual([1, 2]);
});

test("a waiting add the server already has is shown once, as saved, while it still waits", () => {
  const shown = shownGroceryList(list([item(1, "lemons")], ["a"]), [add("a", "2 lemons")]);
  expect(shown.items.map((entry) => entry.name)).toEqual(["lemons"]);
  expect([shown.toBuy, shown.itemCount, shown.waiting]).toEqual([1, 1, 1]);
});

test("a refused add stays shown with the server's reason, and counts as refused rather than waiting", () => {
  const shown = shownGroceryList(list([]), [add("a", "0 eggs", { refused: "Use an amount greater than zero." }), add("b", "Bread")]);
  expect(shown.items.map((entry) => entry.name)).toEqual(["0 eggs", "Bread"]);
  expect(shown.refusals.map((refusal) => refusal.reason)).toEqual(["Use an amount greater than zero."]);
  expect([shown.waiting, shown.refused]).toEqual([1, 1]);
});

test("a refused check is not applied, so the item shows the server's value", () => {
  const shown = shownGroceryList(list([item(1, "Apples")]), [check(1, true, { checkedAt: "2026-11-14T09:05:00Z", refused: "No." })]);
  expect(states(shown)).toEqual([["Apples", false, undefined]]);
  expect([shown.waiting, shown.refused]).toEqual([0, 1]);
});

const rename = (name: string, extra: { refused?: string } = {}): WaitingChange =>
  ({ kind: "rename", key: `rename-${++made}`, madeAt: "2026-11-14T09:00:00Z", name, ...extra });
const deletion = (): WaitingChange => ({ kind: "delete", key: `delete-${++made}`, madeAt: "2026-11-14T09:00:00Z" });

test("a waiting rename shows as typed, the last one made winning, and waits", () => {
  const shown = shownGroceryList(list([item(1, "Apples")]), [rename("Trip"), rename("Road trip ")]);
  expect(shown.name).toBe("Road trip ");
  expect(shown.waiting).toBe(2);
});

test("a refused rename leaves the server's name", () => {
  const shown = shownGroceryList(list([]), [rename("Trip", { refused: "A grocery list needs a name." })]);
  expect(shown.name).toBe("Sunday shop");
});

test("a list with a waiting delete is shown as deleted", () => {
  expect(shownGroceryList(list([item(1, "Apples")]), []).deleted).toBe(false);
  expect(shownGroceryList(list([item(1, "Apples")]), [check(1, true), deletion()]).deleted).toBe(true);
});

const summary = (id: number, name: string) => ({ id, name, createdAt: "2026-11-14T08:00:00Z", version: "2026-11-14T08:00:00Z", itemsToBuy: 1, itemCount: 2 });

test("the lists as the device shows them carry waiting renames and leave out lists deleted on the device", () => {
  const shown = shownGroceryLists([summary(7, "Sunday shop"), summary(8, "Market"), summary(9, "Party")], { 7: [rename("Trip")], 8: [deletion()], 9: [rename("Big party", { refused: "No." })] });
  expect(shown.map((entry) => [entry.id, entry.name])).toEqual([[7, "Trip"], [9, "Party"]]);
});

const remove = (key: string, itemId: number): WaitingChange => ({ kind: "remove", key, madeAt: "2026-11-14T09:00:00Z", itemId });
const undo = (key: string, removal: string, removed: ReturnType<typeof item>): WaitingChange =>
  ({ kind: "undo", key, madeAt: "2026-11-14T09:01:00Z", removal, item: removed });

test("a waiting removal takes the item off the list at once and counts as waiting", () => {
  const shown = shownGroceryList(list([item(1, "Apples"), item(2, "Bread")]), [remove("r", 1)]);
  expect(states(shown)).toEqual([["Bread", false, undefined]]);
  expect([shown.toBuy, shown.itemCount, shown.waiting]).toEqual([1, 1, 1]);
});

test("a removal of an item already removed elsewhere shows nothing more", () => {
  const shown = shownGroceryList(list([item(2, "Bread")]), [remove("r", 1)]);
  expect(states(shown)).toEqual([["Bread", false, undefined]]);
});

test("Undo of a removal already sent brings the item back as it was, until the server has the undo", () => {
  const apples = item(1, "Apples", { checked: true, checkedAt: "2026-11-14T08:30:00Z" });
  // The server already has the removal; the undo still waits.
  const shown = shownGroceryList(list([item(2, "Bread")]), [undo("u", "r", apples)]);
  expect(shown.items.map((entry) => [entry.id, entry.name, entry.position, entry.checked])).toEqual([[2, "Bread", 2, false], [1, "Apples", 1, true]]);
  expect([shown.toBuy, shown.itemCount, shown.waiting]).toEqual([1, 2, 1]);
  expect([...shown.notSaved]).toEqual([1]);
  // Once a read holds the restored item, it is shown once.
  const saved = shownGroceryList(list([apples, item(2, "Bread")]), [undo("u", "r", apples)]);
  expect(saved.items.map((entry) => entry.name)).toEqual(["Apples", "Bread"]);
  expect(saved.notSaved.size).toBe(0);
});

test("a removal being sent and then undone shows the item", () => {
  const apples = item(1, "Apples");
  const shown = shownGroceryList(list([apples, item(2, "Bread")]), [remove("r", 1), undo("u", "r", apples)]);
  expect(shown.items.map((entry) => entry.name).sort()).toEqual(["Apples", "Bread"]);
  expect(shown.waiting).toBe(2);
});

test("a refused undo leaves the item removed", () => {
  const shown = shownGroceryList(list([item(2, "Bread")]), [{ ...undo("u", "r", item(1, "Apples")), refused: "This removal can no longer be undone." }]);
  expect(states(shown)).toEqual([["Bread", false, undefined]]);
  expect([shown.waiting, shown.refused]).toEqual([0, 1]);
});

test("with no server copy the device shows its waiting adds alone", () => {
  const shown = shownGroceryList(undefined, [add("a", "eggs")]);
  expect(shown.items.map((entry) => entry.name)).toEqual(["eggs"]);
  expect([shown.toBuy, shown.itemCount]).toEqual([1, 1]);
});

const creation = (key: string, name: string): WaitingChange => ({ kind: "create", key, madeAt: "2026-11-14T10:00:00Z", name });

test("a list created on the device, with no server copy, shows its name and every change made behind it, all waiting", () => {
  const shown = shownGroceryList(undefined, [creation("list-1", "Trip"), add("a", "eggs"), add("b", "milk", { checked: true, checkedAt: "2026-11-14T10:05:00Z" }), rename("Road trip")]);
  expect(shown.name).toBe("Road trip");
  expect(shown.notSavedYet).toBe(true);
  expect(shown.deleted).toBe(false);
  expect(shown.items.map((entry) => [entry.name, entry.checked])).toEqual([["eggs", false], ["milk", true]]);
  expect([shown.toBuy, shown.itemCount, shown.waiting, shown.refused]).toEqual([1, 2, 4, 0]);
});

test("a list created on the device is saved once a read of the server's copy follows", () => {
  expect(shownGroceryList(list([]), [creation("list-1", "Trip")]).notSavedYet).toBe(false);
  expect(shownGroceryList(list([]), []).notSavedYet).toBe(false);
});

test("the lists as the device shows them include lists created on the device, newest first and marked not saved yet", () => {
  const shown = shownGroceryLists([summary(7, "Sunday shop")], {
    "list-1": [creation("list-1", "Trip"), add("a", "eggs"), add("b", "milk")],
    "list-2": [{ ...creation("list-2", "Party"), madeAt: "2026-11-14T11:00:00Z" }],
    "list-3": [creation("list-3", "Gone"), deletion()],
  });
  expect(shown.map((entry) => [entry.id, entry.name, entry.itemsToBuy, entry.itemCount, entry.notSavedYet ?? false])).toEqual([
    ["list-2", "Party", 0, 0, true], ["list-1", "Trip", 2, 2, true], [7, "Sunday shop", 1, 2, false],
  ]);
});

test("a picker summary shows once under its list key while creation still waits", () => {
  const shown = shownGroceryLists([{ ...summary(7, "Trip"), key: "list-1" }], { "list-1": [creation("list-1", "Trip"), add("a", "eggs")] });
  expect(shown.map((entry) => [entry.id, entry.notSavedYet ?? false])).toEqual([["list-1", true]]);
});

const edit = (itemId: number, fields: { name?: string; amount?: number | null; unit?: string }, extra: { key?: string; refused?: string } = {}): WaitingChange =>
  ({ kind: "edit", key: extra.key ?? `edit-${++made}`, madeAt: "2026-11-14T09:00:00Z", itemId, ...fields, ...(extra.refused ? { refused: extra.refused } : {}) });
const withAmount = (id: number, name: string, amount: number, unit?: string, shares: { recipeName: string; planName: string; amount: number }[] = []) =>
  ({ id, name, position: id, checked: false, amount, ...(unit ? { unit } : {}), shares });
const shownItems = (shown: ReturnType<typeof shownGroceryList>) => shown.items.map((entry) => [entry.name, entry.amount, entry.unit]);

test("a waiting edit changes only its fields over the server's list, and marks the item not saved", () => {
  const shown = shownGroceryList(list([withAmount(1, "Milk", 2, "l"), withAmount(2, "Lemons", 3)]), [edit(1, { name: "Oat milk" }), edit(2, { amount: null, unit: "bag" })]);
  expect(shownItems(shown)).toEqual([["Oat milk", 2, "l"], ["Lemons", undefined, "bag"]]);
  expect([...shown.notSaved]).toEqual([1, 2]);
  expect(shown.waiting).toBe(2);
});

test("an item with no waiting change has no not-saved marker", () => {
  const shown = shownGroceryList(list([item(1, "Apples"), item(2, "Bread")]), [edit(2, { name: "Rye bread" })]);
  expect(shown.notSaved.has(1)).toBe(false);
  expect(shown.notSaved.has(2)).toBe(true);
});

test("successive waiting edits of one item apply in the order they were made", () => {
  const shown = shownGroceryList(list([withAmount(1, "Milk", 2, "l")]), [edit(1, { name: "Oat milk", amount: 1 }), edit(1, { name: "Soy milk" }), edit(1, { unit: "" })]);
  expect(shownItems(shown)).toEqual([["Soy milk", 1, undefined]]);
});

test("a waiting amount scales the item's recipe shares, as the server will", () => {
  const shown = shownGroceryList(list([withAmount(1, "flour", 400, "g", [{ recipeName: "Bread", planName: "Week", amount: 300 }, { recipeName: "Cake", planName: "Week", amount: 100 }])]), [edit(1, { amount: 800 })]);
  expect(shown.items[0]?.shares.map((share) => share.amount)).toEqual([600, 200]);
});

test("a rename that matches another item shows two rows until the server merges them", () => {
  const shown = shownGroceryList(list([withAmount(1, "Milk", 1, "l"), withAmount(2, "milk", 1, "l")]), [edit(2, { name: "Milk" })]);
  expect(shownItems(shown)).toEqual([["Milk", 1, "l"], ["Milk", 1, "l"]]);
});

test("a refused edit shows the server's value with the reason, and counts as refused", () => {
  const shown = shownGroceryList(list([withAmount(1, "flour", 400, "g")]), [edit(1, { amount: null }, { key: "e", refused: "Recipe items need an amount." })]);
  expect(shownItems(shown)).toEqual([["flour", 400, "g"]]);
  expect(shown.notSaved.has(1)).toBe(false);
  expect(shown.refusals).toEqual([{ key: "e", itemId: 1, reason: "Recipe items need an amount." }]);
  expect([shown.waiting, shown.refused]).toEqual([0, 1]);
});

test("a waiting edit the server already has shows the server's item, as saved", () => {
  const shown = shownGroceryList(list([withAmount(1, "Oat milk", 2, "l")], ["e"]), [edit(1, { name: "Oat milk" }, { key: "e" })]);
  expect(shown.notSaved.has(1)).toBe(false);
});

test("a waiting move puts the moved items where the device put them, and every other item keeps its place", () => {
  expect(order(shownGroceryList(shop(), [move([4], { after: 1 })]))).toBe("A D B C E");
  expect(order(shownGroceryList(shop(), [move([5, 2], "top")]))).toBe("E B A C D");
  expect(order(shownGroceryList(shop(), [move([1], "bottom")]))).toBe("B C D E A");
  expect(shownGroceryList(shop(), [move([1], "bottom")]).waiting).toBe(1);
});

test("several waiting moves apply one after another, in the order they were made", () => {
  const shown = shownGroceryList(shop(), [move([5], "top"), move([1, 2], { after: 4 }), move([3], "bottom")]);
  expect(order(shown)).toBe("E D A B C");
  expect(shown.waiting).toBe(3);
});

test("moves around checked items leave the checked items in their place", () => {
  const server = list([item(1, "A"), item(2, "B", { checked: true, checkedAt: "2026-11-14T08:30:00Z" }), item(3, "C"), item(4, "D", { checked: true, checkedAt: "2026-11-14T08:40:00Z" })]);
  expect(order(shownGroceryList(server, [move([3], { after: 2 })]))).toBe("A B C D");
  expect(order(shownGroceryList(server, [move([3, 1], { after: 4 })]))).toBe("B D C A");
  expect(order(shownGroceryList(server, [check(1, true, { checkedAt: "2026-11-14T09:05:00Z" }), move([3], "top")]))).toBe("C A B D");
});

test("a move skips items removed elsewhere, and without its anchor gathers where its earliest item is", () => {
  expect(order(shownGroceryList(shop(), [move([9, 3], "top")]))).toBe("C A B D E");
  expect(order(shownGroceryList(shop(), [move([4, 2], { after: 9 })]))).toBe("A D B C E");
  expect(order(shownGroceryList(shop(), [move([2, 3], { after: 2 })]))).toBe("A B C D E");
});

test("an item added elsewhere keeps its place around a waiting move", () => {
  const server = list([item(6, "F"), item(1, "A"), item(2, "B"), item(3, "C"), item(4, "D"), item(5, "E")].map((entry, index) => ({ ...entry, position: index })));
  expect(order(shownGroceryList(server, [move([5], { after: 1 })]))).toBe("F A E B C D");
});

test("a refused move changes nothing", () => {
  const shown = shownGroceryList(shop(), [move([5], "top", { refused: "No." })]);
  expect(order(shown)).toBe("A B C D E");
  expect([shown.waiting, shown.refused]).toEqual([0, 1]);
});

// Every kind of change can be refused. Each refusal shows with the server's
// reason, on the row it concerns while the list shows that row, and otherwise
// on the list, so it can always be dismissed.
const refused = <T extends WaitingChange>(change: T): T => ({ ...change, refused: "No." });
const twoItems = () => list([item(1, "Apples"), item(2, "Bread")]);
const planAdd = (planName: string): WaitingChange =>
  ({ kind: "plan", key: `plan-${++made}`, madeAt: "2026-11-14T09:00:00Z", planName, items: [{ id: -900, name: "Cheese", amount: 1, shares: [], checked: false }] });
const onRows = (shown: ReturnType<typeof shownGroceryList>) => shown.refusals.map((refusal) => [refusal.itemId, refusal.reason]);
const onList = (shown: ReturnType<typeof shownGroceryList>) => shown.listRefusals.map((refusal) => [refusal.what, refusal.reason]);

test.each([
  ["check", check(1, true)],
  ["edit", edit(1, { name: "Pears" })],
  ["removal", remove("r", 1)],
])("a refused %s shows on its row with the reason, and the row shows the server's value", (_kind, change) => {
  const shown = shownGroceryList(twoItems(), [refused(change)]);
  expect(states(shown)).toEqual([["Apples", false, undefined], ["Bread", false, undefined]]);
  expect(onRows(shown)).toEqual([[1, "No."]]);
  expect(onList(shown)).toEqual([]);
  expect([shown.waiting, shown.refused]).toEqual([0, 1]);
});

test("a refused change to an item no longer on the list shows on the list, so it can still be dismissed", () => {
  const shown = shownGroceryList(list([item(2, "Bread")]), [refused(check(1, true)), refused(edit(1, { name: "Pears" }))]);
  expect(onRows(shown)).toEqual([]);
  expect(onList(shown)).toEqual([["A check", "No."], ["An edit", "No."]]);
});

test.each([
  ["move", move([2], "top"), "Moving Bread"],
  ["undo", undo("u", "r", item(3, "Cheese")), "Undoing the removal of Cheese"],
  ["plan add", planAdd("Week one"), "Adding the plan Week one"],
  ["rename", rename("Trip"), "Renaming the list to Trip"],
  ["delete", deletion(), "Deleting the list"],
])("a refused %s shows on the list with the reason, and the list shows the server's", (_kind, change, what) => {
  const shown = shownGroceryList(twoItems(), [refused(change)]);
  expect(shown.name).toBe("Sunday shop");
  expect(shown.deleted).toBe(false);
  expect(order(shown)).toBe("Apples Bread");
  expect(onList(shown)).toEqual([[what, "No."]]);
  expect([shown.waiting, shown.refused]).toEqual([0, 1]);
});

test("a list whose creation was refused stays on the device with the reason and its changes", () => {
  const shown = shownGroceryList(undefined, [refused(creation("list-1", "Trip")), add("a", "eggs")]);
  expect(shown.name).toBe("Trip");
  expect(shown.notSavedYet).toBe(true);
  expect(onList(shown)).toEqual([["Creating the list", "No."]]);
  expect([shown.waiting, shown.refused]).toEqual([1, 1]);
});

test("a list whose delete was refused is shown again in the lists", () => {
  const shown = shownGroceryLists([summary(7, "Sunday shop")], { 7: [refused(deletion())] });
  expect(shown.map((entry) => entry.name)).toEqual(["Sunday shop"]);
});
