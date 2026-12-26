import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";

// The share sheet and the clipboard are replaced so the test reads exactly what
// was shared or copied.
test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    const shared: unknown[] = [];
    const copied: string[] = [];
    Object.assign(window, { shared, copied });
    Object.defineProperty(navigator, "canShare", { configurable: true, value: (data: { text?: string }) => typeof data?.text === "string" });
    Object.defineProperty(navigator, "share", { configurable: true, value: (data: unknown) => (shared.push(data), Promise.resolve()) });
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: (text: string) => (copied.push(text), Promise.resolve()) } });
  });
});

const lastShared = (page: Page) => page.evaluate(() => (window as unknown as { shared: unknown[] }).shared.at(-1));
const lastCopied = (page: Page) => page.evaluate(() => (window as unknown as { copied: string[] }).copied.at(-1));

async function quickAdd(page: Page, text: string) {
  await page.getByRole("textbox", { name: "Quick add" }).fill(text);
  await page.getByRole("button", { name: "Add", exact: true }).click();
}

test("sharing and copying offline count waiting checks and waiting adds", async ({ page, context }) => {
  const created = await (await page.request.post("/api/grocery-lists", { data: { name: "Corner shop" } })).json() as { id: number };
  await page.request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "milk\nbread\neggs" } });
  await page.goto(`/groceries/${created.id}`);
  await expect(page.getByRole("checkbox", { name: "milk in the cart", exact: true })).toBeVisible();
  await page.getByRole("tab", { name: "A–Z" }).click();

  await context.setOffline(true);
  await quickAdd(page, "500ml oat milk");
  await quickAdd(page, "tea");
  await page.getByRole("checkbox", { name: "tea in the cart" }).click();
  await page.getByRole("checkbox", { name: "milk in the cart", exact: true }).click();
  await expect(page.getByRole("status", { name: "Sync status" })).toContainText("3 changes waiting");

  const text = [
    "Corner shop",
    "",
    "- 500ml oat milk",
    "- bread",
    "- eggs",
    "",
    "In the cart",
    "- [x] milk",
    "- [x] tea",
  ].join("\n");
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Share list", exact: true }).click();
  await expect.poll(() => lastShared(page)).toEqual({ title: "Corner shop", text });
  await page.getByRole("button", { name: "Copy list", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "List copied." })).toBeVisible();
  expect(await lastCopied(page)).toBe(text);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("a list whose only items are waiting adds can be shared and copied", async ({ page, context }) => {
  const created = await (await page.request.post("/api/grocery-lists", { data: { name: "Empty shop" } })).json() as { id: number };
  await page.goto(`/groceries/${created.id}`);
  await expect(page.getByText("Your list is empty.")).toBeVisible();

  await context.setOffline(true);
  await quickAdd(page, "2 lemons");
  await page.getByRole("button", { name: "List actions" }).click();
  await expect(page.getByText("The list has no items to share or copy.")).toHaveCount(0);
  await page.getByRole("button", { name: "Copy list", exact: true }).click();
  await expect.poll(() => lastCopied(page)).toBe("Empty shop\n\n- 2 lemons");
  await page.getByRole("button", { name: "Share list", exact: true }).click();
  await expect.poll(() => lastShared(page)).toEqual({ title: "Empty shop", text: "Empty shop\n\n- 2 lemons" });
});
