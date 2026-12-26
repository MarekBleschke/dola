import { expect, test } from "vitest";
import { groceryListText, hasItems } from "./groceryListText";
import { shownGroceryList } from "./shownGroceryList";

type Share = { recipeName: string; planName: string; amount: number };
const item = (id: number, name: string, extra: { amount?: number; unit?: string; position?: number; checked?: boolean; checkedAt?: string; shares?: Share[] } = {}) =>
  ({ id, name, position: extra.position ?? id, checked: extra.checked ?? false, shares: extra.shares ?? [], ...extra });

test("A–Z lists the items to buy ignoring case, then the cart", () => {
  const text = groceryListText({ name: "Sunday shop", mode: "az", items: [
    item(1, "rice", { amount: 1500, unit: "g" }),
    item(2, "Apples", { amount: 3 }),
    item(3, "basil"),
    item(4, "Milk", { amount: 1000, unit: "ml", checked: true, checkedAt: "2026-11-14T09:00:00Z" }),
  ] });
  expect(text).toBe([
    "Sunday shop",
    "",
    "- Apples 3",
    "- basil",
    "- rice 1.5 kg",
    "",
    "In the cart",
    "- [x] Milk 1 L",
  ].join("\n"));
});

test("By recipe puts hand-added items first, a heading per copied recipe name, and an item's recipe share of the total", () => {
  const text = groceryListText({ name: "Week one", mode: "recipe", items: [
    item(1, "Milk", { amount: 1200, unit: "ml", shares: [
      { recipeName: "Soup", planName: "Week one", amount: 400 },
      { recipeName: "Soup", planName: "Week two", amount: 200 },
      { recipeName: "Pancakes", planName: "Week two", amount: 600 },
    ] }),
    item(2, "Eggs", { amount: 4, shares: [{ recipeName: "Pancakes", planName: "Week two", amount: 4 }] }),
    item(3, "Napkins"),
    item(4, "Leek", { amount: 2, checked: true, shares: [{ recipeName: "Soup", planName: "Week one", amount: 2 }] }),
  ] });
  expect(text).toBe([
    "Week one",
    "",
    "Added by hand",
    "- Napkins",
    "",
    "Pancakes",
    "- Eggs 4 of 4",
    "- Milk 600 ml of 1.2 L",
    "",
    "Soup",
    "- Milk 600 ml of 1.2 L",
    "",
    "In the cart",
    "- [x] Leek 2",
  ].join("\n"));
});

test("By recipe leaves out a recipe whose items are all in the cart", () => {
  const text = groceryListText({ name: "List", mode: "recipe", items: [
    item(1, "Leek", { checked: true, shares: [{ recipeName: "Soup", planName: "Week one", amount: 2 }] }),
    item(2, "Oats", { amount: 500, unit: "g", shares: [{ recipeName: "Porridge", planName: "Week one", amount: 500 }] }),
  ] });
  expect(text).toBe("List\n\nPorridge\n- Oats 500 g of 500 g\n\nIn the cart\n- [x] Leek");
});

test("Custom follows the list's custom order, and the text has no cart section when nothing is checked", () => {
  const text = groceryListText({ name: "Route", mode: "custom", items: [
    item(1, "Apples", { position: 2 }),
    item(2, "Bread", { position: 0 }),
    item(3, "cheese", { position: 1, amount: 200, unit: "g" }),
  ] });
  expect(text).toBe("Route\n\n- Bread\n- cheese 200 g\n- Apples");
});

test("The cart lists the item checked last first", () => {
  const text = groceryListText({ name: "List", mode: "az", items: [
    item(1, "Apples", { checked: true, checkedAt: "2026-11-14T09:00:00Z" }),
    item(2, "Bread", { checked: true, checkedAt: "2026-11-14T09:10:00Z" }),
    item(3, "Cheese", { checked: true, checkedAt: "2026-11-14T09:05:00Z" }),
  ] });
  expect(text).toBe("List\n\nIn the cart\n- [x] Bread\n- [x] Cheese\n- [x] Apples");
});

const shownText = (mode: "az" | "recipe" | "custom", items: ReturnType<typeof item>[], changes: Parameters<typeof shownGroceryList>[1]) => {
  const shown = shownGroceryList({ id: 7, name: "List", createdAt: "2026-11-14T08:00:00Z", version: "2026-11-14T08:00:00Z", appliedKeys: [], items }, changes);
  return groceryListText({ name: shown.name, mode, items: shown.items.filter(entry => !shown.refusedAdds.has(entry.id)) });
};
let made = 0;
const add = (text: string, extra: { checked?: boolean; checkedAt?: string; refused?: string } = {}) =>
  ({ kind: "add" as const, key: text, itemId: -(++made), text, madeAt: "2026-11-14T08:00:00Z", checked: extra.checked ?? false, ...extra });

test("Waiting adds read as typed where the device shows them: at the top of Custom order, newest first, and by text in A–Z", () => {
  expect(shownText("custom", [item(1, "Apples")], [add("500ml oat milk"), add("2 lemons")])).toBe("List\n\n- 2 lemons\n- 500ml oat milk\n- Apples");
  expect(shownText("az", [item(1, "Apples")], [add("500ml oat milk"), add("bananas")])).toBe("List\n\n- 500ml oat milk\n- Apples\n- bananas");
});

test("By recipe puts waiting adds under Added by hand, with a heading of their own when no saved item is hand-added", () => {
  const oats = item(2, "Oats", { amount: 500, unit: "g", shares: [{ recipeName: "Porridge", planName: "Week one", amount: 500 }] });
  expect(shownText("recipe", [item(1, "Napkins"), oats], [add("bananas")])).toBe("List\n\nAdded by hand\n- bananas\n- Napkins\n\nPorridge\n- Oats 500 g of 500 g");
  expect(shownText("recipe", [oats], [add("bananas")])).toBe("List\n\nAdded by hand\n- bananas\n\nPorridge\n- Oats 500 g of 500 g");
});

test("A checked waiting add goes in the cart by when it was checked, and refused adds are left out", () => {
  expect(shownText("custom", [
    item(1, "Apples", { checked: true, checkedAt: "2026-11-14T09:00:00Z" }),
    item(2, "Bread", { checked: true, checkedAt: "2026-11-14T09:10:00Z" }),
    item(3, "Cheese"),
  ], [
    add("1kg flour", { checked: true, checkedAt: "2026-11-14T09:05:00Z" }),
    add("glitter", { refused: "Not a grocery." }),
    add("old thing", { checked: true, checkedAt: "2026-11-14T09:20:00Z", refused: "Too long." }),
  ])).toBe("List\n\n- Cheese\n\nIn the cart\n- [x] Bread\n- [x] 1kg flour\n- [x] Apples");
});

test("A list with only refused adds has no items", () => {
  expect(shownText("az", [], [add("glitter", { refused: "Not a grocery." })])).toBe("List");
  expect(hasItems({ name: "List", mode: "az", items: [] })).toBe(false);
});

test("The list as the device shows it reads with its waiting check and waiting add", () => {
  expect(shownText("az", [item(1, "Apples"), item(2, "Bread")], [
    { kind: "check", key: "c", madeAt: "2026-11-14T09:00:00Z", itemId: 2, checked: true, checkedAt: "2026-11-14T09:00:00Z" },
    add("2 lemons"),
  ])).toBe("List\n\n- 2 lemons\n- Apples\n\nIn the cart\n- [x] Bread");
});
