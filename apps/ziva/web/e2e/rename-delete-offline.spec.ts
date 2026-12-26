import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";

// Opens the list picker online and reloads it once the service worker is in
// charge, so that the worker keeps the reads the device needs offline.
async function openOnline(page: Page, path: string) {
  await page.goto(path);
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
}

test("a list renamed offline shows the name at once and the server has it on reconnect", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Sunday shop" } })).json() as { id: number };
  await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "Apples" } });
  await openOnline(page, "/groceries");
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("heading", { name: "Sunday shop" })).toBeVisible();
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Rename", exact: true }).click();
  const sheet = page.getByRole("dialog", { name: "Rename list" });
  await sheet.getByRole("textbox", { name: "List name" }).fill("Road trip");
  await sheet.getByRole("button", { name: "Save name" }).click();
  await expect(page.getByRole("heading", { name: "Road trip" })).toBeVisible();
  await expect(page.getByRole("status", { name: "Offline status" })).toContainText("1 change waiting");
  // The list picker shows the new name too, across a reload.
  await page.goto("/groceries");
  await expect(page.getByRole("link", { name: /Road trip/ })).toBeVisible();
  await expect(page.getByRole("link", { name: /Sunday shop/ })).toHaveCount(0);
  await context.setOffline(false);
  await expect.poll(async () => (await (await request.get(`/api/grocery-lists/${list.id}`)).json()).name).toBe("Road trip");
  await expect(page.getByRole("link", { name: /Road trip/ })).toBeVisible();
});

test("a list deleted offline is hidden on the device, across a reload, and deleted on reconnect whatever was added elsewhere", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Corner shop" } })).json() as { id: number };
  await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "Apples" } });
  const other = await (await request.post("/api/grocery-lists", { data: { name: "Market" } })).json() as { id: number };
  await openOnline(page, "/groceries");
  await expect(page.getByRole("link", { name: /Corner shop/ })).toBeVisible();
  await expect(page.getByRole("link", { name: /Market/ })).toBeVisible();
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("heading", { name: "Corner shop" })).toBeVisible();
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  // Done shopping: check the last item, then "Done, delete list".
  await page.getByRole("checkbox", { name: "Apples in the cart" }).click();
  await page.getByRole("button", { name: "Done, delete list" }).click();
  await page.getByRole("dialog", { name: "Delete list?" }).getByRole("button", { name: "Confirm delete" }).click();
  await expect(page).toHaveURL(/\/groceries$/);
  await expect(page.getByRole("link", { name: /Market/ })).toBeVisible();
  await expect(page.getByRole("link", { name: /Corner shop/ })).toHaveCount(0);
  // Meanwhile an item is added to the list elsewhere.
  expect((await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "Bread" } })).ok()).toBe(true);
  await page.reload();
  await expect(page.getByRole("link", { name: /Market/ })).toBeVisible();
  await expect(page.getByRole("link", { name: /Corner shop/ })).toHaveCount(0);
  await context.setOffline(false);
  await expect.poll(async () => (await request.get(`/api/grocery-lists/${list.id}`)).status()).toBe(404);
  await expect(page.getByRole("link", { name: /Market/ })).toBeVisible();
  expect((await request.get(`/api/grocery-lists/${other.id}`)).status()).toBe(200);
  await page.goto("/groceries");
  await expect(page.getByRole("link", { name: /Market/ })).toBeVisible();
  await expect(page.getByRole("link", { name: /Corner shop/ })).toHaveCount(0);
});

test("Delete list in the list actions works offline", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Old shop" } })).json() as { id: number };
  await openOnline(page, "/groceries");
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("heading", { name: "Old shop" })).toBeVisible();
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Delete list", exact: true }).click();
  await page.getByRole("dialog", { name: "Delete list?" }).getByRole("button", { name: "Confirm delete" }).click();
  await expect(page.getByText("No grocery lists yet.")).toBeVisible();
  await context.setOffline(false);
  await expect.poll(async () => (await request.get(`/api/grocery-lists/${list.id}`)).status()).toBe(404);
});
