import { expect, type Page } from "@playwright/test";
import { shoppingList, shoppingListText as expected } from "./list-text";
import { test } from "./own-server";

type List = { id: number; items: { id: number; name: string }[] };

// The clipboard is replaced so the test reads exactly what was copied. A
// clipboard that refuses shows the reason instead. Sharing is turned off so
// these tests see the same actions whatever the test browser offers.
test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "share", { configurable: true, value: undefined });
    const copied: string[] = [];
    Object.assign(window, { copied });
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: {
      writeText: (text: string) => localStorage.getItem("refuse-copy")
        ? Promise.reject(new DOMException("Write permission denied.", "NotAllowedError"))
        : (copied.push(text), Promise.resolve()),
    } });
  });
});

const copied = (page: Page) => page.evaluate(() => (window as unknown as { copied: string[] }).copied.at(-1));

test.describe("on the device", () => {
  test("Copy list copies the list as text in the view mode shown", async ({ page, request }) => {
    const list = await shoppingList(request);
    await page.goto(`/groceries/${list.id}`);
    for (const view of Object.keys(expected)) {
      await page.getByRole("tab", { name: view }).click();
      await page.getByRole("button", { name: "List actions" }).click();
      await page.getByRole("button", { name: "Copy list", exact: true }).click();
      await expect(page.getByRole("status").filter({ hasText: "List copied" })).toBeVisible();
      expect(await copied(page), view).toBe(expected[view]);
      await page.getByRole("button", { name: "Cancel", exact: true }).click();
    }

  });

  test("Copy list shows why copying failed, and is disabled for an empty list", async ({ page, request }) => {
    const list = await shoppingList(request);
    await page.goto(`/groceries/${list.id}`);
    await page.evaluate(() => localStorage.setItem("refuse-copy", "1"));
    await page.getByRole("button", { name: "List actions" }).click();
    await page.getByRole("button", { name: "Copy list", exact: true }).click();
    await expect(page.getByRole("alert")).toContainText("Write permission denied.");

    const empty = await (await request.post("/api/grocery-lists", { data: { name: "Empty" } })).json() as List;
    await page.goto(`/groceries/${empty.id}`);
    await page.getByRole("button", { name: "List actions" }).click();
    await expect(page.getByRole("button", { name: "Copy list", exact: true })).toBeDisabled();
    await expect(page.getByText("The list has no items to copy.")).toBeVisible();
  });
});
