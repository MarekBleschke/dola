import { expect, type APIRequestContext } from "@playwright/test";
import { test } from "./own-server";

async function chili(request: APIRequestContext) {
  return await (await request.post("/api/recipes", { data: { name: "Chili", servings: 4, tags: ["dinner"], ingredients: [{ name: "Beans", amount: 400, unit: "g" }, { name: "Lime", amount: 2 }] } })).json() as { id: number };
}
async function newList(request: APIRequestContext, name: string) {
  return await (await request.post("/api/grocery-lists", { data: { name } })).json() as { id: number };
}
async function savedItems(request: APIRequestContext, id: number) {
  const { items } = await (await request.get(`/api/grocery-lists/${id}`)).json() as { items: { name: string; amount?: number; shares: unknown[] }[] };
  return items.map(({ name, amount, shares }) => ({ name, amount, shares }));
}

test.describe("device", () => {
  test("a recipe is added to a grocery list offline, for the servings asked for, under its own By recipe heading", async ({ page, context, request }) => {
    await chili(request);
    const list = await newList(request, "Trip shop");
    await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "100g beans" } });
    await page.goto("/groceries");
    await expect.poll(() => page.evaluate(async () => !!(await caches.match("/api/recipe-groceries")))).toBe(true);
    await page.getByRole("link", { name: /Trip shop/ }).click();
    await expect(page.getByRole("checkbox", { name: "beans in the cart" })).toBeVisible();

    await context.setOffline(true);
    await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
    await page.getByRole("button", { name: "List actions" }).click();
    await page.getByRole("button", { name: "Add a recipe", exact: true }).click();
    const sheet = page.getByRole("dialog", { name: "Add a recipe" });
    await sheet.getByRole("searchbox", { name: "Search recipes" }).fill("chi");
    await sheet.getByRole("button", { name: /Chili/ }).click();
    const servings = sheet.getByLabel("Servings");
    await expect(servings).toHaveValue("4");
    await servings.fill("0");
    await sheet.getByRole("button", { name: "Add to list" }).click();
    await expect(sheet).toContainText("Enter servings above 0.");
    await servings.fill("2");
    await sheet.getByRole("button", { name: "Add to list" }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await page.getByRole("tab", { name: "By recipe" }).click();
    const group = page.getByRole("list", { name: "Chili grocery items" });
    await expect(group).toContainText("200 g of 300 g");
    await expect(group).toContainText("lime");

    await context.setOffline(false);
    await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved", { timeout: 15_000 });
    expect(await savedItems(request, list.id)).toEqual([
      { name: "beans", amount: 300, shares: [{ recipeName: "Chili", planName: "", amount: 200 }] },
      { name: "lime", amount: 1, shares: [{ recipeName: "Chili", planName: "", amount: 1 }] },
    ]);
    await expect(group).toContainText("200 g of 300 g");
  });

  test("a recipe's page adds it to a new list named after it, or to an existing one", async ({ page, request }) => {
    const recipe = await chili(request);
    const list = await newList(request, "Saturday shop");
    await page.goto(`/recipes/${recipe.id}`);
    await page.getByRole("button", { name: "Add to grocery list" }).click();
    const sheet = page.getByRole("dialog", { name: "Add to grocery list" });
    await sheet.getByRole("button", { name: "New list", exact: true }).click();
    await expect(page).toHaveURL(/\/groceries\/\d+$/);
    await expect(page.getByRole("heading", { name: "Chili", exact: true })).toBeVisible();
    await expect(page.getByRole("list", { name: "Grocery items" })).toContainText("400 g");

    await page.goto(`/recipes/${recipe.id}`);
    await page.getByRole("button", { name: "Add to grocery list" }).click();
    await sheet.getByLabel("Servings").fill("1");
    await sheet.getByRole("button", { name: "Add to existing list" }).click();
    await sheet.getByRole("button", { name: "Saturday shop" }).click();
    await expect(page).toHaveURL(new RegExp(`/groceries/${list.id}$`));
    await expect(page.getByRole("list", { name: "Grocery items" })).toContainText("100 g");
  });
});
