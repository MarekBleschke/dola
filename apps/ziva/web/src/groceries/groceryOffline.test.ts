// @vitest-environment jsdom
import { beforeEach, expect, test } from "vitest";
import { acknowledgeWaitingChanges, discardWaitingChanges, noteSending, sendingKeys, storeWaitingCheck, storeWaitingEdit, storeWaitingRemoval, undoWaitingRemoval, waitingChanges } from "./groceryOffline";
import { sendingSteps } from "./waitingChanges";
import { shownGroceryList } from "./shownGroceryList";
import type { GroceryList } from "./groceryLists";

const apples = { id: 1, name: "Apples", position: 0, checked: false, shares: [] };
const bread = { id: 2, name: "Bread", position: 1, checked: false, shares: [] };
const server: GroceryList = { id: 7, name: "Sunday shop", createdAt: "2026-11-14T08:00:00Z", version: "2026-11-14T08:00:00Z", appliedKeys: [], items: [apples, bread] };
const shownNames = (list = server) => shownGroceryList(list, waitingChanges()[7] ?? []).items.map((item) => item.name).sort();

beforeEach(() => discardWaitingChanges(7));

test("Undo while a removal still waits withdraws it, so nothing reaches the server", () => {
  const removal = storeWaitingRemoval(7, apples.id);
  expect(shownNames()).toEqual(["Bread"]);
  undoWaitingRemoval(7, removal, apples);
  expect(waitingChanges()[7]).toBeUndefined();
  expect(shownNames()).toEqual(["Apples", "Bread"]);
});

test("Undo once a removal is being sent waits to undo it on the server, naming the removal by its key", () => {
  const removal = storeWaitingRemoval(7, apples.id);
  noteSending([removal]);
  undoWaitingRemoval(7, removal, apples);
  expect(waitingChanges()[7]?.map((change) => change.kind)).toEqual(["remove", "undo"]);
  expect(waitingChanges()[7]?.[1]).toMatchObject({ kind: "undo", removal, item: apples });
  expect(shownNames()).toEqual(["Apples", "Bread"]);
});

test("Undo of a removal the server already has waits to undo it there, and shows the item meanwhile", () => {
  undoWaitingRemoval(7, "an-acknowledged-removal", apples);
  expect(waitingChanges()[7]?.map((change) => change.kind)).toEqual(["undo"]);
  expect(shownNames({ ...server, items: [bread] })).toEqual(["Apples", "Bread"]);
});

test("changes made while a send is in flight are not merged into what is already sent: they go in a round of their own", () => {
  storeWaitingEdit(7, apples.id, { amount: 4 });
  storeWaitingCheck(7, bread.id, true);
  const [edit, checks] = sendingSteps(waitingChanges()[7] ?? [], sendingKeys());
  noteSending([...(edit?.changes ?? []), ...(checks?.changes ?? [])].map((change) => change.key));
  // While those requests are in flight, the item is edited and checked again.
  storeWaitingEdit(7, apples.id, { amount: 5 });
  storeWaitingCheck(7, bread.id, false);
  // If the send fails, the edit that may be on the server goes again as it was.
  expect(sendingSteps(waitingChanges()[7] ?? [], sendingKeys()).map((step) => step.kind === "edit" ? step.edit.amount : step.kind)).toEqual([4, 5, "checks"]);
  // Once it is acknowledged, only the later changes are left to send.
  acknowledgeWaitingChanges(7, [...(edit?.changes ?? []), ...(checks?.changes ?? [])]);
  const next = sendingSteps(waitingChanges()[7] ?? [], sendingKeys());
  expect(next.map((step) => step.kind === "edit" ? step.edit.amount : step.kind === "checks" ? step.checks : step.kind)).toEqual([5, [{ id: bread.id, checked: false }]]);
});
