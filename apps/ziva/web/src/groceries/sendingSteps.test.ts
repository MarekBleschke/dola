import { expect, test } from "vitest";
import { sendingSteps, type ItemFields, type SendingStep, type WaitingChange } from "./waitingChanges";
import { shownGroceryList } from "./shownGroceryList";
import type { GroceryList } from "./groceryLists";
import type { BlockPlace } from "../ui/dropPlace";
import { customOrderItems, type GroceryItem } from "./groceryViews";

// Merging waiting changes before sending never changes the end result: the
// merged requests give the same list as sending every change one by one. The
// list as the device shows it applies changes as the server will, so each
// request is turned back into the change it asks the server to make.
const at = "2026-11-14T09:00:00Z";
let made = 0;
const key = () => `change-${++made}`;
const check = (itemId: number, checked: boolean): WaitingChange =>
  ({ kind: "check", key: key(), madeAt: at, itemId, checked, ...(checked ? { checkedAt: `2026-11-14T09:${String(made % 60).padStart(2, "0")}:00Z` } : {}) });
const edit = (itemId: number, fields: ItemFields): WaitingChange => ({ kind: "edit", key: key(), madeAt: at, itemId, ...fields });
const move = (itemIds: number[], place: BlockPlace<number>): WaitingChange => ({ kind: "move", key: key(), madeAt: at, itemIds, place });
const remove = (itemId: number): WaitingChange => ({ kind: "remove", key: key(), madeAt: at, itemId });
const undo = (removal: string, item: GroceryItem): WaitingChange => ({ kind: "undo", key: key(), madeAt: at, removal, item });
const add = (text: string): WaitingChange => ({ kind: "add", key: key(), madeAt: at, itemId: -(++made), text, checked: false });
const plan = (name: string): WaitingChange =>
  ({ kind: "plan", key: key(), madeAt: at, planName: "Week", items: [{ id: -(++made), name, amount: 2, shares: [], checked: false }] });
const rename = (name: string): WaitingChange => ({ kind: "rename", key: key(), madeAt: at, name });

const item = (id: number, name: string, amount?: number): GroceryItem =>
  ({ id, name, position: id, checked: false, shares: [], ...(amount !== undefined ? { amount } : {}) });
const items = () => [item(1, "Apples", 3), item(2, "Bread"), item(3, "Cheese", 200), item(4, "Dates", 1), item(5, "Eggs", 6)];
const list = (): GroceryList => ({ id: 7, name: "Sunday shop", createdAt: at, version: at, appliedKeys: [], items: items() });

// What each request asks the server to do, as the changes it makes.
function requested(step: SendingStep): WaitingChange[] {
  switch (step.kind) {
    case "checks": return step.checks.map((sent) => ({ kind: "check", key: key(), madeAt: at, itemId: sent.id, checked: sent.checked, ...(sent.checkedAt ? { checkedAt: sent.checkedAt } : {}) }));
    case "add": return [{ kind: "add", key: step.add.key ?? key(), madeAt: at, itemId: step.changes[0].itemId, text: step.add.text, checked: step.add.checked ?? false }];
    case "edit": {
      const { itemId, name, amount, unit, clearAmount } = step.edit;
      return [edit(itemId ?? 0, { ...(name !== undefined ? { name } : {}), ...(unit !== undefined ? { unit } : {}), ...(clearAmount ? { amount: null } : amount !== undefined ? { amount } : {}) })];
    }
    case "move": return [move((step.move.items ?? []).map((moved) => moved.id ?? 0), step.move.place === "after" ? { after: step.move.after ?? 0 } : step.move.place)];
    case "remove": return [remove(step.item.id ?? 0)];
    case "undo":
    case "plan":
    case "delete":
    case "create": return step.changes;
    case "rename": return [rename(step.name)];
  }
}
const endResult = (changes: WaitingChange[]) => {
  const shown = shownGroceryList(list(), changes);
  return { name: shown.name, deleted: shown.deleted, items: customOrderItems(shown.items).map(({ id, name, amount, unit, checked, checkedAt }) => ({ id, name, amount, unit, checked, checkedAt })) };
};
const sentOneByOne = (changes: WaitingChange[]) => endResult(changes);
const sentMerged = (changes: WaitingChange[], sending?: ReadonlySet<string>) => endResult(sendingSteps(changes, sending).flatMap(requested));
const requests = (changes: WaitingChange[], sending?: ReadonlySet<string>) => sendingSteps(changes, sending).map((step) => step.kind);

test("checks of items made between other changes go in one check write, each item at its last check", () => {
  const changes = [check(1, true), edit(2, { amount: 2 }), check(3, true), move([4], "top"), check(1, false)];
  expect(requests(changes)).toEqual(["checks", "edit", "move"]);
  expect(sentMerged(changes)).toEqual(sentOneByOne(changes));
});

test("edits of one item made between changes to other items go as one edit", () => {
  const changes = [edit(1, { amount: 4 }), check(2, true), edit(3, { amount: 100 }), edit(1, { amount: 5 }), edit(3, { unit: "g" })];
  expect(requests(changes)).toEqual(["edit", "checks", "edit"]);
  expect(sentMerged(changes)).toEqual(sentOneByOne(changes));
});

test("consecutive moves of the same items to the top or bottom go as the last one", () => {
  const changes = [move([2, 3], { after: 4 }), check(1, true), move([2, 3], "bottom"), move([5], "top"), move([5], "top")];
  expect(requests(changes)).toEqual(["move", "checks", "move"]);
  expect(sentMerged(changes)).toEqual(sentOneByOne(changes));
});

test("renames of the list go as the last one, past changes to its items", () => {
  const changes = [rename("Trip"), check(1, true), move([2], "top"), rename("Long trip"), edit(3, { name: "Brie" }), rename("Longer trip")];
  const steps = sendingSteps(changes);
  expect(steps.map((step) => step.kind)).toEqual(["rename", "checks", "move", "edit"]);
  expect(steps[0]).toMatchObject({ kind: "rename", name: "Longer trip", key: changes[5]?.key });
  expect(sentMerged(changes)).toEqual(sentOneByOne(changes));
});

test("moves that land after another item are each sent, as that item may be gone on the server", () => {
  expect(requests([move([2], { after: 4 }), move([2], { after: 5 })])).toEqual(["move", "move"]);
});

test("a change that could merge items, or name another item's entries, is never moved past", () => {
  // A rename or a new unit may merge items on the server, and an add or an
  // undo may bring back entries of an item, so later changes stay behind them.
  expect(requests([check(1, true), edit(2, { name: "Apples" }), check(2, true)])).toEqual(["checks", "edit", "checks"]);
  expect(requests([check(1, true), add("2 apples"), check(3, true)])).toEqual(["checks", "add", "checks"]);
  expect(requests([check(1, true), plan("Apples"), check(1, true)])).toEqual(["checks", "plan", "checks"]);
  expect(requests([edit(1, { amount: 4 }), edit(2, { unit: "kg" }), edit(1, { amount: 5 })])).toEqual(["edit", "edit", "edit"]);
  const removal = remove(2);
  expect(requests([check(1, true), removal, undo(removal.key, item(2, "Bread")), check(3, true)])).toEqual(["checks", "remove", "undo", "checks"]);
  // A rename or a new unit only merges with edits of that item made right before it.
  expect(requests([edit(1, { name: "Pears" }), move([1], "top"), edit(1, { name: "Plums" })])).toEqual(["edit", "move", "edit"]);
  expect(requests([edit(1, { name: "Pears" }), check(2, true), edit(1, { name: "Plums" })])).toEqual(["edit", "checks", "edit"]);
});

test("a change to the same item stays in order", () => {
  expect(requests([check(1, true), edit(1, { amount: 2 }), check(1, false)])).toEqual(["checks", "edit", "checks"]);
  expect(requests([edit(1, { amount: 2 }), remove(1), edit(1, { amount: 3 })])).toEqual(["edit", "remove", "edit"]);
});

test("an edit already being sent is never merged with one made after it, which goes on its own", () => {
  const first = edit(1, { amount: 4 });
  const changes = [first, check(2, true), edit(1, { amount: 5 })];
  expect(requests(changes, new Set([first.key]))).toEqual(["edit", "checks", "edit"]);
  expect(requests(changes)).toEqual(["edit", "checks"]);
  // Edits sent together still go together when sent again.
  const sentTogether = [edit(1, { amount: 4 }), edit(1, { amount: 5 })];
  expect(requests([...sentTogether, edit(1, { amount: 6 })], new Set(sentTogether.map((change) => change.key)))).toEqual(["edit", "edit"]);
  // A check carries no key and the last one wins, so it merges either way.
  const sentCheck = check(2, true);
  expect(requests([sentCheck, check(3, true)], new Set([sentCheck.key]))).toEqual(["checks"]);
});

// A small seeded generator, so a failure names the sequence that broke.
function random(seed: number) {
  return () => { seed = (seed * 1664525 + 1013904223) % 4294967296; return seed / 4294967296; };
}
function someChanges(next: () => number): WaitingChange[] {
  const pick = <T,>(options: readonly T[]) => options[Math.floor(next() * options.length)] as T;
  const ids = [1, 2, 3, 4, 5];
  const removals: WaitingChange[] = [];
  const changes: WaitingChange[] = [];
  for (let count = 0; count < 25; count++) {
    const id = pick(ids);
    const kind = pick(["check", "check", "check", "edit", "edit", "rename", "move", "move", "remove", "undo", "add", "plan", "list"] as const);
    switch (kind) {
      case "check": changes.push(check(id, next() < 0.6)); break;
      case "edit": changes.push(edit(id, pick<ItemFields>([{ amount: Math.ceil(next() * 9) }, { amount: null }, { unit: pick(["", "g", "kg"]) }]))); break;
      case "rename": changes.push(edit(id, { name: pick(["Apples", "Pears", "Plums"]) })); break;
      case "move": {
        const block = ids.filter(() => next() < 0.4);
        changes.push(move(block.length ? block : [id], pick<BlockPlace<number>>(["top", "bottom", { after: pick(ids) }])));
        break;
      }
      case "remove": { const removal = remove(id); removals.push(removal); changes.push(removal); break; }
      case "undo": {
        const removal = removals.pop();
        const removed = items().find((entry) => removal?.kind === "remove" && entry.id === removal.itemId);
        if (removal && removed) changes.push(undo(removal.key, removed));
        break;
      }
      case "add": changes.push(add(pick(["2 apples", "milk"]))); break;
      case "plan": changes.push(plan(pick(["Apples", "Figs"]))); break;
      case "list": changes.push(rename(pick(["Trip", "Long trip"]))); break;
    }
  }
  return changes;
}

test("for any sequence of changes, the merged requests give the same list as every change sent one by one", () => {
  let fewer = 0;
  for (let seed = 1; seed <= 300; seed++) {
    const changes = someChanges(random(seed));
    expect(sentMerged(changes), `seed ${seed}`).toEqual(sentOneByOne(changes));
    const sending = new Set(changes.filter((_, index) => index % 3 === 0).map((change) => change.key));
    expect(sentMerged(changes, sending), `seed ${seed}, some in flight`).toEqual(sentOneByOne(changes));
    if (sendingSteps(changes).length < changes.length) fewer++;
  }
  expect(fewer).toBeGreaterThan(250);
});

test("refused changes are not sent again, and the changes after them still are", () => {
  const changes: WaitingChange[] = [{ ...edit(1, { name: "Pears" }), refused: "No." }, check(2, true), { ...rename("Trip"), refused: "No." }, remove(3)];
  expect(requests(changes)).toEqual(["checks", "remove"]);
});

test("a list whose creation the server refused has nothing to send: the server has no list to send it to", () => {
  const creation: WaitingChange = { kind: "create", key: key(), madeAt: at, name: "Trip", refused: "No." };
  expect(requests([creation, add("eggs"), rename("Road trip")])).toEqual([]);
});
