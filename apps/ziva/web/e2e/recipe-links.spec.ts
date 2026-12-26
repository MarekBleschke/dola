import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";

// The Catalog fixture supplies products to swap in; the decoder reads whatever
// code the test sets, as in barcode.spec.ts.
test.use({ catalog: true, permissions: ["camera"], launchOptions: { args: ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"] } });

declare global {
  interface Window {
    __code: string | null;
  }
}

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    window.__code = null;
    window.__zivaDecoder = { detect: async () => window.__code };
  });
});

const oats = { name: "Oats", basis: "g", barcode: "5900259000002", macros: { calories: 380, protein: 13, carbs: 60, fat: 7 }, portions: [{ name: "łyżka", amount: 10 }] };

function swap(page: Page, called: string) {
  return page.getByRole("dialog", { name: `Swap the food for ${called}` });
}

function row(page: Page, index: number) {
  return page.getByRole("dialog", { name: "Ingredients" }).getByRole("list", { name: "Ingredients" }).getByRole("listitem").nth(index);
}

async function save(page: Page) {
  const sheet = page.getByRole("dialog", { name: "Ingredients" });
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();
}

test("rows show their kcal as typed or why they don't count, and swap by search or scan, or stop counting", async ({ page, request }) => {
  const food = await (await request.post("/api/foods", { data: oats })).json() as { id: number };
  const created = await request.post("/api/recipes", { data: { name: "Porridge", servings: 2, ingredients: [
    { amount: 200, unit: "g", name: "oats", foodId: food.id },
    { amount: 250, unit: "ml", name: "milk" },
    { amount: 1, unit: "pinch", name: "salt" },
  ] } });
  const { id } = await created.json();
  await page.goto(`/recipes/${id}`);
  const macros = page.getByRole("region", { name: "Macros per serving" });
  await expect(macros).toContainText("380 kcal");
  await expect(macros).toContainText("1 of 3 ingredients counted");

  // A counted row shows its kcal, following the amount and portions; a row with no food shows nothing.
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  const sheet = page.getByRole("dialog", { name: "Ingredients" });
  await expect(row(page, 0).getByRole("button", { name: /^≈ 760 kcal/ })).toBeVisible();
  await row(page, 0).getByLabel("Unit").fill("łyżka");
  await row(page, 0).getByLabel("Amount", { exact: true }).fill("3");
  await expect(row(page, 0).getByRole("button", { name: /^≈ 114 kcal/ })).toBeVisible();
  await expect(row(page, 1).getByText("kcal")).toHaveCount(0);

  // ml of a food per 100 g shows the warning; tapping it searches for another food.
  await row(page, 0).getByLabel("Unit").fill("ml");
  await row(page, 0).getByLabel("Amount", { exact: true }).fill("250");
  await row(page, 0).getByRole("button", { name: "Oats is per 100 g and has no portion called ml, so this ingredient isn't counted." }).click();
  await swap(page, "oats").getByLabel("Search foods").fill("mleko");
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await swap(page, "oats").getByRole("list", { name: "Catalog products" }).getByRole("button", { name: /Mleko łaciate/ }).click();
  await expect(swap(page, "oats")).toBeHidden();

  // The pick renames the row: 250 ml at 60 kcal per 100 ml.
  await expect(row(page, 0).getByLabel("Ingredient name")).toHaveValue("Mleko łaciate 3,2%");
  await expect(row(page, 0).getByRole("button", { name: /^≈ 150 kcal/ })).toBeVisible();
  await expect(sheet).not.toContainText(/link/i);
  await save(page);
  await expect(macros).toContainText("75 kcal");
  await expect(macros).toContainText("1 of 3 ingredients counted");

  // Scanning swaps too: the barcode finds the Oats Food, per 100 g, so ml doesn't count.
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  await row(page, 0).getByRole("button", { name: /^≈ 150 kcal/ }).click();
  await swap(page, "Mleko łaciate 3,2%").getByRole("button", { name: "Scan barcode" }).click();
  const camera = page.getByRole("dialog", { name: "Scan barcode" });
  await expect(camera).toBeVisible();
  await page.evaluate(() => { window.__code = "5900259000002"; });
  await expect(camera).toBeHidden();
  await expect(swap(page, "Mleko łaciate 3,2%")).toBeHidden();
  await expect(row(page, 0).getByLabel("Ingredient name")).toHaveValue("Oats");
  await expect(row(page, 0).getByRole("button", { name: "Oats is per 100 g and has no portion called ml, so this ingredient isn't counted." })).toBeVisible();
  await save(page);
  const ingredients = page.getByRole("list", { name: "Ingredients" });
  await expect(ingredients.getByRole("listitem").first()).toContainText("Oats is per 100 g and has no portion called ml, so this ingredient isn't counted.");
  await expect(macros).toContainText("0 of 3 ingredients counted");

  // Don't count drops the food and keeps the name.
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  await row(page, 0).getByRole("button", { name: /isn't counted/ }).click();
  await swap(page, "Oats").getByRole("button", { name: "Don't count" }).click();
  await expect(swap(page, "Oats")).toBeHidden();
  await expect(row(page, 0).getByText(/kcal|counted/)).toHaveCount(0);
  await save(page);
  await expect(ingredients).not.toContainText("isn't counted");
  const recipe = await (await request.get(`/api/recipes/${id}`)).json();
  expect(recipe.ingredients.map((ingredient: { name: string; food?: unknown }) => [ingredient.name, ingredient.food !== undefined])).toEqual([["Oats", false], ["milk", false], ["salt", false]]);
});

test("an override shows beside the computed macros, and restoring discards it", async ({ page, request }) => {
  const food = await (await request.post("/api/foods", { data: oats })).json();
  const created = await request.post("/api/recipes", { data: { name: "Oat bowl", servings: 1, ingredients: [{ amount: 100, unit: "g", name: "oats", foodId: food.id }] } });
  const { id } = await created.json();
  await page.goto(`/recipes/${id}`);
  const macros = page.getByRole("region", { name: "Macros per serving" });
  await expect(macros).toContainText("380 kcal");
  await expect(macros).toContainText("1 of 1 ingredients counted");

  await page.getByRole("button", { name: "Edit basics" }).click();
  const basics = page.getByRole("dialog", { name: "Basics" });
  await basics.getByLabel("Calories").fill("500");
  await basics.getByLabel("Protein").fill("20");
  await basics.getByLabel("Fat").fill("10");
  await basics.getByLabel("Carbs").fill("70");
  await basics.getByRole("button", { name: "Save", exact: true }).click();
  await expect(basics).toBeHidden();
  await expect(macros).toContainText("500 kcal");
  await expect(macros).toContainText("Typed by hand");
  await expect(macros.getByRole("group", { name: "Computed from ingredients" })).toContainText("380 kcal");

  await page.getByRole("button", { name: "Edit basics" }).click();
  await expect(basics.getByRole("group", { name: "Computed from ingredients" })).toContainText("380 kcal");
  await basics.getByRole("button", { name: "Restore computed macros" }).click();
  await expect(basics.getByLabel("Calories")).toHaveValue("");
  await basics.getByRole("button", { name: "Save", exact: true }).click();
  await expect(basics).toBeHidden();
  await expect(macros).toContainText("380 kcal");
  await expect(macros).not.toContainText("500 kcal");
  await expect(macros).not.toContainText("Typed by hand");
  const recipe = await (await request.get(`/api/recipes/${id}`)).json();
  expect(recipe.macroOverride).toBeNull();
});
