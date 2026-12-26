import AxeBuilder from "@axe-core/playwright";
import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

// Saturday 5 December 2026, in the device's own time zone.
const today = new Date(2026, 11, 5, 9, 30);

// The camera is Chromium's fake one; the scanning test replaces the decoder.
test.use({ locale: "en-US", permissions: ["camera"], launchOptions: { args: ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"] } });

const oats = {
  name: "Płatki owsiane",
  basis: "g",
  barcode: "5900259000002",
  macros: { calories: 400, protein: 12, carbs: 60, fat: 8 },
  portions: [{ name: "łyżka", amount: 10 }, { name: "szklanka", amount: 80 }],
};

function mealType(page: Page, name: string) {
  return page.getByRole("region", { name });
}

test("a food entry copies its food: its amount and portion change from that copy, and editing the food leaves it alone", async ({ page, request }) => {
  const created = await request.post("/api/foods", { data: oats });
  const food = (await created.json()) as { id: number };
  await page.clock.setFixedTime(today);
  await page.goto("/intake");

  // Adding to a meal type opens the Food search.
  await mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" }).click();
  const add = page.getByRole("dialog", { name: "Add to Breakfast" });
  await add.getByRole("searchbox", { name: "Search foods" }).fill("płat");
  await add.getByRole("list", { name: "Foods" }).getByRole("button", { name: /^Płatki owsiane/ }).click();

  // The amount takes a decimal comma, in g or one of the food's portions, and the macros follow as I type.
  await expect(add.getByText("Płatki owsiane", { exact: true })).toBeVisible();
  await add.getByRole("combobox", { name: "Unit" }).click();
  await expect(page.getByRole("option")).toHaveText(["g", "łyżka (10 g)", "szklanka (80 g)"]);
  await page.getByRole("option", { name: /^szklanka\s\(/ }).click();
  await add.getByLabel("Amount").fill("1,5");
  await expect(add.getByRole("status")).toHaveText("480 kcal · P 14.4 · F 9.6 · C 72");
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await add.getByRole("button", { name: "Add entry" }).click();
  await expect(add).toBeHidden();

  const breakfast = mealType(page, "Breakfast");
  await expect(breakfast.getByRole("list", { name: "Breakfast entries" }).getByRole("listitem")).toHaveText(["Płatki owsiane1.5 szklanka · 480 kcal · P 14.4 · F 9.6 · C 72"]);
  const totals = mealType(page, "Day totals");
  await expect(totals).toContainText("480 kcal");

  // Change its portion and amount.
  await breakfast.getByRole("button", { name: /^Płatki owsiane/ }).click();
  const edit = page.getByRole("dialog", { name: "Edit entry" });
  await expect(edit.getByLabel("Amount")).toHaveValue("1.5");
  await expect(edit.getByRole("combobox", { name: "Unit" })).toHaveText("szklanka (80 g)");
  await edit.getByRole("combobox", { name: "Unit" }).click();
  await page.getByRole("option", { name: "g", exact: true }).click();
  await edit.getByLabel("Amount").fill("50");
  await expect(edit.getByRole("status")).toHaveText("200 kcal · P 6 · F 4 · C 30");
  await edit.getByRole("button", { name: "Save entry" }).click();
  await expect(edit).toBeHidden();
  await expect(breakfast.getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Płatki owsiane/ }) })).toHaveText("Płatki owsiane50 g · 200 kcal · P 6 · F 4 · C 30");
  await expect(totals).toContainText("200 kcal");

  // Edit the food afterwards: the entry stays as it was, and its portions are the ones it copied.
  await page.goto("/food-library");
  await page.getByRole("list", { name: "Foods" }).getByRole("button", { name: /^Płatki owsiane/ }).click();
  const foodSheet = page.getByRole("dialog", { name: "Edit food" });
  await foodSheet.getByLabel("Food name").fill("Owsianka");
  await foodSheet.getByLabel("Calories").fill("999");
  await foodSheet.getByLabel("Portion 2 amount (g)").fill("200");
  await foodSheet.getByRole("button", { name: "Save food" }).click();
  await expect(foodSheet).toBeHidden();

  await page.goto("/intake");
  await expect(breakfast.getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Płatki owsiane/ }) })).toHaveText("Płatki owsiane50 g · 200 kcal · P 6 · F 4 · C 30");
  await breakfast.getByRole("button", { name: /^Płatki owsiane/ }).click();
  await edit.getByRole("combobox", { name: "Unit" }).click();
  await page.getByRole("option", { name: /^szklanka\s\(/ }).click();
  await edit.getByLabel("Amount").fill("1");
  await expect(edit.getByRole("status")).toHaveText("320 kcal · P 9.6 · F 6.4 · C 48");
  await edit.getByRole("button", { name: "Save entry" }).click();
  await expect(edit).toBeHidden();
  await expect(totals).toContainText("320 kcal");

  // Deleting the food leaves it too.
  await request.delete(`/api/foods/${food.id}`);
  await page.reload();
  await expect(breakfast.getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Płatki owsiane/ }) })).toHaveText("Płatki owsiane1 szklanka · 320 kcal · P 9.6 · F 6.4 · C 48");
});

test("an amount must be above 0 before a food entry is added", async ({ page, request }) => {
  await request.post("/api/foods", { data: oats });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");

  await mealType(page, "Lunch").getByRole("button", { name: "Add to Lunch" }).click();
  const add = page.getByRole("dialog", { name: "Add to Lunch" });
  await add.getByRole("list", { name: "Foods" }).getByRole("button", { name: /^Płatki owsiane/ }).click();
  await add.getByLabel("Amount").fill("0");
  await expect(add.getByRole("status")).toHaveText("Enter an amount to see its macros.");
  await add.getByRole("button", { name: "Add entry" }).click();
  await expect(add.getByText("Enter an amount above 0.")).toBeVisible();

  // Another food can be chosen instead.
  await add.getByRole("button", { name: "Choose another food" }).click();
  await expect(add.getByRole("searchbox", { name: "Search foods" })).toBeVisible();
});

test("the search stays in reach while the foods scroll under it", async ({ page, request }) => {
  for (let index = 0; index < 30; index++) await request.post("/api/foods", { data: { ...oats, name: `Food ${index}`, barcode: undefined } });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  await mealType(page, "Lunch").getByRole("button", { name: "Add to Lunch" }).click();
  const add = page.getByRole("dialog", { name: "Add to Lunch" });
  const search = add.getByRole("searchbox", { name: "Search foods" });
  const before = await search.boundingBox();
  await add.getByRole("list", { name: "Foods" }).getByRole("listitem").last().scrollIntoViewIfNeeded();
  expect(await search.boundingBox()).toEqual(before);

  // It doesn't move when fewer foods are left either.
  await search.fill("Food 29");
  await expect(add.getByRole("list", { name: "Foods" }).getByRole("listitem")).toHaveCount(1);
  expect(await search.boundingBox()).toEqual(before);
});

test.describe("scanning", () => {
  test("a scanned barcode picks the food for the entry", async ({ page, request }) => {
    await request.post("/api/foods", { data: oats });
    await page.addInitScript(() => {
      window.__zivaDecoder = { detect: async () => "5900259000002" };
    });
    await page.clock.setFixedTime(today);
    await page.goto("/intake");

    await mealType(page, "Snack").getByRole("button", { name: "Add to Snack" }).click();
    const add = page.getByRole("dialog", { name: "Add to Snack" });
    await add.getByRole("button", { name: "Scan barcode" }).click();
    await expect(page.getByRole("dialog", { name: "Scan barcode" })).toBeHidden();
    await add.getByLabel("Amount").fill("2");
    await add.getByRole("combobox", { name: "Unit" }).click();
    await page.getByRole("option", { name: /^łyżka\s\(/ }).click();
    await add.getByRole("button", { name: "Add entry" }).click();
    await expect(add).toBeHidden();
    await expect(mealType(page, "Snack").getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Płatki owsiane/ }) })).toHaveText("Płatki owsiane2 łyżka · 80 kcal · P 2.4 · F 1.6 · C 12");
  });
});

async function foodNames(request: APIRequestContext) {
  const foods = await (await request.get("/api/foods")).json() as { name: string }[];
  return foods.map(({ name }) => name);
}

test.describe("with the Catalog", () => {
  test.use({ catalog: true });

  test("a Catalog product picked for an entry becomes a food only when the entry is added", async ({ page, request }) => {
    await page.clock.setFixedTime(today);
    await page.goto("/intake");

    await mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" }).click();
    const add = page.getByRole("dialog", { name: "Add to Breakfast" });
    await add.getByRole("button", { name: "Catalog", exact: true }).click();
    await add.getByRole("searchbox", { name: "Search the Catalog" }).fill("zolty gou");
    await add.getByRole("list", { name: "Catalog products" }).getByRole("button", { name: /^Ser żółty Gouda/ }).click();

    // The product counts as it is, in g or its porcja, before anything is saved.
    await expect(add.getByText("Ser żółty Gouda (Mlekovita)", { exact: true })).toBeVisible();
    await add.getByRole("combobox", { name: "Unit" }).click();
    await expect(page.getByRole("option")).toHaveText(["g", "porcja (20 g)"]);
    await page.getByRole("option", { name: /^porcja\s\(/ }).click();
    await add.getByLabel("Amount").fill("2");
    await expect(add.getByRole("status")).toHaveText("140 kcal · P 10.4 · F 10.8 · C 0.4");
    expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);

    // Choosing another food, or cancelling, saves no food.
    await add.getByRole("button", { name: "Choose another food" }).click();
    await add.getByRole("button", { name: "Close" }).click();
    await expect(add).toBeHidden();
    expect(await foodNames(request)).toEqual([]);

    await mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" }).click();
    await add.getByRole("button", { name: "Catalog", exact: true }).click();
    await add.getByRole("searchbox", { name: "Search the Catalog" }).fill("zolty gou");
    await add.getByRole("list", { name: "Catalog products" }).getByRole("button", { name: /^Ser żółty Gouda/ }).click();
    await add.getByRole("combobox", { name: "Unit" }).click();
    await page.getByRole("option", { name: /^porcja\s\(/ }).click();
    await add.getByLabel("Amount").fill("2");
    await add.getByRole("button", { name: "Add entry" }).click();
    await expect(add).toBeHidden();
    await expect(mealType(page, "Breakfast").getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Ser żółty Gouda/ }) })).toHaveText("Ser żółty Gouda (Mlekovita)2 porcja · 140 kcal · P 10.4 · F 10.8 · C 0.4");
    expect(await foodNames(request)).toEqual(["Ser żółty Gouda (Mlekovita)"]);

    // Now it is a Food, which the next entry picks, and no second food is made.
    await mealType(page, "Lunch").getByRole("button", { name: "Add to Lunch" }).click();
    const lunch = page.getByRole("dialog", { name: "Add to Lunch" });
    await lunch.getByRole("searchbox", { name: "Search foods" }).fill("zolty gou");
    await expect(lunch.getByRole("list", { name: "Foods" }).getByRole("button")).toHaveText([/^Ser żółty Gouda \(Mlekovita\)/]);
    await lunch.getByRole("button", { name: "Catalog", exact: true }).click();
    await expect(lunch.getByRole("searchbox", { name: "Search the Catalog" })).toHaveValue("zolty gou");
    await expect(lunch.getByRole("list", { name: "Foods" })).toBeHidden();
    await expect(lunch.getByRole("list", { name: "Catalog products" }).getByRole("button")).toHaveText([/^Żółty ser Gouda/]);
  });

  test("a basic food comes first, is eaten by the piece, and is then mine by any of its names", async ({ page, request }) => {
    await page.clock.setFixedTime(today);
    await page.goto("/intake");

    await mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" }).click();
    const add = page.getByRole("dialog", { name: "Add to Breakfast" });
    const products = add.getByRole("list", { name: "Catalog products" }).getByRole("button");
    await add.getByRole("button", { name: "Catalog", exact: true }).click();
    await add.getByRole("searchbox", { name: "Search the Catalog" }).fill("march");
    await expect(products).toHaveText(["Marchew", "Sok marchew"]);
    await expect(products.first()).toHaveAccessibleDescription(/Basic food\s+41 kcal per 100 g/);
    const rows = add.getByRole("list", { name: "Catalog products" }).getByRole("listitem");
    await expect(rows.first().getByText("Basic food", { exact: true })).toBeVisible();
    await expect(rows.last().getByText("Basic food", { exact: true })).toHaveCount(0);
    await expect(products.last()).toHaveAccessibleDescription(/^Vital/);
    expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);

    await add.getByRole("searchbox", { name: "Search the Catalog" }).fill("jaja");
    await products.filter({ hasText: "Jajko" }).click();
    await add.getByRole("combobox", { name: "Unit" }).click();
    await expect(page.getByRole("option")).toHaveText(["g", "szt (50 g)", "duża szt (56 g)"]);
    await page.getByRole("option", { name: /^szt\s\(/ }).click();
    await add.getByLabel("Amount").fill("2");
    await add.getByRole("button", { name: "Add entry" }).click();
    await expect(add).toBeHidden();
    await expect(mealType(page, "Breakfast").getByRole("button", { name: /^Jajko/ })).toHaveAccessibleDescription(/2 szt · 143 kcal/);
    expect(await foodNames(request)).toEqual(["Jajko"]);

    await mealType(page, "Lunch").getByRole("button", { name: "Add to Lunch" }).click();
    const lunch = page.getByRole("dialog", { name: "Add to Lunch" });
    await lunch.getByRole("searchbox", { name: "Search foods" }).fill("jaja");
    await expect(lunch.getByRole("list", { name: "Foods" }).getByRole("button")).toHaveText([/^Jajko/]);
    await lunch.getByRole("button", { name: "Catalog", exact: true }).click();
    await expect(lunch.getByText("Nothing else matches. What you already have is under Foods.")).toBeVisible();
    await expect(lunch.getByRole("list", { name: "Catalog products" })).toBeHidden();
  });

  test("a custom food with macros becomes a food and its entry; without macros it is a calorie entry", async ({ page, request }) => {
    await page.clock.setFixedTime(today);
    await page.goto("/intake");

    await mealType(page, "Lunch").getByRole("button", { name: "Add to Lunch" }).click();
    const add = page.getByRole("dialog", { name: "Add to Lunch" });
    await add.getByRole("button", { name: "Custom food" }).click();
    const addActions = add.getByRole("button", { name: "Add entry" }).locator("..");
    await addActions.getByRole("button", { name: "Choose a food instead" }).click();
    await add.getByRole("button", { name: "Custom food" }).click();
    await add.getByLabel("Name").fill("Jajko");
    await add.getByLabel("Amount").fill("2");
    await add.getByLabel("Unit").fill("szt");
    await add.getByLabel("Calories").fill("140");
    await add.getByLabel("Protein").fill("12");
    await add.getByLabel("Carbs").fill("1");
    await add.getByLabel("Fat").fill("10");
    await add.getByLabel("Grams in one szt").fill("50");
    expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
    await add.getByRole("button", { name: "Add entry" }).click();
    await expect(add).toBeHidden();
    const lunch = mealType(page, "Lunch");
    await expect(lunch.getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Jajko/ }) })).toHaveText("Jajko2 szt · 140 kcal · P 12 · F 10 · C 1");
    expect(await foodNames(request)).toEqual(["Jajko"]);

    // Without macros, it asks for the kcal of a calorie entry by that name.
    await lunch.getByRole("button", { name: "Add to Lunch" }).click();
    await add.getByRole("button", { name: "Custom food" }).click();
    await add.getByLabel("Name").fill("Ciasto u babci");
    await add.getByLabel("Amount").fill("1");
    await add.getByLabel("Unit").fill("kawałek");
    await add.getByRole("button", { name: "Add entry" }).click();
    await expect(add.getByLabel("Name")).toHaveValue("Ciasto u babci");
    await add.getByLabel("Calories (kcal)").fill("350");
    await add.getByRole("button", { name: "Add entry" }).click();
    await expect(add).toBeHidden();
    await expect(lunch.getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Ciasto u babci/ }) })).toHaveText("Ciasto u babci350 kcal · P 0 · F 0 · C 0");
    expect(await foodNames(request)).toEqual(["Jajko"]);
  });
});
