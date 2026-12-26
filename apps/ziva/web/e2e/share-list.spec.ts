import { expect, type Page } from "@playwright/test";
import { shoppingList as listInEachView, shoppingListText } from "./list-text";
import { test } from "./own-server";

type List = { id: number; items: { id: number; name: string }[] };
type Shared = { title?: string; text?: string };

// The share sheet is replaced so the test reads exactly what was shared. Setting
// "share-outcome" makes it act as if the person closed the sheet ("cancel") or
// the browser refused ("refuse").
test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    const shared: unknown[] = [];
    Object.assign(window, { shared });
    Object.defineProperty(navigator, "canShare", { configurable: true, value: (data: { text?: string }) => typeof data?.text === "string" });
    Object.defineProperty(navigator, "share", { configurable: true, value: (data: unknown) => {
      const outcome = localStorage.getItem("share-outcome");
      if (outcome === "cancel") return Promise.reject(new DOMException("Share canceled.", "AbortError"));
      if (outcome === "refuse") return Promise.reject(new DOMException("Sharing isn't allowed here.", "NotAllowedError"));
      shared.push(data);
      return Promise.resolve();
    } });
  });
});

const lastShared = (page: Page) => page.evaluate(() => (window as unknown as { shared: Shared[] }).shared.at(-1));
const sharedCount = (page: Page) => page.evaluate(() => (window as unknown as { shared: Shared[] }).shared.length);

async function shoppingList(page: Page) {
  const created = await (await page.request.post("/api/grocery-lists", { data: { name: "Corner shop" } })).json() as List;
  for (const text of ["milk", "bread"]) {
    await page.request.post(`/api/grocery-lists/${created.id}/items`, { data: { text } });
  }
  return created;
}

test.describe("on the device", () => {
  test("Share list shares the list's text in the view mode shown, with its name as the title", async ({ page, request }) => {
    const list = await listInEachView(request);
    await page.goto(`/groceries/${list.id}`);
    for (const view of Object.keys(shoppingListText)) {
      await page.getByRole("tab", { name: view }).click();
      await page.getByRole("button", { name: "List actions" }).click();
      await page.getByRole("button", { name: "Share list", exact: true }).click();
      await expect.poll(() => lastShared(page), view).toEqual({ title: "Corner shop", text: shoppingListText[view] });
      await expect(page.getByRole("alert")).toHaveCount(0);
      await page.getByRole("button", { name: "Cancel", exact: true }).click();
    }
  });

  test("closing the share sheet shows nothing, and other failures show their reason", async ({ page }) => {
    const list = await shoppingList(page);
    await page.goto(`/groceries/${list.id}`);
    await page.evaluate(() => localStorage.setItem("share-outcome", "cancel"));
    await page.getByRole("button", { name: "List actions" }).click();
    await page.getByRole("button", { name: "Share list", exact: true }).click();
    await expect(page.getByRole("button", { name: "Share list", exact: true })).toBeEnabled();
    await expect(page.getByRole("alert")).toHaveCount(0);
    expect(await sharedCount(page)).toBe(0);

    await page.evaluate(() => localStorage.setItem("share-outcome", "refuse"));
    await page.getByRole("button", { name: "Share list", exact: true }).click();
    await expect(page.getByRole("alert")).toContainText("Sharing isn't allowed here.");
  });

  test("Share list is disabled with a reason for an empty list", async ({ page }) => {
    const empty = await (await page.request.post("/api/grocery-lists", { data: { name: "Empty" } })).json() as List;
    await page.goto(`/groceries/${empty.id}`);
    await page.getByRole("button", { name: "List actions" }).click();
    await expect(page.getByRole("button", { name: "Share list", exact: true })).toBeDisabled();
    await expect(page.getByText("The list has no items to share or copy.")).toBeVisible();
  });

  test("Share list is hidden when the browser can't share text", async ({ page }) => {
    await page.addInitScript(() => {
      Object.defineProperty(navigator, "share", { configurable: true, value: undefined });
      Object.defineProperty(navigator, "canShare", { configurable: true, value: undefined });
    });
    const list = await shoppingList(page);
    await page.goto(`/groceries/${list.id}`);
    await page.getByRole("button", { name: "List actions" }).click();
    await expect(page.getByRole("button", { name: "Copy list", exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Share list", exact: true })).toHaveCount(0);
  });
});
