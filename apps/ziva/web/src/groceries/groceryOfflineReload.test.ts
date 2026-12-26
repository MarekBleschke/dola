// @vitest-environment jsdom
import { beforeEach, expect, test, vi } from "vitest";
import { sendingSteps } from "./waitingChanges";

// The device's store as a fresh page load finds it: only what it wrote to
// storage survives.
async function freshPage() {
  vi.resetModules();
  return import("./groceryOffline");
}

beforeEach(() => localStorage.clear());

test("a list created on the device whose creation was being sent when the page reloaded is deleted on the server, not forgotten", async () => {
  const before = await freshPage();
  const key = before.storeWaitingList("Road trip");
  before.noteSending([key]);
  const after = await freshPage();
  after.storeWaitingDelete(key);
  expect(after.waitingChanges()[key]?.map((change) => change.kind)).toEqual(["create", "delete"]);
});

test("an add that was being sent when the page reloaded is edited and removed as an item the server may have", async () => {
  const before = await freshPage();
  before.storeWaitingAdd(7, "Milk");
  const add = before.waitingChanges()[7]?.[0];
  if (add?.kind !== "add") throw new Error("no waiting add");
  before.noteSending([add.key]);
  const after = await freshPage();
  const { itemId } = add;
  after.editWaitingItem(7, itemId, { text: "Oat milk" });
  expect(after.waitingChanges()[7]?.map((change) => change.kind === "add" ? change.text : change.kind)).toEqual(["Milk", "edit"]);
  expect(after.removeWaitingItem(7, itemId)).toBeTypeOf("string");
  expect(after.waitingChanges()[7]?.map((change) => change.kind)).toEqual(["add", "edit", "remove"]);
});

test("an edit that was being sent when the page reloaded is not merged with a later one", async () => {
  const before = await freshPage();
  before.storeWaitingEdit(7, 1, { amount: 4 });
  before.noteSending((before.waitingChanges()[7] ?? []).map((change) => change.key));
  const after = await freshPage();
  after.storeWaitingEdit(7, 1, { amount: 5 });
  expect(sendingSteps(after.waitingChanges()[7] ?? [], after.sendingKeys()).map((step) => step.kind === "edit" ? step.edit.amount : step.kind)).toEqual([4, 5]);
});

test("dismissing a list's refused creation forgets the list with every change made behind it", async () => {
  const store = await freshPage();
  const key = store.storeWaitingList("Trip");
  store.storeWaitingAdd(key, "eggs");
  store.refuseWaitingChange(key, key, "No.");
  store.withdrawWaitingChange(key, key);
  expect(store.waitingChanges()[key]).toBeUndefined();
});

test("Undo of a removal that was being sent when the page reloaded waits to undo it on the server", async () => {
  const before = await freshPage();
  const removal = before.storeWaitingRemoval(7, 1);
  before.noteSending([removal]);
  const after = await freshPage();
  after.undoWaitingRemoval(7, removal, { id: 1, name: "Apples", position: 0, checked: false, shares: [] });
  expect(after.waitingChanges()[7]?.map((change) => change.kind)).toEqual(["remove", "undo"]);
});
