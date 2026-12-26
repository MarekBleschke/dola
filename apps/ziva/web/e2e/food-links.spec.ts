import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";

const oats = { name: "Oats", basis: "g", macros: { calories: 380, protein: 13, carbs: 60, fat: 7 }, portions: [] };

async function saveIngredients(page: Page) {
  const sheet = page.getByRole("dialog", { name: "Ingredients" });
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();
}

test("a pasted ingredient whose name counted before counts with the same food, and Don't count sticks", async ({ page, request }) => {
  const food = await (await request.post("/api/foods", { data: oats })).json() as { id: number };
  await request.post("/api/recipes", { data: { name: "Porridge", ingredients: [{ amount: 100, unit: "g", name: "oats", foodId: food.id }] } });
  const recipe = await (await request.post("/api/recipes", { data: { name: "Flapjack", ingredients: [{ amount: 50, unit: "g", name: "butter" }] } })).json() as { id: number };

  await page.goto(`/recipes/${recipe.id}`);
  const macros = page.getByRole("region", { name: "Macros per serving" });
  await expect(macros).toContainText("0 of 1 ingredients counted");
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  const sheet = page.getByRole("dialog", { name: "Ingredients" });
  await sheet.getByRole("button", { name: "Paste a list" }).click();
  await sheet.getByRole("textbox", { name: "List text" }).fill("200g OATS\n2tbsp golden syrup");
  await sheet.getByRole("button", { name: "Preview" }).click();
  await sheet.getByRole("button", { name: "Add 2 ingredients" }).click();
  await saveIngredients(page);

  // 200 g of oats at 380 kcal per 100 g; butter and syrup match no food.
  await expect(macros).toContainText("760 kcal");
  await expect(macros).toContainText("1 of 3 ingredients counted");
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  const oatsRow = sheet.getByRole("listitem").nth(1);
  await expect(oatsRow.getByLabel("Ingredient name")).toHaveValue("OATS");
  await oatsRow.getByRole("button", { name: /^≈ 760 kcal/ }).click();
  await page.getByRole("dialog", { name: "Swap the food for OATS" }).getByRole("button", { name: "Don't count" }).click();
  await expect(oatsRow.getByText("kcal")).toHaveCount(0);
  await saveIngredients(page);
  await expect(macros).toContainText("0 of 3 ingredients counted");

  const saved = await (await request.get(`/api/recipes/${recipe.id}`)).json() as { ingredients: { name: string; food?: unknown }[] };
  expect(saved.ingredients.map((row) => [row.name, row.food !== undefined])).toEqual([["butter", false], ["OATS", false], ["golden syrup", false]]);
});

test("Don't count sticks on a row picked in this edit, though its name counted before", async ({ page, request }) => {
  const food = await (await request.post("/api/foods", { data: oats })).json() as { id: number };
  await request.post("/api/recipes", { data: { name: "Porridge", ingredients: [{ amount: 100, unit: "g", name: "Oats", foodId: food.id }] } });
  const recipe = await (await request.post("/api/recipes", { data: { name: "Granola" } })).json() as { id: number };

  await page.goto(`/recipes/${recipe.id}`);
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  const sheet = page.getByRole("dialog", { name: "Ingredients" });
  await sheet.getByRole("button", { name: "Add ingredient" }).click();
  const search = page.getByRole("dialog", { name: "Add ingredient" });
  await search.getByLabel("Search foods").fill("oats");
  await search.getByRole("list", { name: "Foods" }).getByRole("button", { name: /^Oats/ }).click();
  await expect(search).toBeHidden();
  await page.keyboard.type("60");
  await sheet.getByRole("button", { name: /^≈ 228 kcal/ }).click();
  await page.getByRole("dialog", { name: "Swap the food for Oats" }).getByRole("button", { name: "Don't count" }).click();
  await expect(sheet.getByText("kcal")).toHaveCount(0);
  await saveIngredients(page);

  await expect(page.getByRole("region", { name: "Macros per serving" })).toContainText("0 of 1 ingredients counted");
  const saved = await (await request.get(`/api/recipes/${recipe.id}`)).json() as { ingredients: { name: string; food?: unknown }[] };
  expect(saved.ingredients.map((row) => [row.name, row.food !== undefined])).toEqual([["Oats", false]]);
});

test("deleting a food says how many recipes use it, then unlinks their ingredients", async ({ page, request }) => {
  const food = await (await request.post("/api/foods", { data: oats })).json() as { id: number };
  const ids: number[] = [];
  for (const name of ["Porridge", "Granola"]) {
    const created = await request.post("/api/recipes", { data: { name, ingredients: [{ amount: 100, unit: "g", name: "oats", foodId: food.id }, { amount: 1, unit: "pinch", name: "salt" }] } });
    ids.push((await created.json() as { id: number }).id);
  }

  await page.goto(`/recipes/${ids[0]}`);
  const macros = page.getByRole("region", { name: "Macros per serving" });
  await expect(macros).toContainText("1 of 2 ingredients counted");

  await page.goto("/food-library");
  await page.getByRole("list", { name: "Foods" }).getByRole("button", { name: /^Oats/ }).click();
  const edit = page.getByRole("dialog", { name: "Edit food" });
  await edit.getByRole("button", { name: "Delete food" }).click();
  const confirm = page.getByRole("dialog", { name: "Delete food" });
  await expect(confirm).toContainText("2 recipes use it. Their ingredients keep their names but are unlinked, so their computed macros change.");
  await confirm.getByRole("button", { name: "Delete food" }).click();
  await expect(edit).toBeHidden();
  await expect(page.getByRole("list", { name: "Foods" })).toHaveCount(0);

  await page.goto(`/recipes/${ids[0]}`);
  await expect(macros).toContainText("Unknown");
  await expect(macros).toContainText("0 of 2 ingredients counted");
  await expect(page.getByRole("list", { name: "Ingredients" }).getByRole("listitem")).toHaveText(["100 g oats", "1 pinch salt"]);

  // A deleted food is forgotten: oats in a new recipe stays unlinked.
  const fresh = await (await request.post("/api/recipes", { data: { name: "Muesli", ingredients: [{ amount: 50, unit: "g", name: "Oats" }] } })).json() as { ingredients: { food?: unknown }[] };
  expect(fresh.ingredients.map((row) => row.food)).toEqual([undefined]);
});
