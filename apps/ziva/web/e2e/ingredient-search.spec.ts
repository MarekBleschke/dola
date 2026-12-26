import AxeBuilder from "@axe-core/playwright";
import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

// The device adds ingredients by search or scan, from Foods or the Catalog
// fixture; the decoder reads whatever code the test sets, as in
// barcode.spec.ts.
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

const milk = { name: "Mleko 2%", basis: "ml", macros: { calories: 50, protein: 3.4, carbs: 4.8, fat: 2 }, portions: [] };

function search(page: Page) {
  return page.getByRole("dialog", { name: "Add ingredient" });
}

test("the scanner keeps an ingredient search open and returns focus to its opener", async ({ page, request }) => {
  const { id } = await (await request.post("/api/recipes", { data: { name: "Kanapki" } })).json();
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  await page.getByRole("dialog", { name: "Ingredients" }).getByRole("button", { name: "Add ingredient" }).click();
  const scan = search(page).getByRole("button", { name: "Scan barcode" });
  await scan.click();
  const scanner = page.getByRole("dialog", { name: "Scan barcode" });
  await expect(scanner).toBeFocused();
  await page.touchscreen.tap(4, 4);
  await expect(scanner).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(scanner).toBeHidden();
  await expect(search(page)).toBeVisible();
  await expect(scan).toBeFocused();
});

async function foodNames(request: APIRequestContext) {
  const foods = await (await request.get("/api/foods")).json() as { name: string }[];
  return foods.map(({ name }) => name);
}

test("search and scan add rows named after a Food or a Catalog product, ready for their amounts", async ({ page, request }) => {
  await request.post("/api/foods", { data: milk });
  const { id } = await (await request.post("/api/recipes", { data: { name: "Kanapki", servings: 2 } })).json();
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  const sheet = page.getByRole("dialog", { name: "Ingredients" });

  // A Food per 100 ml, by search.
  await sheet.getByRole("button", { name: "Add ingredient" }).click();
  await search(page).getByLabel("Search foods").fill("mleko");
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await search(page).getByRole("list", { name: "Foods" }).getByRole("button", { name: /^Mleko 2%/ }).click();
  await expect(search(page)).toBeHidden();
  await expect(sheet.getByLabel("Ingredient name")).toHaveValue("Mleko 2%");
  await expect(sheet.getByLabel("Unit")).toHaveValue("ml");
  await expect(sheet.getByLabel("Amount")).toBeFocused();
  await page.keyboard.type("100");

  // A Catalog product by its barcode, named with its brand.
  await sheet.getByRole("button", { name: "Add ingredient" }).click();
  await search(page).getByRole("button", { name: "Scan barcode" }).click();
  const camera = page.getByRole("dialog", { name: "Scan barcode" });
  await expect(camera).toBeVisible();
  await page.evaluate(() => { window.__code = "5901234123457"; });
  await expect(camera).toBeHidden();
  await expect(search(page)).toBeHidden();
  await expect(sheet.getByLabel("Ingredient name").nth(1)).toHaveValue("Ser żółty Gouda (Mlekovita)");
  await expect(sheet.getByLabel("Unit").nth(1)).toHaveValue("g");
  await expect(sheet.getByLabel("Amount").nth(1)).toBeFocused();
  await page.keyboard.type("40");

  // Until the save, the product is not a food.
  expect(await foodNames(request)).toEqual(["Mleko 2%"]);
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();

  // 50 kcal of milk and 140 of cheese, over 2 servings.
  const macros = page.getByRole("region", { name: "Macros per serving" });
  await expect(macros).toContainText("2 of 2 ingredients counted");
  await expect(macros).toContainText("95 kcal");
  expect(await foodNames(request)).toEqual(["Mleko 2%", "Ser żółty Gouda (Mlekovita)"]);
});

test("a Catalog product picked by search becomes one food, however often the recipe is saved", async ({ page, request }) => {
  const { id } = await (await request.post("/api/recipes", { data: { name: "Owsianka" } })).json();
  await page.goto(`/recipes/${id}`);
  const sheet = page.getByRole("dialog", { name: "Ingredients" });
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  await sheet.getByRole("button", { name: "Add ingredient" }).click();
  await search(page).getByLabel("Search foods").fill("mleko");
  await search(page).getByRole("list", { name: "Catalog products" }).getByRole("button", { name: /Mleko łaciate/ }).click();
  await expect(sheet.getByLabel("Ingredient name")).toHaveValue("Mleko łaciate 3,2%");
  await expect(sheet.getByLabel("Unit")).toHaveValue("ml");
  for (const amount of ["250", "300"]) {
    await sheet.getByLabel("Amount").fill(amount);
    await sheet.getByRole("button", { name: "Save", exact: true }).click();
    await expect(sheet).toBeHidden();
    await expect(page.getByText("1 of 1 ingredients counted")).toBeVisible();
    expect(await foodNames(request)).toEqual(["Mleko łaciate 3,2%"]);
    await page.getByRole("button", { name: "Edit ingredients" }).click();
  }
});

test("a basic food's portions count in a recipe", async ({ page, request }) => {
  const { id } = await (await request.post("/api/recipes", { data: { name: "Jajecznica" } })).json();
  await page.goto(`/recipes/${id}`);
  const sheet = page.getByRole("dialog", { name: "Ingredients" });
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  await sheet.getByRole("button", { name: "Add ingredient" }).click();
  await search(page).getByLabel("Search foods").fill("jajka");
  await search(page).getByRole("list", { name: "Catalog products" }).getByRole("button", { name: /^Jajko/ }).click();
  await sheet.getByLabel("Amount").fill("3");
  const portions = sheet.getByRole("group", { name: "Portions" }).getByRole("button");
  await expect(portions).toHaveText(["szt", "duża szt"]);
  await portions.filter({ hasText: "duża" }).click();
  await expect(sheet.getByLabel("Unit")).toHaveValue("duża szt");
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();
  await expect(page.getByText("1 of 1 ingredients counted")).toBeVisible();
});

test.describe("without a Catalog", () => {
  test.use({ catalog: false });

  test("search covers only Foods and says so", async ({ page, request }) => {
    await request.post("/api/foods", { data: milk });
    const { id } = await (await request.post("/api/recipes", { data: { name: "Owsianka" } })).json();
    await page.goto(`/recipes/${id}`);
    await page.getByRole("button", { name: "Edit ingredients" }).click();
    await page.getByRole("button", { name: "Add ingredient" }).click();
    await search(page).getByLabel("Search foods").fill("mleko");
    await expect(search(page).getByText("No Catalog is installed, so search covers only your foods.")).toBeVisible();
    await expect(search(page).getByRole("list", { name: "Foods" }).getByRole("button", { name: /^Mleko 2%/ })).toBeVisible();
  });
});
