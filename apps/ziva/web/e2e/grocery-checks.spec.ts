import { expect } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan } from "./plans";

test("checks are shared, moving to the cart is remembered and a finished list can be deleted", async ({ page, browser, request, baseURL }) => {
  const recipe = await request.post("/api/recipes", { data: { name: "Breakfast", servings: 1, ingredients: [{ name: "Milk", amount: 200, unit: "ml" }, { name: "Oats", amount: 50, unit: "g" }] } });
  const recipeID = (await recipe.json() as { id: number }).id;
  const plan = await createPlan(request, "Shopping");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: recipeID, servings: 1 }] }] });
  const created = await request.post("/api/grocery-lists", { data: { planId: plan.id } });
  const list = await created.json() as { id: number };
  const path = `/groceries/${list.id}`;
  const second = await browser.newContext({ baseURL });
  try {
    const other = await second.newPage();
    await page.goto(path);
    await other.goto(path);
    const milk = page.getByRole("checkbox", { name: "milk in the cart" });
    await expect(milk).not.toBeChecked();
    const target = await milk.boundingBox();
    expect(target?.width).toBeGreaterThanOrEqual(40);
    expect(target?.height).toBeGreaterThanOrEqual(40);
    await page.getByText("milk", { exact: true }).click();
    await page.getByRole("textbox", { name: "Name", exact: true }).press("Escape");
    await expect(milk).not.toBeChecked();
    await milk.click();
    await expect(milk).toBeChecked();
    await expect(other.getByRole("checkbox", { name: "milk in the cart" })).toBeChecked();
    await page.getByRole("button", { name: "List actions" }).click();
    await expect(page.getByRole("button", { name: "Move checked items to the cart (1)" })).toBeEnabled();
    await page.getByRole("button", { name: "Move checked items to the cart (1)" }).click();
    await expect(milk).not.toBeVisible();
    await page.reload();
    await expect(milk).not.toBeVisible();
    // Items checked after a move stay in the list until the next move.
    const oats = page.getByRole("checkbox", { name: "oats in the cart" });
    await oats.click();
    await expect(oats).toBeChecked();
    await expect(page.getByRole("list", { name: "Grocery items" }).getByRole("checkbox", { name: "oats in the cart" })).toBeVisible();
    await page.getByRole("button", { name: "In the cart (1)" }).click();
    await expect(milk).toBeChecked();
    await expect(page.getByRole("list", { name: "In the cart" }).getByRole("checkbox", { name: "milk in the cart" })).toBeVisible();
    // Unchecking in the cart puts the item back in the list.
    await milk.click();
    await expect(milk).not.toBeChecked();
    await expect(page.getByRole("button", { name: /In the cart/ })).not.toBeVisible();
    await expect(page.getByRole("list", { name: "Grocery items" }).getByRole("checkbox", { name: "milk in the cart" })).toBeVisible();
    await oats.click();
    await expect(oats).not.toBeChecked();
    await page.getByRole("button", { name: "List actions" }).click();
    await expect(page.getByRole("button", { name: "Move checked items to the cart (0)" })).toBeDisabled();
    await page.getByRole("button", { name: "Cancel" }).click();
    // A right swipe starts on the checkbox too; its synthetic click must not toggle twice.
    const row = page.getByRole("listitem").filter({ has: milk });
    const box = await row.boundingBox();
    if (!box) throw new Error("missing grocery row");
    await page.mouse.move(box.x + 12, box.y + 25);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width * 0.5, box.y + 27, { steps: 8 });
    await page.mouse.up();
    await expect(milk).toBeChecked();
    await expect(page.getByRole("list", { name: "Grocery items" }).getByRole("checkbox", { name: "milk in the cart" })).toBeVisible();
    await oats.click();
    await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries", exact: true }).click();
    await expect(page.getByRole("link", { name: /Shopping/ })).toContainText("0 of 2 to buy");
    await page.getByRole("link", { name: /Shopping/ }).click();
    await page.getByRole("button", { name: "Done, delete list" }).click();
    await page.getByRole("button", { name: "Keep list" }).click();
    await expect(page.getByRole("button", { name: "Done, delete list" })).toBeVisible();
    await page.getByRole("button", { name: "Done, delete list" }).click();
    await expect(page.getByText(/^Delete “Shopping.*” and all its items\?$/)).toBeVisible();
    await page.getByRole("button", { name: "Confirm delete" }).click();
    await expect(page).toHaveURL(/\/groceries$/);
    await expect(page.getByText("No grocery lists yet.")).toBeVisible();
  } finally { await second.close(); }
});
