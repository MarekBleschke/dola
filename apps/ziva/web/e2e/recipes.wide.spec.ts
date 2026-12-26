import { expect } from "@playwright/test";
import { dragByHandle, dragByKeyboard } from "./drag";
import { test } from "./own-server";

test("a recipe's basics and ingredients are edited with a mouse and keyboard", async ({ page, request }) => {
  const { id } = await (await request.post("/api/recipes", { data: { name: "Soup", servings: 2, ingredients: [{ name: "salt", amount: 1 }] } })).json() as { id: number };
  await page.goto(`/recipes/${id}`);

  await page.getByRole("button", { name: "Edit basics", exact: true }).click();
  const basics = page.getByRole("dialog", { name: "Basics", exact: true });
  await basics.getByLabel("Recipe name").fill("Lentil soup");
  await page.keyboard.press("Tab");
  await expect(basics.getByLabel("Servings", { exact: true })).toBeFocused();
  await page.keyboard.type("4");
  await basics.getByLabel("Tags").fill("soup, vegan");
  await basics.getByRole("button", { name: "Save", exact: true }).click();
  await expect(basics).toBeHidden();
  await expect(page.getByRole("heading", { name: "Lentil soup", exact: true })).toBeVisible();
  await expect(page.getByText("4 servings", { exact: true })).toBeVisible();
  await expect(page.getByRole("list", { name: "Tags" }).getByRole("listitem")).toHaveText(["soup", "vegan"]);

  await page.getByRole("button", { name: "Edit ingredients", exact: true }).click();
  const ingredients = page.getByRole("dialog", { name: "Ingredients", exact: true });
  const names = ingredients.getByRole("textbox", { name: "Ingredient name", exact: true });
  for (const [index, line] of ["500g lentils", "2 lemons"].entries()) {
    await ingredients.getByLabel("Quick add").fill(line);
    await page.keyboard.press("Enter");
    await expect(names).toHaveCount(index + 2);
  }
  await ingredients.getByRole("button", { name: "Remove ingredient" }).first().click();
  const handles = ingredients.getByRole("button", { name: "Reorder ingredient" });
  await dragByHandle(page, handles.last(), handles.first());
  await expect(names.first()).toHaveValue("lemons");
  await dragByKeyboard(page, handles.first(), "ArrowDown");
  await expect(names.first()).toHaveValue("lentils");
  await ingredients.getByRole("textbox", { name: "Amount", exact: true }).last().fill("3");
  await ingredients.getByRole("button", { name: "Save", exact: true }).press("Enter");
  await expect(ingredients).toBeHidden();
  await expect(page.getByRole("list", { name: "Ingredients" }).getByRole("listitem")).toHaveText(["500 g lentils", "3 lemons"]);
});

test("the recipe draft stays open after an outside click and Escape restores focus", async ({ page, request }) => {
  const { id } = await (await request.post("/api/recipes", { data: { name: "Tomato soup", servings: 2 } })).json() as { id: number };
  await page.goto(`/recipes/${id}`);
  const edit = page.getByRole("button", { name: "Edit basics", exact: true });
  await edit.click();
  const basics = page.getByRole("dialog", { name: "Basics", exact: true });
  await basics.getByLabel("Recipe name").fill("Lentil soup");
  await page.mouse.click(10, 10);
  await expect(basics.getByLabel("Recipe name")).toHaveValue("Lentil soup");
  await page.keyboard.press("Escape");
  await expect(basics).toBeHidden();
  await expect(edit).toBeFocused();
  await expect(page.getByRole("heading", { name: "Tomato soup", exact: true })).toBeVisible();
});
