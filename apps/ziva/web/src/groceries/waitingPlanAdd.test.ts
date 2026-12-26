import { expect, test } from "vitest";
import { shownGroceryList } from "./shownGroceryList";
import { buildGroceryView } from "./groceryViews";
import { sendingSteps, type WaitingChange } from "./waitingChanges";
import { checkPlanItem, planAddItems, recipeAddItems, type WaitingPlanAdd } from "./waitingPlanAdd";
import type { GroceryList } from "./groceryLists";
import type { PlanView } from "../plans/planData";

type Item = GroceryList["items"][number];
const item = (id: number, name: string, extra: Partial<Item> = {}): Item => ({ id, name, position: id, checked: false, shares: [], ...extra });
const list = (items: Item[], appliedKeys: string[] = []): GroceryList =>
  ({ id: 7, name: "Sunday shop", createdAt: "2026-11-14T08:00:00Z", version: "2026-11-14T08:00:00Z", appliedKeys, items });
const share = (recipeName: string, amount: number, planName = "Week 1") => ({ recipeName, planName, amount });
const planAdd = (key: string, items: WaitingPlanAdd["items"], extra: { refused?: string } = {}): WaitingPlanAdd =>
  ({ kind: "plan", key, madeAt: "2026-11-14T09:00:00Z", planName: "Week 1", items, ...extra });
const planItem = (id: number, name: string, amount: number, unit: string | undefined, shares: ReturnType<typeof share>[], extra: { checked?: boolean; checkedAt?: string } = {}) =>
  ({ id, name, amount, ...(unit ? { unit } : {}), shares, checked: extra.checked ?? false, ...extra });
const rows = (shown: ReturnType<typeof shownGroceryList>) => shown.items.map((entry) => `${entry.name} ${entry.amount ?? "-"}${entry.unit ?? ""} ${entry.checked ? "checked" : "to buy"}${shown.notSaved.has(entry.id) ? " (not saved)" : ""}`);

test("a plan added on the device merges into items of the same name ignoring case and the same unit, summing amounts", () => {
  const server = list([item(1, "milk", { amount: 0.5, unit: "l" }), item(2, "Eggs", { amount: 6 })]);
  const shown = shownGroceryList(server, [planAdd("p", [
    planItem(-1, "Milk", 1, "l", [share("Porridge", 1)]),
    planItem(-2, "milk", 200, "ml", [share("Pancakes", 200)]),
    planItem(-3, "oats", 200, "g", [share("Porridge", 200)]),
  ])]);
  expect(rows(shown)).toEqual(["milk 1.5l to buy (not saved)", "Eggs 6 to buy", "milk 200ml to buy (not saved)", "oats 200g to buy (not saved)"]);
  expect(shown.items[0]?.id).toBe(1);
  expect(shown.items[0]?.shares).toEqual([share("Porridge", 1)]);
  expect([shown.toBuy, shown.itemCount, shown.waiting]).toEqual([4, 4, 1]);
});

test("a checked item that gains an amount from a plan goes back to the items to buy", () => {
  const server = list([item(1, "Butter", { amount: 250, unit: "g", checked: true, checkedAt: "2026-11-14T08:30:00Z" }), item(2, "Bread", { checked: true, checkedAt: "2026-11-14T08:30:00Z" })]);
  const shown = shownGroceryList(server, [planAdd("p", [planItem(-1, "butter", 50, "g", [share("Toast", 50)])])]);
  expect(rows(shown)).toEqual(["Butter 300g to buy (not saved)", "Bread - checked"]);
  expect(shown.items[0]?.checkedAt).toBeUndefined();
});

test("new plan items go to the bottom, in the plan's order, and a second plan merges into the first", () => {
  const server = list([item(1, "tea", { position: 5 })]);
  const shown = shownGroceryList(server, [
    planAdd("p", [planItem(-1, "rice", 300, "g", [share("Curry", 300)]), planItem(-2, "lime", 1, undefined, [share("Curry", 1)])]),
    planAdd("q", [planItem(-1, "Rice", 100, "g", [share("Pilaf", 100, "Week 2")])]),
  ]);
  expect(rows(shown)).toEqual(["tea - to buy", "rice 400g to buy (not saved)", "lime 1 to buy (not saved)"]);
  expect(shown.items.map((entry) => entry.position)).toEqual([5, 6, 7]);
  expect(shown.items[1]?.shares).toEqual([share("Curry", 300), share("Pilaf", 100, "Week 2")]);
});

test("By recipe shows a plan's items under their recipes with their share of the total", () => {
  const server = list([item(1, "milk", { amount: 0.5, unit: "l" })]);
  const shown = shownGroceryList(server, [planAdd("p", [planItem(-1, "milk", 1, "l", [share("Porridge", 0.75), share("Pancakes", 0.25)])])]);
  const groups = buildGroceryView(shown.items, "recipe");
  expect(groups.map((group) => [group.title, group.rows.map((row) => `${row.item.name}: ${row.amountLabel ?? ""}`)])).toEqual([
    ["Pancakes", ["milk: 0.25 l of 1.5 l"]],
    ["Porridge", ["milk: 0.75 l of 1.5 l"]],
  ]);
});

test("a plan add the server already has is shown once, as saved, and a refused one shows nothing", () => {
  const server = list([item(1, "rice", { amount: 300, unit: "g", shares: [share("Curry", 300)] })], ["p"]);
  expect(rows(shownGroceryList(server, [planAdd("p", [planItem(-1, "rice", 300, "g", [share("Curry", 300)])])]))).toEqual(["rice 300g to buy"]);
  const refused = shownGroceryList(list([]), [planAdd("r", [planItem(-1, "rice", 300, "g", [])], { refused: "No." })]);
  expect([refused.items, refused.waiting, refused.refused]).toEqual([[], 0, 1]);
});

test("a new plan item checked on the device is in the cart, and the check travels with the plan add", () => {
  const changes: WaitingChange[] = [planAdd("p", [planItem(-1, "rice", 300, "g", [share("Curry", 300)]), planItem(-2, "lime", 1, undefined, [])])];
  const checked = checkPlanItem(changes, -1, true, "2026-11-14T09:10:00Z");
  expect(rows(shownGroceryList(list([]), checked))).toEqual(["rice 300g checked (not saved)", "lime 1 to buy (not saved)"]);
  expect(sendingSteps(checked)).toEqual([{ kind: "plan", changes: checked, add: { key: "p", items: [
    { key: "p:-1", name: "rice", amount: 300, unit: "g", shares: [share("Curry", 300)], checked: true, checkedAt: "2026-11-14T09:10:00Z" },
    { key: "p:-2", name: "lime", amount: 1, shares: [], checked: false },
  ] } }]);
  expect(rows(shownGroceryList(list([]), checkPlanItem(checked, -1, false, "2026-11-14T09:11:00Z")))[0]).toBe("rice 300g to buy (not saved)");
});

const view = (groceries: PlanView["groceries"]["items"]): PlanView => ({ plan: { id: 3, name: "Week 1", current: false, updatedAt: "2026-11-01T00:00:00Z" }, groceries: { items: groceries } } as PlanView);

test("a plan's items come from its saved view, with copied recipe and plan names", () => {
  let next = 0;
  const items = planAddItems(view([
    { name: "rice", amount: 300, unit: "g", recipes: [{ recipeId: 4, recipeName: "Curry", amount: 300, unit: "g" }] },
    { name: "lime", amount: 1, recipes: [{ recipeId: 4, recipeName: "Curry", amount: 1 }] },
  ]), [], () => --next);
  expect(items).toEqual([
    { id: -1, name: "rice", amount: 300, unit: "g", shares: [share("Curry", 300)], checked: false },
    { id: -2, name: "lime", amount: 1, shares: [share("Curry", 1)], checked: false },
  ]);
});

test("a plan item that merges into a waiting plan item takes its id, so one check checks both", () => {
  const shown = shownGroceryList(list([item(1, "tea")]), [planAdd("p", [planItem(-5, "rice", 300, "g", [])])]);
  const items = planAddItems(view([
    { name: "Rice", amount: 100, unit: "g", recipes: [] },
    { name: "tea", amount: 2, recipes: [] },
  ]), shown.items, () => -9);
  expect(items.map((entry) => entry.id)).toEqual([-5, -9]);
});

test("a recipe added on the device is scaled to the servings, names no plan and takes a waiting item's id", () => {
  const shown = shownGroceryList(list([]), [planAdd("p", [planItem(-5, "rice", 300, "g", [])])]);
  let next = -10;
  const items = recipeAddItems({ id: 1, name: "Curry", servings: 4, tags: [], items: [{ name: "rice", amount: 400, unit: "g" }, { name: "lime", amount: 1 }] }, 2, shown.items, () => next--);
  expect(items).toEqual([
    { id: -5, name: "rice", amount: 200, unit: "g", shares: [share("Curry", 200, "")], checked: false },
    { id: -10, name: "lime", amount: 0.5, shares: [share("Curry", 0.5, "")], checked: false },
  ]);
  const refused: WaitingPlanAdd = { ...planAdd("r", items, { refused: "No." }), planName: "", recipeName: "Curry" };
  expect(shownGroceryList(list([]), [refused]).listRefusals.map(({ what }) => what)).toEqual(["Adding the recipe Curry"]);
});
