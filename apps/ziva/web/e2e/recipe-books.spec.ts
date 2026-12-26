import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, savePlan } from "./plans";

async function createBook(request: APIRequestContext, name: string) {
  const response = await request.post("/api/recipe-books", { data: { name } });
  expect(response.status()).toBe(201);
  return (await response.json()) as { id: number };
}

const bookList = (page: Page) => page.getByRole("list", { name: "Recipe books" });
const views = (page: Page) => page.getByRole("navigation", { name: "Recipe views" });

// From the menu of a book, or of a row in one.
async function chooseAction(page: Page, item: string, action: string) {
  await page.getByRole("button", { name: `More for ${item}`, exact: true }).click();
  await page.getByRole("menuitem", { name: action }).click();
}

test("creates an empty recipe book from Recipes and opens it", async ({ page, request }) => {
  await request.post("/api/recipes", { data: { name: "Dal" } });
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/recipes");
  await expect(views(page).getByRole("link", { name: "All recipes" })).toHaveAttribute("aria-current", "page");
  await expect(page.getByRole("list", { name: "Recipes", exact: true }).getByRole("link", { name: /Dal/ })).toBeVisible();

  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await expect(page).toHaveURL(/\/recipes\/books$/);
  await expect(views(page).getByRole("link", { name: "Recipe books" })).toHaveAttribute("aria-current", "page");
  await expect(page.getByText(/No recipe books yet\. Create one/)).toBeVisible();

  await page.getByRole("button", { name: "New book" }).click();
  await page.getByRole("textbox", { name: "Book name" }).fill("  Weeknight dinners ");
  await page.getByRole("button", { name: "Create book" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByText(/No recipe books yet/)).toBeHidden();
  const row = bookList(page).getByRole("link", { name: /^Weeknight dinners/ });
  await expect(row).toContainText("0 recipes");

  await row.click();
  await expect(page.getByRole("heading", { level: 1, name: "Weeknight dinners", exact: true })).toBeVisible();
  await expect(page.getByText("No recipes in this book yet.")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);
});

test("lists recipe books alphabetically, each view and book at its own address", async ({ page, request }) => {
  for (const name of ["Soups", "breakfasts", "Łatwe obiady"]) await createBook(request, name);

  await page.goto("/recipes");
  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await expect(bookList(page).getByRole("link")).toHaveText([/^breakfasts/, /^Łatwe obiady/, /^Soups/]);
  await bookList(page).getByRole("link", { name: /^Łatwe obiady/ }).click();
  const heading = page.getByRole("heading", { level: 1, name: "Łatwe obiady", exact: true });
  await expect(heading).toBeVisible();
  await expect(page).toHaveURL(/\/recipes\/books\/\d+$/);

  await page.reload();
  await expect(heading).toBeVisible();
  await page.goBack();
  await expect(bookList(page).getByRole("link")).toHaveCount(3);
  await page.reload();
  await expect(bookList(page).getByRole("link")).toHaveCount(3);
  await page.goBack();
  await expect(page).toHaveURL(/\/recipes$/);
  await expect(views(page).getByRole("link", { name: "All recipes" })).toHaveAttribute("aria-current", "page");
});

test("keeps a refused book name in the popup with the reason", async ({ page, request }) => {
  await createBook(request, "Żurki i zupy");
  await page.goto("/recipes/books");
  await page.getByRole("button", { name: "New book" }).click();
  const popup = page.getByRole("dialog", { name: "New recipe book" });
  const name = popup.getByRole("textbox", { name: "Book name" });
  const create = popup.getByRole("button", { name: "Create book" });

  await name.fill("   ");
  await create.click();
  await expect(popup.getByRole("alert")).toHaveText("Enter a book name.");

  await name.fill("żURKI I ZUPY");
  await create.click();
  await expect(popup.getByRole("alert")).toHaveText("There is already a recipe book with that name.");
  await expect(name).toHaveValue("żURKI I ZUPY");

  await name.fill("Dinners");
  await create.click();
  await expect(popup).toBeHidden();
  await expect(bookList(page).getByRole("link")).toHaveText([/^Dinners/, /^Żurki i zupy/]);
});

test("renames a recipe book from its menu", async ({ page, request }) => {
  await createBook(request, "Soups");
  const { id } = await createBook(request, "Dinners");
  await page.goto(`/recipes/books/${id}`);

  await chooseAction(page, "Dinners", "Rename");
  const popup = page.getByRole("dialog", { name: "Rename Dinners" });
  const name = popup.getByRole("textbox", { name: "Book name" });
  await expect(name).toHaveValue("Dinners");
  await name.fill("SOUPS");
  await popup.getByRole("button", { name: "Rename" }).click();
  await expect(popup.getByRole("alert")).toHaveText("There is already a recipe book with that name.");
  await expect(name).toHaveValue("SOUPS");

  await name.fill("Weeknight dinners");
  await popup.getByRole("button", { name: "Rename" }).click();
  await expect(popup).toBeHidden();
  await expect(page.getByRole("heading", { level: 1, name: "Weeknight dinners", exact: true })).toBeVisible();
  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await expect(bookList(page).getByRole("link")).toHaveText([/^Soups/, /^Weeknight dinners/]);
});

test("asks before deleting a recipe book, then returns to the books and keeps the recipes", async ({ page, request }) => {
  await request.post("/api/recipes", { data: { name: "Dal" } });
  const { id } = await createBook(request, "Dinners");
  await createBook(request, "Soups");
  await page.goto("/recipes/books");
  await bookList(page).getByRole("link", { name: /^Dinners/ }).click();

  await chooseAction(page, "Dinners", "Delete");
  const popup = page.getByRole("dialog", { name: "Delete Dinners?" });
  await expect(popup).toContainText("Its recipes and variant groups are kept");
  await popup.getByRole("button", { name: "Cancel" }).click();
  await expect(popup).toBeHidden();
  await expect(page.getByRole("heading", { level: 1, name: "Dinners", exact: true })).toBeVisible();

  await chooseAction(page, "Dinners", "Delete");
  await popup.getByRole("button", { name: "Delete book" }).click();
  await expect(page).toHaveURL(/\/recipes\/books$/);
  await expect(bookList(page).getByRole("link")).toHaveText([/^Soups/]);
  await views(page).getByRole("link", { name: "All recipes" }).click();
  await expect(page.getByRole("link", { name: /Dal/ })).toBeVisible();

  await page.goto(`/recipes/books/${id}`);
  await expect(page.getByRole("heading", { level: 1, name: "Recipe book not found" })).toBeVisible();
  await expect(page.getByRole("button", { name: /^More for/ })).toHaveCount(0);
  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await expect(bookList(page)).toBeVisible();
});

test("an address that names no recipe book says it wasn't found", async ({ page }) => {
  await page.goto("/recipes/books/soups");
  await expect(page.getByRole("heading", { level: 1, name: "Recipe book not found" })).toBeVisible();
});

test("offline, recipe books read before still show and can't be changed", async ({ page, context, request }) => {
  await createBook(request, "Dinners");
  await page.goto("/recipes/books");
  const row = bookList(page).getByRole("link", { name: /^Dinners/ });
  await expect(row).toBeVisible();

  await context.setOffline(true);
  await expect(page.getByRole("button", { name: "New book" })).toBeDisabled();
  await expect(page.getByRole("main").getByText("Editing needs the server.")).toBeVisible();
  await row.click();
  await expect(page.getByRole("heading", { level: 1, name: "Dinners", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "More for Dinners" }).click();
  await expect(page.getByRole("menuitem", { name: "Rename" })).toBeDisabled();
  await expect(page.getByRole("menuitem", { name: "Delete" })).toBeDisabled();
});

async function expectRemovalOff(page: Page, item: string) {
  await page.getByRole("button", { name: `More for ${item}`, exact: true }).click();
  await expect(page.getByRole("menuitem", { name: "Remove from this book" })).toBeDisabled();
  await page.keyboard.press("Escape");
}

type NewRecipe = { tags?: string[]; variantGroupId?: number };

async function createRecipe(request: APIRequestContext, name: string, recipe: NewRecipe = {}) {
  const response = await request.post("/api/recipes", { data: { name, ...recipe } });
  expect(response.status()).toBe(201);
  return ((await response.json()) as { id: number }).id;
}

async function createGroup(request: APIRequestContext, name: string) {
  const response = await request.post("/api/variant-groups", { data: { name } });
  expect(response.status()).toBe(201);
  return ((await response.json()) as { id: number }).id;
}

async function file(request: APIRequestContext, bookId: number, ...recipeIds: number[]) {
  for (const recipeId of recipeIds) expect((await request.put(`/api/recipe-books/${bookId}/recipes/${recipeId}`)).status()).toBe(204);
}

const recipeList = (page: Page) => page.getByRole("list", { name: "Recipes", exact: true });
const picker = (page: Page) => page.getByRole("dialog", { name: "Add to recipe book" });

async function addToBook(page: Page, book: string) {
  await page.getByRole("button", { name: "Add to recipe book" }).click();
  await picker(page).getByRole("button", { name: book, exact: true }).click();
  await expect(picker(page)).toBeHidden();
  await expect(page.getByText(`Added to ${book}.`)).toBeVisible();
}

test("files one recipe in several books, once each, and counts it in both", async ({ page, request }) => {
  const dal = await createRecipe(request, "Dal");
  const dinners = await createBook(request, "Dinners");
  await createBook(request, "Freezer");
  await createBook(request, "Soups");

  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/recipes/books");
  await expect(bookList(page).getByRole("link")).toHaveText([/0 recipes/, /0 recipes/, /0 recipes/]);
  await bookList(page).getByRole("link", { name: /^Dinners/ }).click();
  // The empty book says how to start, and leads there.
  await expect(page.getByText(/No recipes in this book yet\..*Add to recipe book/)).toBeVisible();
  await expect(page.getByRole("searchbox")).toHaveCount(0);
  await page.getByRole("main").getByRole("link", { name: "Choose a recipe" }).click();
  await recipeList(page).getByRole("link", { name: /^Dal/ }).click();
  await addToBook(page, "Dinners");
  await addToBook(page, "Freezer");
  await addToBook(page, "Dinners");
  expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);

  await page.getByRole("link", { name: "Recipes", exact: true }).click();
  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await expect(bookList(page).getByRole("link")).toHaveText([/^Dinners.*1 recipe$/, /^Freezer.*1 recipe$/, /^Soups.*0 recipes$/]);
  await bookList(page).getByRole("link", { name: /^Dinners/ }).click();
  await expect(page).toHaveURL(new RegExp(`/recipes/books/${dinners.id}$`));
  await expect(recipeList(page).getByRole("link")).toHaveText([/^Dal/]);
  await recipeList(page).getByRole("link", { name: /^Dal/ }).click();
  await expect(page).toHaveURL(new RegExp(`/recipes/${dal}\\?book=${dinners.id}$`));
});

test("creates a book while filing a recipe, under the usual name rules", async ({ page, request }) => {
  const dal = await createRecipe(request, "Dal");
  await createBook(request, "Dinners");

  await page.goto(`/recipes/${dal}`);
  await page.getByRole("button", { name: "Add to recipe book" }).click();
  await picker(page).getByRole("button", { name: "New book" }).click();
  const popup = page.getByRole("dialog", { name: "New recipe book" });
  const name = popup.getByRole("textbox", { name: "Book name" });
  await name.fill("dinners");
  await popup.getByRole("button", { name: "Create book" }).click();
  await expect(popup.getByRole("alert")).toHaveText("There is already a recipe book with that name.");
  await name.fill(" Freezer meals ");
  await popup.getByRole("button", { name: "Create book" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByText("Added to Freezer meals.")).toBeVisible();

  await page.goto("/recipes/books");
  await expect(bookList(page).getByRole("link")).toHaveText([/^Dinners.*0 recipes$/, /^Freezer meals.*1 recipe$/]);
  await bookList(page).getByRole("link", { name: /^Freezer meals/ }).click();
  await expect(recipeList(page).getByRole("link")).toHaveText([/^Dal/]);
});

test("searches and filters a book by tag within its own recipes, a filed variant on its own row", async ({ page, request }) => {
  const lasagna = await createGroup(request, "Lasagna");
  const protein = await createRecipe(request, "High-protein lasagna", { tags: ["protein"], variantGroupId: lasagna });
  await createRecipe(request, "Classic lasagna", { tags: ["cheat day"], variantGroupId: lasagna });
  const dal = await createRecipe(request, "Dal", { tags: ["vegan"] });
  await createRecipe(request, "Dal makhani", { tags: ["vegan"] });
  const { id } = await createBook(request, "Dinners");
  await file(request, id, protein, dal);

  await page.goto(`/recipes/books/${id}`);
  const rows = recipeList(page).locator(":scope > li");
  await expect(rows).toHaveText([/^Dal/, /^High-protein lasagna/]);
  await expect(recipeList(page).getByRole("link", { name: /^High-protein lasagna/ })).toBeVisible();
  await expect(page.getByRole("button", { name: "Variant groups" })).toHaveCount(0);
  const tags = page.getByRole("group", { name: "Filter by tag" });
  await expect(tags.getByRole("button")).toHaveText(["protein", "vegan"]);

  const search = page.getByRole("searchbox", { name: "Search recipes" });
  await search.fill("dal");
  await expect(rows).toHaveText([/^Dal/]);
  await search.fill("makhani");
  await expect(page.getByText("No recipes match.")).toBeVisible();
  await expect(page.getByText(/No recipes in this book yet/)).toHaveCount(0);
  await search.fill("");
  await tags.getByRole("button", { name: "protein" }).click();
  await expect(rows).toHaveText([/^High-protein lasagna/]);

  // All recipes and the pickers still have everything.
  await views(page).getByRole("link", { name: "All recipes" }).click();
  await expect(rows).toHaveText([/^Dal/, /^Dal makhani/, /Lasagna.*2 variants/]);
  const { id: list } = (await (await request.post("/api/grocery-lists", { data: { name: "Shop" } })).json()) as { id: number };
  await page.goto(`/groceries/${list}`);
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Add a recipe", exact: true }).click();
  const recipes = page.getByRole("dialog", { name: "Add a recipe" });
  await expect(recipes.getByRole("button", { name: /^Dal makhani/ })).toBeVisible();
  await expect(recipes.getByRole("button", { name: /^Lasagna/ })).toBeVisible();
});

test("opens a recipe from a book and returns to that book, after a reload too", async ({ page, request }) => {
  const dal = await createRecipe(request, "Dal");
  const { id } = await createBook(request, "Dinners");
  await createBook(request, "Soups");
  await file(request, id, dal);

  await page.goto(`/recipes/books/${id}`);
  await recipeList(page).getByRole("link", { name: /^Dal/ }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Dal", exact: true })).toBeVisible();
  for (const action of ["Edit basics", "Add to grocery list", "Add to recipe book", "Delete recipe"]) await expect(page.getByRole("button", { name: action })).toBeVisible();
  const back = page.getByRole("link", { name: "Back to Dinners" });
  await expect(back).toBeVisible();
  await page.reload();
  await back.click();
  await expect(page.getByRole("heading", { level: 1, name: "Dinners", exact: true })).toBeVisible();
  await expect(recipeList(page).getByRole("link")).toHaveText([/^Dal/]);

  await page.goto(`/recipes/${dal}`);
  await expect(page.getByRole("button", { name: "Edit basics" })).toBeVisible();
  await expect(page.getByRole("link", { name: /^Back to/ })).toHaveCount(0);
});

test("removes a recipe from one book only, from its row's menu", async ({ page, request }) => {
  const dal = await createRecipe(request, "Dal");
  const soup = await createRecipe(request, "Soup");
  const dinners = await createBook(request, "Dinners");
  const freezer = await createBook(request, "Freezer");
  await file(request, dinners.id, dal, soup);
  await file(request, freezer.id, dal);

  await page.goto("/recipes/books");
  await bookList(page).getByRole("link", { name: /^Dinners/ }).click();
  await chooseAction(page, "Dal", "Remove from this book");
  await expect(page.getByText("Removed Dal from this book. It stays in All recipes.")).toBeVisible();
  await expect(recipeList(page).getByRole("link")).toHaveText([/^Soup/]);

  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await expect(bookList(page).getByRole("link")).toHaveText([/^Dinners.*1 recipe$/, /^Freezer.*1 recipe$/]);
  await bookList(page).getByRole("link", { name: /^Freezer/ }).click();
  await expect(recipeList(page).getByRole("link")).toHaveText([/^Dal/]);
  await views(page).getByRole("link", { name: "All recipes" }).click();
  await expect(recipeList(page).getByRole("link")).toHaveText([/^Dal/, /^Soup/]);
});

test("a removal the server refuses says why and keeps the row", async ({ page, request }) => {
  const dal = await createRecipe(request, "Dal");
  const { id } = await createBook(request, "Dinners");
  await file(request, id, dal);
  await page.route(`**/api/recipe-books/${id}/recipes/${dal}`, (route) => route.fulfill({ status: 500, contentType: "application/problem+json", json: { detail: "The database is busy." } }));

  await page.goto(`/recipes/books/${id}`);
  await chooseAction(page, "Dal", "Remove from this book");
  await expect(page.getByRole("alert")).toHaveText("The database is busy.");
  await expect(recipeList(page).getByRole("link")).toHaveText([/^Dal/]);
});

test("a deleted recipe leaves its books, and a deleted book leaves its recipes", async ({ page, request }) => {
  const dal = await createRecipe(request, "Dal");
  const soup = await createRecipe(request, "Soup");
  const dinners = await createBook(request, "Dinners");
  const freezer = await createBook(request, "Freezer");
  await file(request, dinners.id, dal, soup);
  await file(request, freezer.id, dal, soup);

  await page.goto(`/recipes/books/${dinners.id}`);
  await recipeList(page).getByRole("link", { name: /^Dal/ }).click();
  await page.getByRole("button", { name: "Delete recipe" }).click();
  await page.getByRole("dialog", { name: "Delete recipe" }).getByRole("button", { name: "Delete recipe" }).click();
  // Back in the book it was opened from.
  await expect(page.getByRole("heading", { level: 1, name: "Dinners", exact: true })).toBeVisible();
  await expect(recipeList(page).getByRole("link")).toHaveText([/^Soup/]);

  await chooseAction(page, "Dinners", "Delete");
  await page.getByRole("dialog", { name: "Delete Dinners?" }).getByRole("button", { name: "Delete book" }).click();
  await expect(bookList(page).getByRole("link")).toHaveText([/^Freezer.*1 recipe$/]);
  await bookList(page).getByRole("link", { name: /^Freezer/ }).click();
  await expect(recipeList(page).getByRole("link")).toHaveText([/^Soup/]);
});

test("deleting a recipe opened from a book that is gone returns to All recipes", async ({ page, request }) => {
  const dal = await createRecipe(request, "Dal");
  await createRecipe(request, "Soup");
  const { id } = await createBook(request, "Dinners");
  expect((await request.delete(`/api/recipe-books/${id}`)).status()).toBe(204);

  await page.goto(`/recipes/${dal}?book=${id}`);
  await page.getByRole("button", { name: "Delete recipe" }).click();
  await expect(page.getByRole("link", { name: /^Back to/ })).toHaveCount(0);
  await page.getByRole("dialog", { name: "Delete recipe" }).getByRole("button", { name: "Delete recipe" }).click();
  await expect(page).toHaveURL(/\/recipes$/);
  await expect(recipeList(page).getByRole("link")).toHaveText([/^Soup/]);
});

test("duplicating a filed variant files no copy, and keeps the way back to the book", async ({ page, request }) => {
  const lasagna = await createGroup(request, "Lasagna");
  const protein = await createRecipe(request, "High-protein lasagna", { variantGroupId: lasagna });
  const { id } = await createBook(request, "Dinners");
  await file(request, id, protein);

  await page.goto(`/recipes/books/${id}`);
  await recipeList(page).getByRole("link", { name: /^High-protein lasagna/ }).click();
  await page.getByRole("button", { name: "Duplicate as variant" }).click();
  const sheet = page.getByRole("dialog", { name: "Duplicate as variant" });
  await sheet.getByRole("textbox", { name: "Recipe name" }).fill("Vegan lasagna");
  await sheet.getByRole("button", { name: "Duplicate", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Vegan lasagna", exact: true })).toBeVisible();

  await page.getByRole("link", { name: "Back to Dinners" }).click();
  await expect(recipeList(page).getByRole("link")).toHaveText([/^High-protein lasagna/]);
  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await expect(bookList(page).getByRole("link")).toHaveText([/^Dinners.*1 recipe$/]);
});

test("offline, a book's recipes read before still show, and filing and removing are off", async ({ page, context, request }) => {
  const dal = await createRecipe(request, "Dal");
  const { id } = await createBook(request, "Dinners");
  await file(request, id, dal);
  await page.goto(`/recipes/books/${id}`);
  const row = recipeList(page).getByRole("link", { name: /^Dal/ });
  await row.click();
  await expect(page.getByRole("button", { name: "Add to recipe book" })).toBeEnabled();

  await context.setOffline(true);
  await expect(page.getByRole("button", { name: "Add to recipe book" })).toBeDisabled();
  await page.getByRole("link", { name: "Back to Dinners" }).click();
  await expect(row).toBeVisible();
  await expectRemovalOff(page, "Dal");
});

async function fileGroup(request: APIRequestContext, bookId: number, groupId: number) {
  expect((await request.put(`/api/recipe-books/${bookId}/variant-groups/${groupId}`)).status()).toBe(204);
}

// The rows of a list of recipes, without those inside an opened group.
const rows = (page: Page) => recipeList(page).locator(":scope > li");
const groupRow = (page: Page, name: string) => recipeList(page).getByRole("button", { name, exact: true });
const variants = (page: Page, group: string) => page.getByRole("list", { name: `Variants of ${group}` }).getByRole("link");

async function openBook(page: Page, name: string) {
  await page.getByRole("link", { name: "Recipes", exact: true }).click();
  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await bookList(page).getByRole("link", { name: new RegExp(`^${name}`) }).click();
  await expect(page.getByRole("heading", { level: 1, name, exact: true })).toBeVisible();
}

test("files a whole variant group in an existing or a new book, where only book actions are offered", async ({ page, request }) => {
  const lasagna = await createGroup(request, "Lasagna");
  const classic = await createRecipe(request, "Classic lasagna", { variantGroupId: lasagna });
  await createRecipe(request, "Vegan lasagna", { variantGroupId: lasagna });
  const dinners = await createBook(request, "Dinners");

  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/recipes");
  await groupRow(page, "Lasagna").click();
  await addToBook(page, "Dinners");
  await addToBook(page, "Dinners");
  await page.getByRole("button", { name: "Add to recipe book" }).click();
  await picker(page).getByRole("button", { name: "New book" }).click();
  await page.getByRole("textbox", { name: "Book name" }).fill("Freezer");
  await page.getByRole("button", { name: "Create book" }).click();
  await expect(page.getByText("Added to Freezer.")).toBeVisible();
  for (const action of ["Add recipe", "Rename group", "Delete group", "Remove Classic lasagna from group"]) await expect(page.getByRole("button", { name: action })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);

  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await expect(bookList(page).getByRole("link")).toHaveText([/^Dinners.*2 recipes$/, /^Freezer.*2 recipes$/]);
  await bookList(page).getByRole("link", { name: /^Dinners/ }).click();
  await expect(groupRow(page, "Lasagna")).toHaveAccessibleDescription(/2 variants/);
  await groupRow(page, "Lasagna").click();
  await expect(variants(page, "Lasagna")).toHaveText([/^Classic lasagna/, /^Vegan lasagna/]);
  await expect(recipeList(page).getByRole("button")).toHaveCount(2);
  await expect(page.getByRole("button", { name: "More for Lasagna" })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);

  await variants(page, "Lasagna").first().click();
  await expect(page).toHaveURL(new RegExp(`/recipes/${classic}\\?book=${dinners.id}$`));
  await page.getByRole("link", { name: "Back to Dinners" }).click();
  await chooseAction(page, "Lasagna", "Remove from this book");
  await expect(page.getByText("No recipes in this book yet.")).toBeVisible();
  await openBook(page, "Freezer");
  await expect(groupRow(page, "Lasagna")).toBeVisible();
  await views(page).getByRole("link", { name: "All recipes" }).click();
  await expect(groupRow(page, "Lasagna")).toHaveAccessibleDescription(/2 variants/);
});

test("a variant filed with its group too shows and counts once, and each leaves on its own", async ({ page, request }) => {
  const lasagna = await createGroup(request, "Lasagna");
  const protein = await createRecipe(request, "High-protein lasagna", { variantGroupId: lasagna });
  await createRecipe(request, "Classic lasagna", { variantGroupId: lasagna });
  const dinners = await createBook(request, "Dinners");
  const freezer = await createBook(request, "Freezer");
  for (const { id } of [dinners, freezer]) {
    await file(request, id, protein);
    await fileGroup(request, id, lasagna);
  }

  await page.goto("/recipes/books");
  await expect(bookList(page).getByRole("link")).toHaveText([/^Dinners.*2 recipes$/, /^Freezer.*2 recipes$/]);
  await bookList(page).getByRole("link", { name: /^Dinners/ }).click();
  await expect(rows(page)).toHaveText([/^Lasagna/]);
  await groupRow(page, "Lasagna").click();
  await expect(variants(page, "Lasagna")).toHaveText([/^Classic lasagna/, /^High-protein lasagna/]);
  await expect(page.getByRole("button", { name: "More for Classic lasagna" })).toHaveCount(0);
  await chooseAction(page, "Lasagna", "Remove from this book");
  await expect(rows(page)).toHaveText([/^High-protein lasagna/]);

  await openBook(page, "Freezer");
  await groupRow(page, "Lasagna").click();
  await chooseAction(page, "High-protein lasagna", "Remove from this book");
  await expect(page.getByText("It stays in this book through Lasagna.")).toBeVisible();
  await expect(variants(page, "Lasagna")).toHaveCount(2);
  await expect(page.getByRole("button", { name: "More for High-protein lasagna" })).toHaveCount(0);
  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await expect(bookList(page).getByRole("link")).toHaveText([/^Dinners.*1 recipe$/, /^Freezer.*2 recipes$/]);
});

test("a book follows its group as variants join, leave, move and are duplicated", async ({ page, request }) => {
  const lasagna = await createGroup(request, "Lasagna");
  await createGroup(request, "Curry");
  await createRecipe(request, "Classic lasagna", { variantGroupId: lasagna });
  await createRecipe(request, "Vegan lasagna");
  const { id } = await createBook(request, "Dinners");
  await fileGroup(request, id, lasagna);
  const expectVariants = async (...names: string[]) => {
    await openBook(page, "Dinners");
    await groupRow(page, "Lasagna").click();
    await expect(variants(page, "Lasagna")).toHaveText(names.map((name) => new RegExp(`^${name}`)));
    await views(page).getByRole("link", { name: "Recipe books" }).click();
    await expect(bookList(page).getByRole("link")).toHaveText([new RegExp(`^Dinners.*${names.length} recipes?$`)]);
  };
  await page.goto("/recipes");
  await expectVariants("Classic lasagna");

  // Joins, from the group in All recipes.
  await views(page).getByRole("link", { name: "All recipes" }).click();
  await groupRow(page, "Lasagna").click();
  await page.getByRole("button", { name: "Add recipe" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Vegan lasagna" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expectVariants("Classic lasagna", "Vegan lasagna");

  // Is duplicated, from the book.
  await openBook(page, "Dinners");
  await groupRow(page, "Lasagna").click();
  await variants(page, "Lasagna").first().click();
  await page.getByRole("button", { name: "Duplicate as variant" }).click();
  await page.getByRole("textbox", { name: "Recipe name" }).fill("Quick lasagna");
  await page.getByRole("button", { name: "Duplicate", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Quick lasagna", exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Back to Dinners" }).click();
  await groupRow(page, "Lasagna").click();
  await expect(variants(page, "Lasagna")).toHaveCount(3);
  await expect(page.getByRole("button", { name: "More for Quick lasagna" })).toHaveCount(0);
  await expectVariants("Classic lasagna", "Quick lasagna", "Vegan lasagna");

  // Moves to a group the book doesn't hold, from its basics.
  await openBook(page, "Dinners");
  await groupRow(page, "Lasagna").click();
  await variants(page, "Lasagna").filter({ hasText: "Quick lasagna" }).click();
  await page.getByRole("button", { name: "Edit basics" }).click();
  await page.getByRole("combobox", { name: "Variant group" }).click();
  await page.getByRole("option", { name: "Curry", exact: true }).click();
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("Variant in Curry")).toBeVisible();
  await expectVariants("Classic lasagna", "Vegan lasagna");

  // Leaves, from the group in All recipes.
  await views(page).getByRole("link", { name: "All recipes" }).click();
  await groupRow(page, "Lasagna").click();
  await page.getByRole("button", { name: "Remove Vegan lasagna from group" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Remove", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expectVariants("Classic lasagna");
});

test("a book's search and tags cover its groups' variants, and an empty group keeps its row", async ({ page, request }) => {
  const lasagna = await createGroup(request, "Lasagna");
  await createRecipe(request, "Classic lasagna", { variantGroupId: lasagna, tags: ["cheat day"] });
  await createRecipe(request, "Vegan lasagna", { variantGroupId: lasagna, tags: ["vegan"] });
  const dal = await createRecipe(request, "Dal", { tags: ["quick"] });
  const { id } = await createBook(request, "Dinners");
  await createBook(request, "Ideas").then((ideas) => createGroup(request, "Curry").then((curry) => fileGroup(request, ideas.id, curry)));
  await fileGroup(request, id, lasagna);
  await file(request, id, dal);

  await page.goto(`/recipes/books/${id}`);
  await expect(rows(page)).toHaveText([/^Dal/, /^Lasagna.*2 variants/]);
  const tags = page.getByRole("group", { name: "Filter by tag" });
  await expect(tags.getByRole("button")).toHaveText(["cheat day", "quick", "vegan"]);
  await tags.getByRole("button", { name: "vegan" }).click();
  await expect(rows(page)).toHaveText([/^Lasagna.*1 variant/]);
  await tags.getByRole("button", { name: "vegan" }).click();
  await page.getByRole("searchbox", { name: "Search recipes" }).fill("classic");
  await expect(rows(page)).toHaveText([/^Lasagna.*1 variant/]);

  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await expect(bookList(page).getByRole("link")).toHaveText([/^Dinners.*3 recipes$/, /^Ideas.*0 recipes$/]);
  await bookList(page).getByRole("link", { name: /^Ideas/ }).click();
  await expect(rows(page)).toHaveText([/^Curry.*no variants/]);
  await expect(page.getByText(/No recipes in this book yet/)).toHaveCount(0);
  await groupRow(page, "Curry").click();
  await expect(page.getByText(/No recipes in this group yet/)).toBeVisible();
  await expect(recipeList(page).getByRole("button")).toHaveText(["Curry", ""]);
});

test("a deleted group leaves its books, where only ungrouped recipes filed on their own stay", async ({ page, request }) => {
  const { id } = await createBook(request, "Dinners");
  const dal = await createRecipe(request, "Dal");
  await file(request, id, dal);
  for (const name of ["Lasagna", "Curry"]) {
    const group = await createGroup(request, name);
    await file(request, id, await createRecipe(request, `Classic ${name}`, { variantGroupId: group }));
    await createRecipe(request, `Vegan ${name}`, { variantGroupId: group });
    await fileGroup(request, id, group);
  }
  const deleteGroup = async (name: string, choice: string) => {
    await views(page).getByRole("link", { name: "All recipes" }).click();
    await groupRow(page, name).click();
    await page.getByRole("button", { name: "Delete group" }).click();
    await page.getByRole("dialog").getByRole("button", { name: choice, exact: true }).click();
    await expect(page.getByRole("dialog")).toBeHidden();
    await openBook(page, "Dinners");
  };
  await page.goto("/recipes");
  await openBook(page, "Dinners");
  await expect(rows(page)).toHaveText([/^Curry/, /^Dal/, /^Lasagna/]);

  await deleteGroup("Lasagna", "Ungroup");
  await expect(rows(page)).toHaveText([/^Classic Lasagna/, /^Curry/, /^Dal/]);
  await deleteGroup("Curry", "Delete recipes");
  await expect(rows(page)).toHaveText([/^Classic Lasagna/, /^Dal/]);
  await views(page).getByRole("link", { name: "Recipe books" }).click();
  await expect(bookList(page).getByRole("link")).toHaveText([/^Dinners.*2 recipes$/]);
});

test("a deleted book keeps its variant groups and their recipes", async ({ page, request }) => {
  const lasagna = await createGroup(request, "Lasagna");
  await createRecipe(request, "Classic lasagna", { variantGroupId: lasagna });
  const { id } = await createBook(request, "Dinners");
  await fileGroup(request, id, lasagna);

  await page.goto(`/recipes/books/${id}`);
  await chooseAction(page, "Dinners", "Delete");
  await page.getByRole("dialog", { name: "Delete Dinners?" }).getByRole("button", { name: "Delete book" }).click();
  await expect(page.getByText(/No recipe books yet/)).toBeVisible();
  await views(page).getByRole("link", { name: "All recipes" }).click();
  await groupRow(page, "Lasagna").click();
  await expect(variants(page, "Lasagna")).toHaveText([/^Classic lasagna/]);
});

test("offline, a book's group still opens, and filing and removing it are off", async ({ page, context, request }) => {
  const lasagna = await createGroup(request, "Lasagna");
  await createRecipe(request, "Classic lasagna", { variantGroupId: lasagna });
  const { id } = await createBook(request, "Dinners");
  await fileGroup(request, id, lasagna);
  await page.goto(`/recipes/books/${id}`);
  await expect(groupRow(page, "Lasagna")).toBeVisible();

  await context.setOffline(true);
  await expectRemovalOff(page, "Lasagna");
  await groupRow(page, "Lasagna").click();
  await expect(variants(page, "Lasagna")).toHaveText([/^Classic lasagna/]);
  await views(page).getByRole("link", { name: "All recipes" }).click();
  await groupRow(page, "Lasagna").click();
  await expect(page.getByRole("button", { name: "Add to recipe book" })).toBeDisabled();
});

test("a recipe's screen links to the books it is in, on its own or through its group", async ({ page, request }) => {
  const lasagna = await createGroup(request, "Lasagna");
  const protein = await createRecipe(request, "High-protein lasagna", { variantGroupId: lasagna });
  const dinners = await createBook(request, "Dinners");
  const freezer = await createBook(request, "Freezer");
  await createBook(request, "Soups");
  const inBooks = page.getByRole("list", { name: "In recipe books" });

  await page.goto(`/recipes/${protein}`);
  await expect(page.getByRole("button", { name: "Add to recipe book" })).toBeVisible();
  await expect(inBooks).toHaveCount(0);
  await addToBook(page, "Freezer");
  await expect(inBooks.getByRole("link")).toHaveText(["Freezer"]);

  await fileGroup(request, freezer.id, lasagna);
  await fileGroup(request, dinners.id, lasagna);
  await page.reload();
  await expect(inBooks.getByRole("link")).toHaveText(["Dinners", "Freezer"]);
  await inBooks.getByRole("link", { name: "Dinners" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Dinners", exact: true })).toBeVisible();
});

test("adding a plan meal can keep to one recipe book", async ({ page, request }) => {
  const lasagna = await createGroup(request, "Lasagna");
  const curry = await createGroup(request, "Curry");
  await createRecipe(request, "Classic lasagna", { variantGroupId: lasagna });
  await createRecipe(request, "Vegan lasagna", { variantGroupId: lasagna, tags: ["vegan"] });
  const green = await createRecipe(request, "Green curry", { variantGroupId: curry });
  await createRecipe(request, "Red curry", { variantGroupId: curry });
  const dal = await createRecipe(request, "Dal", { tags: ["quick"] });
  await createRecipe(request, "Soup", { tags: ["winter"] });
  const dinners = await createBook(request, "Dinners");
  await createBook(request, "Ideas");
  await file(request, dinners.id, dal, green);
  await fileGroup(request, dinners.id, lasagna);
  const plan = await createPlan(request, "Week");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [] }] });

  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Monday", { exact: true }).click();
  await page.getByRole("button", { name: "Add meal", exact: true }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("button", { name: "Change recipe", exact: true }).click();
  const shown = sheet.getByRole("list", { name: "Recipes", exact: true }).locator(":scope > li");
  const book = sheet.getByRole("combobox", { name: "Recipe book" });
  const pickBook = async (name: string) => {
    await book.click();
    await page.getByRole("option", { name, exact: true }).click();
  };
  await expect(book).toHaveText("All recipes");
  await expect(shown).toHaveText([/^Curry/, /^Dal/, /^Lasagna/, /^Soup/]);

  await pickBook("Dinners");
  await expect(shown).toHaveText([/^Dal/, /^Green curry/, /^Lasagna.*2 variants/]);
  await expect(sheet.getByRole("group", { name: "Filter by tag" }).getByRole("button")).toHaveText(["quick", "vegan"]);
  const search = sheet.getByRole("searchbox", { name: "Search recipes" });
  await search.fill("soup");
  await expect(sheet.getByText("No recipes match.")).toBeVisible();
  await search.fill("");
  await pickBook("Ideas");
  await expect(sheet.getByText("No recipes in this book yet.")).toBeVisible();
  await pickBook("All recipes");
  await expect(shown).toHaveCount(4);

  await pickBook("Dinners");
  expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);
  await shown.getByRole("button", { name: /^Green curry/ }).click();
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(sheet).toBeHidden();
  await expect(page.getByRole("list", { name: "Meals on Monday" })).toContainText("Green curry");
});
