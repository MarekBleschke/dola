import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

const names = Array.from({ length: 30 }, (_, index) => `item ${String(index + 1).padStart(2, "0")}`);

async function longList(request: APIRequestContext, checked: string[] = []) {
  const { id } = await (await request.post("/api/grocery-lists", { data: { name: "Long list" } })).json() as { id: number };
  expect((await request.post(`/api/grocery-lists/${id}/items`, { data: { text: names.join("\n") } })).ok()).toBeTruthy();
  const items = (await (await request.get(`/api/grocery-lists/${id}`)).json() as { items: { id: number; name: string }[] }).items;
  const checks = items.filter(item => checked.includes(item.name)).map(item => ({ id: item.id, checked: true }));
  if (checks.length) expect((await request.put(`/api/grocery-lists/${id}/checks`, { data: { checks } })).ok()).toBeTruthy();
  return id;
}
const scrollToEnd = (page: Page) => page.getByText("item 30").scrollIntoViewIfNeeded();

test("quick add stays in reach at the end of a long list", async ({ page, request }) => {
  await page.goto(`/groceries/${await longList(request)}`);
  await scrollToEnd(page);

  const quickAdd = page.getByRole("textbox", { name: "Quick add" });
  await expect(quickAdd).toBeInViewport();
  await quickAdd.fill("cheese");
  await quickAdd.press("Enter");
  await expect(quickAdd).toHaveValue("");
  await expect(page.getByText("cheese")).toBeVisible();
});

test("checked items move to the cart from the end of a long list", async ({ page, request }) => {
  await page.goto(`/groceries/${await longList(request, ["item 03", "item 20"])}`);
  await scrollToEnd(page);

  const toCart = page.getByRole("button", { name: "Move 2 checked to the cart" });
  await expect(toCart).toBeInViewport();
  await toCart.click();
  await expect(page.getByRole("button", { name: "In the cart (2)" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Move 0 checked to the cart" })).toBeDisabled();
});

test("select mode starts from the end of a long list and its controls stay in reach", async ({ page, request }) => {
  await page.goto(`/groceries/${await longList(request)}`);
  await page.getByRole("button", { name: "List actions" }).click();
  const menu = page.getByRole("dialog", { name: "List actions" });
  await expect(menu.getByRole("button", { name: "Select", exact: true })).toHaveCount(0);
  await menu.getByRole("button", { name: "Cancel", exact: true }).click();
  await scrollToEnd(page);

  await page.getByRole("button", { name: "Select items" }).click();
  const toolbar = page.getByRole("toolbar", { name: "Selection" });
  await expect(toolbar).toContainText("0 selected");
  await scrollToEnd(page);
  await page.getByRole("button", { name: "Select item 30" }).click();
  await expect(toolbar).toContainText("1 selected");
  await expect(toolbar).toBeInViewport();
  await expect(toolbar.getByRole("button", { name: "Top" })).toBeInViewport();

  await toolbar.getByRole("button", { name: "Done" }).click();
  await expect(toolbar).toBeHidden();
  await expect(page.getByRole("textbox", { name: "Quick add" })).toBeInViewport();
});
