import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

type Item = { id: number; name: string; amount?: number; checked: boolean; position: number };
async function serverItems(request: APIRequestContext, id: number): Promise<Item[]> {
  return (await (await request.get(`/api/grocery-lists/${id}`)).json()).items;
}
// Each item's name, amount and check, in the Custom order.
const state = (items: Item[]) => [...items].sort((a, b) => a.position - b.position).map((item) => [item.name, item.amount, item.checked]);
async function setAmount(page: Page, name: string, amount: string) {
  await page.getByRole("button", { name: `Edit amount for ${name}` }).click();
  const field = page.getByRole("textbox", { name: "Amount", exact: true });
  await field.fill(amount);
  await field.press("Enter");
  await expect(page.getByRole("button", { name: `Edit amount for ${name}` })).toContainText(amount);
}
const check = (page: Page, name: string) => page.getByRole("checkbox", { name: `${name} in the cart` }).click();

test("many changes made offline to the same items reach the server in a few requests and end as the device showed", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Long trip" } })).json() as { id: number };
  const id = created.id;
  expect((await request.post(`/api/grocery-lists/${id}/items`, { data: { text: "1 apples\nbread\ncheese\ndates" } })).ok()).toBe(true);
  await page.goto(`/groceries/${id}`);
  await expect(page.getByRole("checkbox", { name: "dates in the cart" })).toBeVisible();
  await page.evaluate(() => navigator.serviceWorker.ready);
  await context.setOffline(true);
  const strip = page.getByRole("status", { name: "Offline status" });
  await expect(strip).toBeVisible();

  await check(page, "apples");
  await setAmount(page, "apples", "3");
  await check(page, "bread");
  await setAmount(page, "apples", "4");
  await check(page, "apples");
  await setAmount(page, "apples", "5");
  await check(page, "cheese");
  await page.getByRole("button", { name: "Select items", exact: true }).click();
  await page.getByRole("button", { name: "Select dates" }).click();
  const toolbar = page.getByRole("toolbar", { name: "Selection" });
  for (const place of ["Top", "Bottom", "Top"]) await toolbar.getByRole("button", { name: place }).click();
  await toolbar.getByRole("button", { name: "Done" }).click();
  await expect(strip).toContainText("9 changes waiting");

  const writes: string[] = [];
  await context.route(`**/api/grocery-lists/${id}/**`, async (route) => {
    if (route.request().method() !== "GET") writes.push(new URL(route.request().url()).pathname.split("/").at(-1) ?? "");
    await route.continue();
  });
  await context.setOffline(false);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  // Nine waiting changes (the uncheck of apples replaced its check) go in four
  // requests: the amount edits of apples on either side of its uncheck, one
  // check write and one move.
  expect(writes).toEqual(["item-changes", "checks", "item-changes", "moves"]);
  expect(state(await serverItems(request, id))).toEqual([
    ["dates", undefined, false], ["apples", 5, false], ["bread", undefined, true], ["cheese", undefined, true],
  ]);
  await expect(page.getByRole("button", { name: "Edit amount for apples" })).toContainText("5");
  await expect(page.getByRole("checkbox", { name: "apples in the cart" })).toHaveAttribute("aria-checked", "false");
  await expect(page.getByRole("checkbox", { name: "bread in the cart" })).toHaveAttribute("aria-checked", "true");
});
