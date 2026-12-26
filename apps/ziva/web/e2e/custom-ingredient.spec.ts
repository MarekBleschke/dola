import AxeBuilder from "@axe-core/playwright";
import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

// On the device too, a custom ingredient with macros becomes a new food when the
// recipe is saved, and its name remembers it; one without them is a plain
// ingredient.

function custom(page: Page) {
  return page.getByRole("dialog", { name: "Custom ingredient" });
}

async function foodNames(request: APIRequestContext) {
  const foods = await (await request.get("/api/foods")).json() as { name: string }[];
  return foods.map(({ name }) => name);
}

test("a custom ingredient with macros counts once saved, and its name finds its food again", async ({ page, request }) => {
  const { id } = await (await request.post("/api/recipes", { data: { name: "Jajecznica" } })).json();
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  const sheet = page.getByRole("dialog", { name: "Ingredients" });

  async function expectIngredientFieldsOnOneRow(editor: ReturnType<typeof custom>) {
    const [amount, unit, name] = await Promise.all(["Amount", "Unit", "Ingredient name"].map(label => editor.getByLabel(label, { exact: true }).boundingBox()));
    if (!amount || !unit || !name) throw new Error("Ingredient fields must be visible");
    expect([unit.y, name.y]).toEqual([amount.y, amount.y]);
    expect(amount.x).toBeLessThan(unit.x);
    expect(unit.x).toBeLessThan(name.x);
    expect(name.x + name.width).toBeLessThanOrEqual(320);
  }

  await sheet.getByRole("button", { name: "Custom", exact: true }).click();
  await expectIngredientFieldsOnOneRow(custom(page));
  await custom(page).getByLabel("Ingredient name").fill("Jajko");
  await custom(page).getByLabel("Amount").fill("2");
  await custom(page).getByLabel("Unit").fill("szt");
  await custom(page).getByLabel("Grams in one szt").fill("50");
  for (const [label, value] of ([["Calories", "140"], ["Protein", "12.5"], ["Carbs", "0.7"], ["Fat", "9.7"]] as const)) {
    await custom(page).getByLabel(label).fill(value);
  }
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await custom(page).getByRole("button", { name: "Add", exact: true }).click();
  await expect(custom(page)).toBeHidden();
  await expect(sheet.getByLabel("Ingredient name")).toHaveValue("Jajko");
  await expectIngredientFieldsOnOneRow(sheet);
  expect(await foodNames(request)).toEqual([]);

  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();
  const macros = page.getByRole("region", { name: "Macros per serving" });
  await expect(macros).toContainText("1 of 1 ingredients counted");
  await expect(macros).toContainText("140 kcal");
  expect(await foodNames(request)).toEqual(["Jajko"]);

  // Typed in another recipe, the name counts with the new food.
  const other = await request.post("/api/recipes", { data: { name: "Sałatka", ingredients: [{ amount: 1, unit: "szt", name: "jajko" }] } });
  expect((await other.json()).computed.macros.calories).toBe(70);
});

type CustomMacros = { Calories: string; Protein: string; Carbs: string; Fat: string };

const eggMacros: CustomMacros = { Calories: "140", Protein: "12.5", Carbs: "0.7", Fat: "9.7" };

async function addCustom(page: Page, name: string, amount: string, unit: string, macros?: CustomMacros) {
  await page.getByRole("dialog", { name: "Ingredients" }).getByRole("button", { name: "Custom", exact: true }).click();
  await custom(page).getByLabel("Ingredient name").fill(name);
  await custom(page).getByLabel("Amount").fill(amount);
  await custom(page).getByLabel("Unit").fill(unit);
  for (const [label, value] of Object.entries(macros ?? {})) {
    await custom(page).getByLabel(label).fill(value);
  }
  await custom(page).getByRole("button", { name: "Add", exact: true }).click();
  await expect(custom(page)).toBeHidden();
}

async function editIngredients(page: Page, request: APIRequestContext) {
  const { id } = await (await request.post("/api/recipes", { data: { name: "Jajecznica" } })).json() as { id: number };
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  return id;
}

async function saveIngredients(page: Page) {
  const sheet = page.getByRole("dialog", { name: "Ingredients" });
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();
}

test("a custom food in a unit without its grams is not counted, and says why", async ({ page, request }) => {
  await editIngredients(page, request);

  await addCustom(page, "Jajko", "2", "szt", eggMacros);
  await saveIngredients(page);

  await expect(page.getByRole("list", { name: "Ingredients" })).toContainText("Jajko is per 100 g and has no portion called szt, so this ingredient isn't counted.");
  await expect(page.getByRole("region", { name: "Macros per serving" })).toContainText("0 of 1 ingredients counted");
  expect(await foodNames(request)).toEqual(["Jajko"]);
});

test("a custom ingredient without macros is a plain ingredient", async ({ page, request }) => {
  const id = await editIngredients(page, request);

  await addCustom(page, "Sól", "2", "g");
  await saveIngredients(page);

  await expect(page.getByRole("list", { name: "Ingredients" }).getByRole("listitem")).toHaveText(["2 g Sól"]);
  await expect(page.getByRole("region", { name: "Macros per serving" })).toContainText("0 of 1 ingredients counted");
  expect(await foodNames(request)).toEqual([]);
  const recipe = await (await request.get(`/api/recipes/${id}`)).json() as { ingredients: { food?: unknown }[] };
  expect(recipe.ingredients.map((ingredient) => ingredient.food)).toEqual([undefined]);
});

test("a custom ingredient in an edit that isn't saved makes no food", async ({ page, request }) => {
  const id = await editIngredients(page, request);

  await addCustom(page, "Jajko", "100", "g", eggMacros);
  const sheet = page.getByRole("dialog", { name: "Ingredients" });
  await expect(sheet.getByLabel("Ingredient name")).toHaveValue("Jajko");
  await sheet.getByRole("button", { name: "Cancel" }).click();
  await expect(sheet).toBeHidden();

  expect(await foodNames(request)).toEqual([]);
  const recipe = await (await request.get(`/api/recipes/${id}`)).json() as { ingredients: unknown[] };
  expect(recipe.ingredients).toEqual([]);
});

test("custom macros are all four or none, and Enter adds the ingredient rather than saving the recipe", async ({ page, request }) => {
  await editIngredients(page, request);
  const sheet = page.getByRole("dialog", { name: "Ingredients" });
  await sheet.getByRole("button", { name: "Custom", exact: true }).click();
  await custom(page).getByLabel("Ingredient name").fill("Mleko");
  await custom(page).getByLabel("Amount").fill("200");
  await custom(page).getByLabel("Unit").fill("ml");
  await expect(custom(page).getByRole("group", { name: "Macros per 100 ml" })).toBeVisible();
  await expect(custom(page).getByText(/Grams in one/)).toBeHidden();
  await custom(page).getByLabel("Calories").fill("60");
  await custom(page).getByRole("button", { name: "Add", exact: true }).click();
  await expect(custom(page).getByLabel("Protein")).toHaveAccessibleDescription("Enter all four, or none.");
  await custom(page).getByRole("button", { name: "Cancel" }).click();
  await expect(custom(page)).toBeHidden();
  await expect(sheet.getByLabel("Ingredient name")).toHaveCount(0);

  await sheet.getByRole("button", { name: "Custom", exact: true }).click();
  await custom(page).getByLabel("Ingredient name").fill("Mleko");
  await custom(page).getByLabel("Ingredient name").press("Enter");
  await expect(custom(page)).toBeHidden();
  await expect(sheet.getByLabel("Ingredient name")).toHaveValue("Mleko");
  await expect(sheet).toBeVisible();
  expect(await foodNames(request)).toEqual([]);
});
