import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { dragByHandle, dragByKeyboard } from "./drag";
import { test } from "./own-server";

type Item = { name: string; amount?: number; checked: boolean };

async function listWith(request: APIRequestContext, text: string) {
  const { id } = await (await request.post("/api/grocery-lists", { data: { name: "Desk list" } })).json() as { id: number };
  expect((await request.post(`/api/grocery-lists/${id}/items`, { data: { text } })).ok()).toBeTruthy();
  return id;
}
const serverItems = async (request: APIRequestContext, id: number) => (await (await request.get(`/api/grocery-lists/${id}`)).json() as { items: Item[] }).items;
const serverOrder = async (request: APIRequestContext, id: number) => (await serverItems(request, id)).map((item) => item.name);
const items = (page: Page) => page.getByRole("list", { name: "Grocery items", exact: true });

test("grocery items are checked, edited and removed with the mouse", async ({ page, request }) => {
  const id = await listWith(request, "2 apples\nbread");
  await page.goto(`/groceries/${id}`);
  const apples = page.getByRole("checkbox", { name: "apples in the cart", exact: true });
  await apples.click();
  await expect(apples).toBeChecked();
  await expect.poll(async () => (await serverItems(request, id)).find((item) => item.name === "apples")?.checked).toBe(true);

  await items(page).getByRole("button", { name: "Edit amount for apples", exact: true }).click();
  await page.getByRole("textbox", { name: "Amount", exact: true }).fill("5");
  await page.getByRole("textbox", { name: "Name", exact: true }).fill("pears");
  await page.getByRole("button", { name: "Done", exact: true }).click();
  await expect.poll(async () => (await serverItems(request, id)).find((item) => item.name === "pears")?.amount).toBe(5);

  await items(page).getByRole("button", { name: "bread", exact: true }).click();
  await page.getByRole("button", { name: "Remove", exact: true }).click();
  await expect(page.getByText("Item removed")).toBeVisible();
  await expect.poll(() => serverOrder(request, id)).toEqual(["pears"]);
});

test("grocery items are checked, edited and removed with the keyboard alone", async ({ page, request }) => {
  const id = await listWith(request, "2 apples\nbread");
  await page.goto(`/groceries/${id}`);
  const apples = page.getByRole("checkbox", { name: "apples in the cart", exact: true });
  await apples.press("Space");
  await expect(apples).toBeChecked();

  await items(page).getByRole("button", { name: "apples", exact: true }).press("Enter");
  await expect(page.getByRole("textbox", { name: "Name", exact: true })).toBeFocused();
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("pears");
  await page.keyboard.press("Enter");
  await expect(items(page).getByRole("button", { name: "pears", exact: true })).toBeVisible();

  await items(page).getByRole("button", { name: "bread", exact: true }).press("Enter");
  for (const name of ["Amount", "Unit"]) {
    await page.keyboard.press("Tab");
    await expect(page.getByLabel(name, { exact: true })).toBeFocused();
  }
  await page.keyboard.press("Tab");
  await expect(page.getByRole("button", { name: "Remove", exact: true })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.getByText("Item removed")).toBeVisible();
  await expect.poll(() => serverOrder(request, id)).toEqual(["pears"]);
});

test("grocery items are reordered by their handles, without holding first", async ({ page, request }) => {
  const id = await listWith(request, "apples\nbread\ncheese");
  await page.goto(`/groceries/${id}`);
  await page.getByRole("tab", { name: "Custom", exact: true }).click();
  const handle = (name: string) => page.getByRole("button", { name: `Reorder ${name}`, exact: true });
  await dragByHandle(page, handle("cheese"), handle("apples"));
  await expect.poll(() => serverOrder(request, id)).toEqual(["cheese", "apples", "bread"]);
  await dragByKeyboard(page, handle("cheese"), "ArrowDown");
  await expect.poll(() => serverOrder(request, id)).toEqual(["apples", "cheese", "bread"]);
});
