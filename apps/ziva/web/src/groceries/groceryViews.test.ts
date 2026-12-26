import { expect, test } from "vitest";
import { buildCartRows, buildGroceryView } from "./groceryViews";
const soupShare = { recipeName: "Soup", planName: "Week one", amount: 400 };
const milk = { id: 1, name: "Milk", unit: "ml", amount: 1200, position: 1, checked: false, shares: [soupShare, { recipeName: "Soup", planName: "Week two", amount: 200 }, { recipeName: "Pancakes", planName: "Week two", amount: 600 }] };
const items = [milk, { id: 2, name: "Apples", position: 0, checked: true, shares: [] }];

test("A–Z sorts copied items and shows recipes with plan names only for multiple plans", () => {
  const groups = buildGroceryView(items, "az");
  expect(groups[0]?.rows.map(r => r.item.id)).toEqual([2, 1]);
  expect(groups[0]?.rows[0]?.provenance).toBe("Added by hand");
  expect(groups[0]?.rows[1]?.provenance).toBe("Soup (Week one, Week two), Pancakes (Week two)");
  expect(buildGroceryView([{ ...milk, shares: [soupShare] }], "az")[0]?.rows[0]?.provenance).toBe("Soup");
});

test("By recipe combines copied names across plans, repeats shared identity with recipe share first, and groups manual items", () => {
  const groups = buildGroceryView(items, "recipe");
  expect(groups.map(g => g.title)).toEqual(["Added by hand", "Pancakes", "Soup"]);
  expect(groups[1]?.rows[0]?.item).toBe(milk);
  expect(groups[2]?.rows).toHaveLength(1);
  expect(groups[1]?.rows[0]?.amountLabel).toBe("600 ml of 1.2 L");
  expect(groups[2]?.rows[0]?.amountLabel).toBe("600 ml of 1.2 L");
});

test("Custom follows stored positions without changing source order", () => {
  expect(buildGroceryView(items, "custom")[0]?.rows.map(r => r.item.id)).toEqual([2, 1]);
  expect(items.map(i => i.id)).toEqual([1, 2]);
});

test("The cart lists the item checked last first, then those without a check time A–Z", () => {
  const item = (id: number, name: string, checkedAt?: string) => ({ id, name, position: -id, checked: true, shares: [], ...(checkedAt ? { checkedAt } : {}) });
  const cart = buildCartRows([
    item(1, "rice"),
    item(2, "Milk", "2026-11-14T09:00:00Z"),
    item(3, "butter", "2026-11-14T09:05:00.000Z"),
    item(4, "apples"),
    item(5, "zucchini", "2026-11-14T09:00:00.000Z"),
    item(6, "eggs", "2026-11-14T09:00:00.000Z"),
  ]);
  expect(cart.map(row => row.item.name)).toEqual(["butter", "eggs", "Milk", "zucchini", "apples", "rice"]);
});

test("a recipe added on its own names no plan, and shares its By recipe group with the same recipe from plans", () => {
  const shares = [soupShare, { recipeName: "Soup", planName: "", amount: 100 }];
  const own = { ...milk, id: 3, shares: [{ recipeName: "Chili", planName: "", amount: 1200 }] };
  const provenance = (all: typeof items) => buildGroceryView(all, "az")[0]?.rows.map((row) => row.provenance);
  expect(provenance([{ ...milk, shares }])).toEqual(["Soup"]);
  expect(provenance([milk, own])).toEqual(["Soup (Week one, Week two), Pancakes (Week two)", "Chili"]);
  const groups = buildGroceryView([{ ...milk, shares }, own], "recipe");
  expect(groups.map((group) => group.title)).toEqual(["Chili", "Soup"]);
  expect(groups[1]?.rows[0]?.amountLabel).toBe("500 ml of 1.2 L");
});
