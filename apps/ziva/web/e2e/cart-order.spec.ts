import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

type List = { id: number; items: { id: number; name: string }[] };

async function shoppingList(request: APIRequestContext, text: string) {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Corner shop" } })).json() as List;
  return await (await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text } })).json() as List;
}

// Checks an item the way another device does: the server takes the time.
async function checkElsewhere(request: APIRequestContext, list: List, name: string) {
  const item = list.items.find(entry => entry.name === name);
  expect((await request.put(`/api/grocery-lists/${list.id}/checks`, { data: { checks: [{ id: item?.id, checked: true }] } })).ok()).toBeTruthy();
}

// The names in the open cart, top to bottom.
function cart(page: Page) {
  return page.getByRole("list", { name: "In the cart", exact: true }).getByRole("checkbox")
    .evaluateAll(nodes => nodes.map(node => node.getAttribute("aria-label")?.replace(/ in the cart$/, "")));
}

async function expectCartInEveryView(page: Page, names: string[]) {
  for (const view of ["A–Z", "By recipe", "Custom"]) {
    await page.getByRole("tab", { name: view }).click();
    await expect.poll(() => cart(page), { message: view }).toEqual(names);
  }
}

test.describe("on the device", () => {
  test("the cart lists the item checked last first, by when it was checked on the device", async ({ page, context, request }) => {
    const list = await shoppingList(request, "apples\nbread\ncheese\ndates\neggs");
    await checkElsewhere(request, list, "dates");
    await page.goto(`/groceries/${list.id}`);
    await expect(page.getByRole("checkbox", { name: "dates in the cart" })).toBeChecked();

    // Offline, cheese is checked; then another device checks bread; then apples.
    await context.setOffline(true);
    await page.getByRole("checkbox", { name: "cheese in the cart" }).click();
    await expect(page.getByRole("status", { name: "Sync status" })).toContainText("1 change waiting");
    await checkElsewhere(request, list, "bread");
    await page.getByRole("checkbox", { name: "apples in the cart" }).click();
    await page.getByRole("button", { name: "List actions" }).click();
    await page.getByRole("button", { name: "Move checked items to the cart (3)" }).click();
    await page.getByRole("button", { name: "In the cart (3)" }).click();
    await expectCartInEveryView(page, ["apples", "cheese", "dates"]);

    // Once sent, the checks keep the device's times, not when they arrived.
    await context.setOffline(false);
    await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
    await expect(page.getByRole("checkbox", { name: "bread in the cart" })).toBeChecked();
    await page.getByRole("button", { name: "List actions" }).click();
    await page.getByRole("button", { name: "Move checked items to the cart (1)" }).click();
    await page.getByRole("button", { name: "In the cart (4)" }).click();
    await expectCartInEveryView(page, ["apples", "bread", "cheese", "dates"]);

    // Unchecking and checking again puts an item back on top.
    const cartList = page.getByRole("list", { name: "In the cart", exact: true });
    await cartList.getByRole("checkbox", { name: "dates in the cart" }).click();
    await page.getByRole("list", { name: "Grocery items", exact: true }).getByRole("checkbox", { name: "dates in the cart" }).click();
    await page.getByRole("button", { name: "List actions" }).click();
    await page.getByRole("button", { name: "Move checked items to the cart (1)" }).click();
    await page.getByRole("button", { name: "In the cart (4)" }).click();
    await expectCartInEveryView(page, ["dates", "apples", "bread", "cheese"]);
    await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
    await page.reload();
    await page.getByRole("button", { name: "In the cart (4)" }).click();
    await expectCartInEveryView(page, ["dates", "apples", "bread", "cheese"]);
  });

  test("a quick add checked offline takes its place in the cart by the device's time", async ({ page, context, request }) => {
    const list = await shoppingList(request, "apples\nbread");
    await page.goto(`/groceries/${list.id}`);
    await expect(page.getByRole("checkbox", { name: "apples in the cart" })).toBeVisible();
    await context.setOffline(true);
    await page.getByRole("textbox", { name: "Quick add" }).fill("milk");
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await page.getByRole("checkbox", { name: "milk in the cart" }).click();
    await checkElsewhere(request, list, "bread");
    await page.getByRole("checkbox", { name: "apples in the cart" }).click();
    await context.setOffline(false);
    await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
    await expect(page.getByRole("checkbox", { name: "milk in the cart" })).toBeChecked();
    await page.getByRole("button", { name: "List actions" }).click();
    await page.getByRole("button", { name: "Move checked items to the cart (3)" }).click();
    await page.getByRole("button", { name: "In the cart (3)" }).click();
    await expectCartInEveryView(page, ["apples", "bread", "milk"]);
  });
});
