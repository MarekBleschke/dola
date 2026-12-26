import { expect, type Locator } from "@playwright/test";
import { liftOver } from "./drag";
import { test } from "./own-server";
import { createPlan } from "./plans";

async function boxOf(locator: Locator) {
  const box = await locator.boundingBox();
  if (!box) throw new Error("the element must be visible");
  return box;
}
// What a control looks like, to compare it at rest and under the mouse.
const background = (control: Locator) => control.evaluate((element) => getComputedStyle(element).backgroundColor);

test("a sheet shows as a centred dialog", async ({ page, request }) => {
  const plan = await createPlan(request, "Centred");
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  const box = await boxOf(page.getByRole("dialog"));
  expect(Math.abs(box.x + box.width / 2 - 1280 / 2)).toBeLessThan(2);
  expect(Math.abs(box.y + box.height / 2 - 720 / 2)).toBeLessThan(2);
  expect(box.width).toBeLessThan(640);
});

test("Esc closes a sheet however it was opened, and puts the focus back", async ({ page, request }) => {
  const plan = await createPlan(request, "Escapable");
  await page.goto(`/plans/${plan.id}`);
  const sheet = page.getByRole("dialog");
  const actions = page.getByRole("button", { name: "Plan actions", exact: true });
  await actions.click();
  await page.keyboard.press("Escape");
  await expect(sheet).toBeHidden();
  await expect(actions).toBeFocused();

  // One sheet opens the next, taking away the button that had the focus.
  await actions.press("Enter");
  await sheet.getByRole("button", { name: "Delete", exact: true }).click();
  await expect(sheet).toHaveAccessibleName("Delete this plan?");
  await page.keyboard.press("Escape");
  await expect(sheet).toBeHidden();
  await expect(actions).toBeFocused();
});

test("Esc closes only the top sheet, and not while an ingredient is being moved", async ({ page, request }) => {
  const { id } = await (await request.post("/api/recipes", { data: { name: "Soup", ingredients: [{ name: "Salt", amount: 1 }, { name: "Leek", amount: 2 }] } })).json() as { id: number };
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Edit ingredients", exact: true }).click();
  const ingredients = page.getByRole("dialog", { name: "Ingredients", exact: true });
  await ingredients.getByRole("button", { name: "Add ingredient", exact: true }).click();
  const search = page.getByRole("dialog", { name: "Add ingredient", exact: true });
  await expect(search).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(search).toBeHidden();
  await expect(ingredients).toBeVisible();

  await ingredients.getByRole("button", { name: "Reorder ingredient" }).first().press("Space");
  await expect(page.locator('[id^="DndLiveRegion-"]').filter({ hasText: /Picked up|was moved over/ })).toBeAttached();
  await page.evaluate(() => new Promise((resolve) => setTimeout(resolve, 50)));
  await page.keyboard.press("Escape");
  await expect(page.locator('[id^="DndLiveRegion-"]').filter({ hasText: "cancelled" })).toBeAttached();
  await expect(ingredients).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(ingredients).toBeHidden();
});

test("Esc while the mouse drags an ingredient cancels the drag and keeps the sheet with its edits", async ({ page, request }) => {
  const { id } = await (await request.post("/api/recipes", { data: { name: "Soup", ingredients: [{ name: "Salt", amount: 1 }, { name: "Leek", amount: 2 }] } })).json() as { id: number };
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Edit ingredients", exact: true }).click();
  const ingredients = page.getByRole("dialog", { name: "Ingredients", exact: true });
  const names = ingredients.getByRole("textbox", { name: "Ingredient name", exact: true });
  await names.first().fill("Pepper");
  const handles = ingredients.getByRole("button", { name: "Reorder ingredient" });
  await liftOver(page, handles.first(), handles.last());
  const announcement = page.locator('[id^="DndLiveRegion-"]');
  await expect(announcement).toContainText("Pepper at position 2 of 2.");
  await page.keyboard.press("Escape");
  await expect(announcement).toContainText("cancelled");
  await page.mouse.up();
  await expect(names.first()).toHaveValue("Pepper");
  await expect(names.last()).toHaveValue("Leek");
  await page.keyboard.press("Escape");
  await expect(ingredients).toBeHidden();
});

test("the column widens on a large screen, with what is fixed to its bottom lined up", async ({ page, request, context }) => {
  const { id } = await (await request.post("/api/grocery-lists", { data: { name: "Aligned" } })).json() as { id: number };
  await request.post(`/api/grocery-lists/${id}/items`, { data: { text: "Apples\nBread" } });
  await page.goto(`/groceries/${id}`);
  const column = await boxOf(page.locator("main"));
  expect(column.width).toBe(768);
  const list = page.getByRole("list", { name: "Grocery items", exact: true });
  const content = await boxOf(list);
  expect(Math.abs(content.x + content.width / 2 - 1280 / 2)).toBeLessThan(2);

  await page.getByRole("button", { name: "Apples", exact: true }).click();
  await page.getByRole("button", { name: "Remove", exact: true }).click();
  const undo = await boxOf(page.getByRole("status").filter({ hasText: "Item removed" }));
  expect([undo.x, undo.width]).toEqual([content.x, content.width]);

  await context.setOffline(true);
  const retry = await boxOf(page.getByRole("status", { name: "Offline status" }).getByRole("button"));
  expect(Math.round(retry.x + retry.width)).toBe(Math.round(content.x + content.width));
});

test("controls show the mouse over them and the keyboard's focus on them", async ({ page, request }) => {
  const plan = await createPlan(request, "Pointed at");
  await page.goto(`/plans/${plan.id}`);
  for (const control of [page.getByRole("button", { name: "Plan actions", exact: true }), page.getByRole("tab", { name: "Days", exact: true })]) {
    await page.mouse.move(0, 0);
    const rest = await background(control);
    await control.hover();
    await expect.poll(() => background(control)).not.toBe(rest);
  }
  await page.keyboard.press("Tab");
  const focused = page.locator(":focus-visible");
  await expect(focused).toHaveCSS("outline-style", "solid");
  await expect(focused).toHaveCSS("outline-width", "2px");
});
