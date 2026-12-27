import { violations } from "./axe";
import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";

async function fillFood(page: Page, sheet: string, food: { name?: string; calories: string; protein: string; carbs: string; fat: string; barcode?: string }) {
  const dialog = page.getByRole("dialog", { name: sheet });
  if (food.name !== undefined) await dialog.getByLabel("Food name").fill(food.name);
  await dialog.getByLabel("Calories").fill(food.calories);
  await dialog.getByLabel("Protein").fill(food.protein);
  await dialog.getByLabel("Carbs").fill(food.carbs);
  await dialog.getByLabel("Fat").fill(food.fat);
  if (food.barcode !== undefined) await dialog.getByLabel("Barcode (optional)").fill(food.barcode);
  return dialog;
}

test("the Food library creates, edits, searches and deletes Foods on the device", async ({ page, request }) => {
  await request.post("/api/foods", { data: { name: "Ser żółty", basis: "g", macros: { calories: 350, protein: 26, carbs: 1, fat: 27 } } });

  await page.goto("/");
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Foods" }).click();
  await expect(page).toHaveURL(/\/food-library$/);
  await expect(page.getByRole("heading", { name: "Foods", level: 1 })).toBeVisible();

  // Create a food by hand, with a barcode and a portion.
  await page.getByRole("button", { name: "New food" }).click();
  const create = await fillFood(page, "New food", { name: "Płatki owsiane", calories: "372", protein: "13.5", carbs: "58.7", fat: "7", barcode: "5900259000002" });
  await create.getByRole("button", { name: "Add portion" }).click();
  await create.getByLabel("Portion 1 name").fill("łyżka");
  await create.getByLabel("Portion 1 amount (g)").fill("10");
  expect(await violations(page, "[role=dialog]")).toEqual([]);
  await create.getByRole("button", { name: "Create food" }).click();
  await expect(create).toBeHidden();
  const list = page.getByRole("list", { name: "Foods" });
  await expect(list.getByRole("listitem")).toHaveText([/^Płatki owsiane372 kcal per 100 g/, /^Ser żółty350 kcal per 100 g/]);

  // A barcode belongs to one food only.
  await page.getByRole("button", { name: "New food" }).click();
  const milk = await fillFood(page, "New food", { name: "Mleko", calories: "46", protein: "3.4", carbs: "4.8", fat: "1.5", barcode: "05900259000002" });
  await milk.getByRole("combobox", { name: "Macros are given" }).click();
  await page.getByRole("option", { name: "per 100 ml" }).click();
  await milk.getByRole("button", { name: "Create food" }).click();
  await expect(milk.getByText("Płatki owsiane already has this barcode.")).toBeVisible();
  await expect(milk.getByLabel("Barcode (optional)")).toHaveAttribute("aria-invalid", "true");
  await milk.getByLabel("Barcode (optional)").fill("");
  await milk.getByRole("button", { name: "Create food" }).click();
  await expect(milk).toBeHidden();
  await expect(list.getByRole("button", { name: "Mleko" })).toHaveAccessibleDescription("46 kcal per 100 ml");

  // Edit: portion names are unique ignoring case, and amounts are positive.
  await list.getByRole("button", { name: /^Płatki owsiane/ }).click();
  const edit = page.getByRole("dialog", { name: "Edit food" });
  await expect(edit.getByLabel("Barcode (optional)")).toHaveValue("05900259000002");
  await expect(edit.getByLabel("Portion 1 name")).toHaveValue("łyżka");
  await edit.getByLabel("Food name").fill("Płatki owsiane górskie");
  await edit.getByRole("button", { name: "Add portion" }).click();
  await edit.getByLabel("Portion 2 name").fill("ŁYŻKA");
  await edit.getByLabel("Portion 2 amount (g)").fill("0");
  await edit.getByRole("button", { name: "Save food" }).click();
  await expect(edit.getByText("There is already a portion named ŁYŻKA.")).toBeVisible();
  await expect(edit.getByText("Enter an amount above 0.")).toBeVisible();
  await edit.getByLabel("Portion 2 name").fill("szklanka");
  await edit.getByLabel("Portion 2 amount (g)").fill("90");
  await edit.getByRole("button", { name: "Save food" }).click();
  await expect(edit).toBeHidden();
  await list.getByRole("button", { name: /^Płatki owsiane górskie/ }).click();
  await expect(edit.getByLabel("Portion 2 name")).toHaveValue("szklanka");
  await expect(edit.getByLabel("Portion 2 amount (g)")).toHaveValue("90");
  await edit.getByRole("button", { name: "Cancel" }).first().click();

  // Search ignores case and diacritics and matches each word as a prefix.
  const search = page.getByRole("searchbox", { name: "Search foods" });
  await search.fill("ZOLTY");
  await expect(list.getByRole("button")).toHaveText([/^Ser żółty/]);
  await search.fill("gor plat");
  await expect(list.getByRole("button")).toHaveText([/^Płatki owsiane górskie/]);
  await search.fill("ryż");
  await expect(page.getByText("No foods match.")).toBeVisible();
  await search.fill("");
  await expect(list.getByRole("button")).toHaveCount(3);

  // Delete asks first, then just deletes.
  await list.getByRole("button", { name: /^Mleko/ }).click();
  await edit.getByRole("button", { name: "Delete food" }).click();
  await page.getByRole("dialog", { name: "Delete food" }).getByRole("button", { name: "Delete food" }).click();
  await expect(edit).toBeHidden();
  await expect(list.getByRole("button")).toHaveText([/^Płatki owsiane górskie/, /^Ser żółty/]);
  await page.reload();
  await expect(list.getByRole("button")).toHaveCount(2);
});

test("a food changed elsewhere keeps what was typed and offers the latest version", async ({ page, request }) => {
  const kefir = { name: "Kefir", basis: "ml", macros: { calories: 50, protein: 3, carbs: 5, fat: 2 } };
  const { id, revision } = await (await request.post("/api/foods", { data: kefir })).json() as { id: number; revision: number };
  await page.goto("/food-library");
  const list = page.getByRole("list", { name: "Foods" });
  await list.getByRole("button", { name: /^Kefir/ }).click();
  const edit = page.getByRole("dialog", { name: "Edit food" });
  await edit.getByLabel("Food name").fill("Kefir naturalny");
  const newer = { ...kefir, revision, macros: { ...kefir.macros, protein: 3.4 }, portions: [{ name: "szklanka", amount: 250 }] };
  expect((await request.put(`/api/foods/${id}`, { data: newer })).ok()).toBeTruthy();

  // Saving again is refused too: nothing overwrites the newer version unseen.
  for (let attempt = 0; attempt < 2; attempt++) {
    const refused = page.waitForResponse((response) => response.request().method() === "PUT");
    await edit.getByRole("button", { name: "Save food" }).click();
    expect((await refused).status()).toBe(409);
    await expect(edit.getByRole("alert")).toContainText("This food changed elsewhere, so your changes weren't saved.");
    await expect(edit.getByLabel("Food name")).toHaveValue("Kefir naturalny");
  }
  expect(await (await request.get(`/api/foods/${id}`)).json()).toMatchObject({ name: "Kefir", macros: { protein: 3.4 } });
  expect(await violations(page, "[role=dialog]")).toEqual([]);

  await edit.getByRole("button", { name: "Show the latest version" }).click();
  await expect(edit.getByLabel("Food name")).toHaveValue("Kefir");
  await expect(edit.getByLabel("Protein")).toHaveValue("3.4");
  await expect(edit.getByLabel("Portion 1 name")).toHaveValue("szklanka");
  await expect(edit.getByRole("alert")).toBeHidden();

  await edit.getByLabel("Food name").fill("Kefir naturalny");
  await edit.getByRole("button", { name: "Save food" }).click();
  await expect(edit).toBeHidden();
  await expect(list.getByRole("button", { name: /^Kefir naturalny/ })).toBeVisible();
  expect(await (await request.get(`/api/foods/${id}`)).json()).toMatchObject({ name: "Kefir naturalny", macros: { protein: 3.4 } });
});

test("a food changed elsewhere stays as typed when the latest version can't be loaded", async ({ page, request }) => {
  const kefir = { name: "Kefir", basis: "ml", macros: { calories: 50, protein: 3, carbs: 5, fat: 2 } };
  const { id } = await (await request.post("/api/foods", { data: kefir })).json() as { id: number };
  await page.goto("/food-library");
  await page.getByRole("list", { name: "Foods" }).getByRole("button", { name: /^Kefir/ }).click();
  const edit = page.getByRole("dialog", { name: "Edit food" });
  await edit.getByLabel("Food name").fill("Kefir naturalny");
  await request.put(`/api/foods/${id}`, { data: { ...kefir, revision: 1, name: "Kefir 2%" } });
  // The save has to be refused before the food goes, or it finds no food at all.
  const refused = page.waitForResponse((response) => response.request().method() === "PUT");
  await edit.getByRole("button", { name: "Save food" }).click();
  expect((await refused).status()).toBe(409);
  await request.delete(`/api/foods/${id}`);

  await edit.getByRole("button", { name: "Show the latest version" }).click();

  await expect(edit.getByText("There is no such food.")).toBeVisible();
  await expect(edit.getByLabel("Food name")).toHaveValue("Kefir naturalny");
});

test.describe("with a Catalog", () => {
  test.use({ catalog: true });

  test("the Food library searches only Foods, leaving out the Catalog", async ({ page, request }) => {
    await request.post("/api/foods", { data: { name: "Ser żółty domowy", basis: "g", macros: { calories: 300, protein: 20, carbs: 2, fat: 24 } } });

    await page.goto("/food-library");
    const search = page.getByRole("searchbox", { name: "Search foods" });
    const mine = page.getByRole("list", { name: "Foods" });

    await search.fill("zolty ser");
    await expect(mine.getByRole("button")).toHaveText([/^Ser żółty domowy/]);
    await search.fill("gouda");
    await expect(page.getByText("No foods match.")).toBeVisible();
    await expect(page.getByRole("list", { name: "Catalog products" })).toHaveCount(0);
    await expect(page.getByText("From the Catalog")).toHaveCount(0);
    await expect(page.getByText("No Catalog is installed", { exact: false })).toHaveCount(0);
    expect(await violations(page)).toEqual([]);
  });

  test("the Food library says which Foods came from the Catalog", async ({ page, request }) => {
    await request.post("/api/recipes", { data: { name: "Owsianka", ingredients: [{ amount: 60, unit: "g", name: "Płatki", catalogKey: "off:5900000000004" }] } });
    await request.post("/api/foods", { data: { name: "Ser żółty domowy", basis: "g", macros: { calories: 300, protein: 20, carbs: 2, fat: 24 } } });

    await page.goto("/food-library");
    const mine = page.getByRole("list", { name: "Foods" });

    await expect(mine.getByRole("button", { name: "Płatki owsiane górskie" })).toHaveAccessibleDescription(/from the Catalog/);
    await expect(mine.getByRole("button", { name: "Ser żółty domowy" })).not.toHaveAccessibleDescription(/Catalog/);
  });
});
