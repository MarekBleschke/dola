import { expect, type APIRequestContext, type Locator, type Page } from "@playwright/test";
import { dragByKeyboard } from "./drag";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan } from "./plans";

test("creates a recipe and saves each authoring sheet with reordered ingredients", async ({ page }) => {
  await page.goto("/recipes");
  await page.getByRole("button", { name: "New recipe", exact: true }).click();
  let sheet = page.getByRole("dialog");
  await sheet.getByLabel("Recipe name").fill("Device soup");
  await sheet.getByRole("button", { name: "Create recipe" }).click();
  await expect(page).toHaveURL(/\/recipes\/\d+$/);
  await page.getByRole("button", { name: "Edit basics" }).click();
  sheet = page.getByRole("dialog", { name: "Basics" });
  await sheet.getByLabel("Servings", { exact: true }).fill("2.5");
  await sheet.getByLabel("Calories").fill("310");
  await sheet.getByLabel("Protein").fill("12");
  await sheet.getByLabel("Carbs").fill("40");
  await sheet.getByLabel("Fat").fill("8");
  await sheet.getByLabel("Tags").fill("soup, vegan");
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toHaveCount(0);
  await expect(page.getByText("2.5 servings", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  sheet = page.getByRole("dialog", { name: "Ingredients" });
  await sheet.getByLabel("Quick add").fill("500g lentils");
  await sheet.getByLabel("Quick add").press("Enter");
  await expect(sheet.getByRole("textbox", { name: "Ingredient name", exact: true })).toHaveValue("lentils");
  await sheet.getByLabel("Quick add").fill("2 lemons");
  await sheet.getByLabel("Quick add").press("Enter");
  await expect(sheet.getByRole("textbox", { name: "Ingredient name", exact: true }).nth(1)).toHaveValue("lemons");
  await sheet.getByLabel("Quick add").fill("salt");
  await sheet.getByLabel("Quick add").press("Enter");
  await expect(sheet.getByRole("textbox", { name: "Ingredient name", exact: true }).nth(2)).toHaveValue("salt");
  await sheet.getByRole("button", { name: "Remove ingredient" }).last().click();
  const handles = sheet.getByRole("button", { name: "Reorder ingredient" });
  await handles.last().scrollIntoViewIfNeeded();
  const from = await handles.last().boundingBox();
  const to = await handles.first().boundingBox();
  if (!from || !to) throw new Error("Ingredient drag handles are missing");
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 12 });
  await page.mouse.up();
  await expect(sheet.getByRole("textbox", { name: "Ingredient name", exact: true }).first()).toHaveValue("lemons");
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await expect(ingredientRows(sheet).first()).toHaveCSS("animation-name", "none");
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toHaveCount(0);
  await expect(page.getByRole("list", { name: "Ingredients" }).getByRole("listitem")).toHaveText(["2 lemons", "500 g lentils"]);
  await page.getByRole("button", { name: "Edit description" }).click();
  sheet = page.getByRole("dialog", { name: "Description" });
  await sheet.getByRole("textbox", { name: "Description", exact: true }).fill("Cook **slowly**.");
  await sheet.getByRole("tab", { name: "Preview" }).click();
  await expect(sheet.locator("strong")).toHaveText("slowly");
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toHaveCount(0);
  await page.reload();
  await expect(page.locator("strong")).toHaveText("slowly");
  await page.getByRole("button", { name: "Delete recipe", exact: true }).click();
  await page.getByRole("dialog", { name: "Delete recipe" }).getByRole("button", { name: "Delete recipe", exact: true }).click();
  await expect(page).toHaveURL(/\/recipes$/);
  await expect(page.getByText("No recipes yet.")).toBeVisible();
});

test("reports a stale sheet save and disables authoring offline without queuing changes", async ({ page, request, context }) => {
  const response = await request.post("/api/recipes", { data: { name: "Soup" } });
  const recipe = await response.json();
  await page.goto(`/recipes/${recipe.id}`);
  await page.getByRole("button", { name: "Edit basics" }).click();
  const sheet = page.getByRole("dialog", { name: "Basics" });
  await sheet.getByLabel("Recipe name").fill("My edit");
  await request.put(`/api/recipes/${recipe.id}`, { data: { name: "Newer soup", revision: recipe.revision } });
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet.getByRole("alert")).toContainText("your edits weren't saved");
  await expect(sheet.getByLabel("Recipe name")).toHaveValue("Newer soup");
  await sheet.getByLabel("Recipe name").fill("Offline edit");
  await context.setOffline(true);
  await expect(sheet.getByRole("button", { name: "Save", exact: true })).toBeDisabled();
  await sheet.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("button", { name: "Edit basics" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Edit ingredients" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Edit description" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Delete recipe", exact: true })).toBeDisabled();
  await page.getByRole("link", { name: "Recipes", exact: true }).click();
  await expect(page.getByRole("button", { name: "New recipe", exact: true })).toBeDisabled();
  await context.setOffline(false);
  await expect(page.getByRole("button", { name: "New recipe", exact: true })).toBeEnabled();
  expect((await (await request.get(`/api/recipes/${recipe.id}`)).json()).name).toBe("Newer soup");
});

test("warns about plans before deleting a recipe", async ({ page, request }) => {
  const response = await request.post("/api/recipes", { data: { name: "Used soup" } });
  const { id } = await response.json();
  const plan = await createPlan(request, "Lunch prep");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: id, servings: 1 }] }], cookOrder: [id] });
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Delete recipe", exact: true }).click();
  const warning = page.getByRole("dialog", { name: "Delete recipe" });
  await expect(warning).toContainText("Used by 1 plan (Lunch prep). 1 meal becomes a placeholder named Used soup.");
  await warning.getByRole("button", { name: "Cancel" }).click();
  await expect(warning).toHaveCount(0);
  await page.getByRole("button", { name: "Delete recipe", exact: true }).click();
  await warning.getByRole("button", { name: "Delete recipe", exact: true }).click();
  await expect(page).toHaveURL(/\/recipes$/);
  const saved = await (await request.get(`/api/plans/${plan.id}`)).json();
  expect(saved.days[0].meals[0].placeholderName).toBe("Used soup");
});

test("clears the macro override, so the macros show as unknown and the plan warns", async ({ page, request }) => {
  const response = await request.post("/api/recipes", { data: { name: "Mystery stew", servings: 1, macroOverride: { calories: 320, protein: 18, carbs: 45, fat: 6 } } });
  const { id } = await response.json();
  const plan = await createPlan(request, "Stew week");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: id, servings: 1 }] }], cookOrder: [id] });
  await page.goto(`/recipes/${id}`);
  const macros = page.getByRole("region", { name: "Macros per serving" });
  await expect(macros).toContainText("320 kcal");
  await page.getByRole("button", { name: "Edit basics" }).click();
  const sheet = page.getByRole("dialog", { name: "Basics" });
  await sheet.getByRole("button", { name: "Restore computed macros" }).click();
  await expect(sheet.getByLabel("Calories")).toHaveValue("");
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toHaveCount(0);
  await expect(macros).toContainText("Unknown");
  await expect(macros).not.toContainText("kcal");
  await page.goto(`/plans/${plan.id}/guide`);
  await page.getByRole("button", { name: /Mystery stew/ }).click();
  await expect(page.getByRole("list", { name: "Warnings for Mystery stew" })).toContainText("Mystery stew has unknown macros, so it adds nothing to the totals");
});

test("refuses an override missing a value, and a new recipe starts with unknown macros", async ({ page }) => {
  await page.goto("/recipes");
  await page.getByRole("button", { name: "New recipe", exact: true }).click();
  await page.getByRole("dialog").getByLabel("Recipe name").fill("Half soup");
  await page.getByRole("dialog").getByRole("button", { name: "Create recipe" }).click();
  await expect(page).toHaveURL(/\/recipes\/\d+$/);
  await expect(page.getByRole("region", { name: "Macros per serving" })).toContainText("Unknown");
  await page.getByRole("button", { name: "Edit basics" }).click();
  const sheet = page.getByRole("dialog", { name: "Basics" });
  await sheet.getByLabel("Calories").fill("300");
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet.getByRole("alert").filter({ hasText: "Enter all four macros" })).toHaveText("Enter all four macros, or clear them to leave the macros unknown.");
  await sheet.getByLabel("Protein").fill("10");
  await sheet.getByLabel("Carbs").fill("40");
  await sheet.getByLabel("Fat").fill("8");
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Macros per serving" })).toContainText("300 kcal");
});

type RecipeFields = { name: string; servings?: number; ingredients?: { amount: number; unit?: string; name: string }[]; macroOverride?: Record<"calories" | "protein" | "carbs" | "fat", number> };

async function storedRecipe(request: APIRequestContext, data: RecipeFields) {
  const response = await request.post("/api/recipes", { data });
  expect(response.status()).toBe(201);
  return await response.json() as RecipeFields & { id: number; revision: number };
}

async function openSheet(page: Page, id: number, section: "Basics" | "Ingredients") {
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: `Edit ${section.toLowerCase()}` }).click();
  return page.getByRole("dialog", { name: section });
}

const save = (sheet: Locator) => sheet.getByRole("button", { name: "Save", exact: true }).click();
const ingredientRows = (sheet: Locator) => sheet.getByRole("list", { name: "Ingredients" }).getByRole("listitem");

async function expectRows(sheet: Locator, ...rows: [amount: string, unit: string, name: string][]) {
  await expect(ingredientRows(sheet)).toHaveCount(rows.length);
  for (const [index, [amount, unit, name]] of rows.entries()) {
    const row = ingredientRows(sheet).nth(index);
    await expect(row.getByLabel("Amount")).toHaveValue(amount);
    await expect(row.getByLabel("Unit")).toHaveValue(unit);
    await expect(row.getByLabel("Ingredient name")).toHaveValue(name);
  }
}

async function quickAdd(sheet: Locator, ...lines: string[]) {
  for (const line of lines) {
    await sheet.getByLabel("Quick add").fill(line);
    await sheet.getByLabel("Quick add").press("Enter");
  }
}

test("a recipe that can't be saved shows every problem at its field, until they are fixed", async ({ page }) => {
  await page.goto("/recipes");
  await page.getByRole("button", { name: "New recipe", exact: true }).click();
  const creating = page.getByRole("dialog", { name: "New recipe" });
  await creating.getByRole("button", { name: "Create recipe" }).click();
  await expect(creating.getByLabel("Recipe name")).toHaveAccessibleDescription("Enter a recipe name.");
  await creating.getByLabel("Recipe name").fill("Soup");
  await creating.getByRole("button", { name: "Create recipe" }).click();
  await expect(page.getByText("1 serving", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "Edit basics" }).click();
  const basics = page.getByRole("dialog", { name: "Basics" });
  await basics.getByLabel("Recipe name").fill("");
  for (const servings of ["0", ""]) {
    await basics.getByLabel("Servings", { exact: true }).fill(servings);
    await save(basics);
    await expect(basics.getByLabel("Recipe name")).toHaveAccessibleDescription("Enter a recipe name.");
    await expect(basics.getByLabel("Servings", { exact: true })).toHaveAccessibleDescription("Servings must be more than 0.");
  }
  await basics.getByLabel("Recipe name").fill("Stew");
  await basics.getByLabel("Servings", { exact: true }).fill("2");
  await save(basics);
  await expect(basics).toBeHidden();
  await expect(page.getByRole("heading", { name: "Stew", exact: true })).toBeVisible();
});

test("an ingredient's problem stays with its row when rows move and leaves with it", async ({ page, request }) => {
  const { id } = await storedRecipe(request, { name: "Cake" });
  const sheet = await openSheet(page, id, "Ingredients");
  await quickAdd(sheet, "0 flour", "2 eggs", "1 salt");
  await expect(ingredientRows(sheet)).toHaveCount(3);
  await ingredientRows(sheet).nth(2).getByLabel("Ingredient name").fill("");
  await save(sheet);
  const amountProblem = "Enter an amount above 0.";
  await expect(ingredientRows(sheet).nth(0).getByLabel("Amount")).toHaveAccessibleDescription(amountProblem);
  await expect(ingredientRows(sheet).nth(2).getByLabel("Ingredient name")).toHaveAccessibleDescription("Enter an ingredient name.");

  // From the keyboard, which the handle works with too.
  await dragByKeyboard(page, ingredientRows(sheet).nth(0).getByRole("button", { name: "Reorder ingredient" }), "ArrowDown");
  await expect(ingredientRows(sheet).nth(0).getByLabel("Ingredient name")).toHaveValue("eggs");
  await expect(ingredientRows(sheet).nth(1).getByLabel("Amount")).toHaveAccessibleDescription(amountProblem);

  await ingredientRows(sheet).nth(1).getByRole("button", { name: "Remove ingredient" }).click();
  await expect(sheet.getByText(amountProblem)).toBeHidden();
  await expect(ingredientRows(sheet).nth(1).getByLabel("Ingredient name")).toHaveAccessibleDescription("Enter an ingredient name.");
  await ingredientRows(sheet).nth(1).getByLabel("Ingredient name").fill("salt");
  await save(sheet);
  await expect(sheet).toBeHidden();
  await expect(page.getByRole("list", { name: "Ingredients" }).getByRole("listitem")).toHaveText(["2 eggs", "1 salt"]);
});

test("ingredient rows are changed, removed and added, and keep the unit and show grouped amounts", async ({ page, request }) => {
  const { id } = await storedRecipe(request, { name: "Soup", ingredients: [{ amount: 500, unit: "g", name: "lentils" }, { amount: 2, name: "lemons" }] });
  const sheet = await openSheet(page, id, "Ingredients");
  await ingredientRows(sheet).nth(0).getByLabel("Amount").fill("1500");
  await ingredientRows(sheet).nth(0).getByLabel("Unit").fill("ml");
  await ingredientRows(sheet).nth(0).getByLabel("Ingredient name").fill("stock");
  await ingredientRows(sheet).nth(1).getByRole("button", { name: "Remove ingredient" }).click();
  await quickAdd(sheet, "1tbsp cumin");
  await expectRows(sheet, ["1,500", "ml", "stock"], ["1", "tbsp", "cumin"]);
  await save(sheet);
  await expect(sheet).toBeHidden();
  await page.reload();
  // The recipe reads in a larger unit. The editor keeps the unit that was typed.
  await expect(page.getByRole("list", { name: "Ingredients" }).getByRole("listitem")).toHaveText(["1.5 L stock", "1 tbsp cumin"]);
  await page.getByRole("button", { name: "Edit ingredients" }).click();
  await expectRows(sheet, ["1,500", "ml", "stock"], ["1", "tbsp", "cumin"]);
});

test("the quick-add line previews what the server read, warns about a unit-like name, and adds on Enter", async ({ page, request }) => {
  const { id } = await storedRecipe(request, { name: "Pancakes" });
  const sheet = await openSheet(page, id, "Ingredients");
  const line = sheet.getByLabel("Quick add");
  const preview = sheet.getByRole("group", { name: "Stored as" });
  const warning = sheet.getByText(/starts with "ml", which looks like a unit/);
  await line.fill("2x lemons");
  await expect(preview).toHaveText("Amount2Namelemons");
  await line.fill("500 ml milk");
  await expect(preview).toHaveText("Amount500Nameml milk");
  await expect(warning).toBeVisible();
  await line.fill("500ml milk");
  await expect(preview).toHaveText("Amount500UnitmlNamemilk");
  await expect(warning).toBeHidden();
  await line.fill("");
  await expect(preview).toHaveText("");

  // A blank line adds nothing and saves nothing.
  await quickAdd(sheet, "   ");
  await expect(sheet).toBeVisible();
  await expect(ingredientRows(sheet)).toHaveCount(0);

  // The warning doesn't stop the line, and stays with its row until it's edited.
  await quickAdd(sheet, "500 ml milk");
  await expectRows(sheet, ["500", "", "ml milk"]);
  await expect(line).toHaveValue("");
  await expect(line).toBeFocused();
  await expect(ingredientRows(sheet).getByText(/looks like a unit/)).toBeVisible();
  await ingredientRows(sheet).getByLabel("Ingredient name").fill("milk");
  await expect(warning).toBeHidden();
});

test("quick-add lines land in the order typed, and one the server can't read stays in place", async ({ page, request }) => {
  const { id } = await storedRecipe(request, { name: "Pancakes" });
  const sheet = await openSheet(page, id, "Ingredients");
  let answerMilk = () => {};
  const milkHeld = new Promise<void>((resolve) => { answerMilk = resolve; });
  await page.route("**/api/ingredients/parse", async (route) => {
    if ((route.request().postDataJSON() as { line: string }).line === "500ml milk") await milkHeld;
    await route.continue();
  });
  await quickAdd(sheet, "500ml milk");
  // Read for its preview before the milk is answered, so it could be added first.
  const lemonsRead = page.waitForResponse((response) => response.request().postData()?.includes("2x lemons") === true);
  await sheet.getByLabel("Quick add").fill("2x lemons");
  await lemonsRead;
  await sheet.getByLabel("Quick add").press("Enter");
  await expect(sheet.getByLabel("Quick add")).toHaveValue("");
  answerMilk();
  await expectRows(sheet, ["500", "ml", "milk"], ["2", "", "lemons"]);

  await page.unroute("**/api/ingredients/parse");
  await page.route("**/api/ingredients/parse", (route) => route.abort());
  await quickAdd(sheet, "3 eggs");
  await expect(sheet.getByRole("alert")).toHaveText("Couldn't read that line.");
  await expect(sheet.getByLabel("Quick add")).toHaveValue("3 eggs");
  await expect(ingredientRows(sheet)).toHaveCount(2);
});

test("dragged ingredient rows slide the others aside, and the moved one flashes", async ({ page, request }) => {
  const { id } = await storedRecipe(request, { name: "Cake", ingredients: ["flour", "eggs", "lemons"].map((name) => ({ amount: 1, name })) });
  const sheet = await openSheet(page, id, "Ingredients");
  await expect(ingredientRows(sheet)).toHaveCount(3);
  const handles = sheet.getByRole("button", { name: "Reorder ingredient" });
  const from = await handles.first().boundingBox();
  const to = await handles.last().boundingBox();
  if (!from || !to) throw new Error("Ingredient drag handles are missing");
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 12 });
  // A row that hasn't moved still has a transform, of zero.
  await expect(ingredientRows(sheet).nth(1)).toHaveCSS("transition-duration", "0.3s");
  await expect(ingredientRows(sheet).nth(1)).toHaveAttribute("style", /translateY\(-\d+/);
  await page.mouse.up();
  await expect(ingredientRows(sheet).nth(2)).toHaveCSS("animation-name", "ui-landed");
  await expectRows(sheet, ["1", "", "eggs"], ["1", "", "lemons"], ["1", "", "flour"]);
});

test("after a stale save the sheet carries on from the newer recipe, without its earlier problems", async ({ page, request }) => {
  const recipe = await storedRecipe(request, { name: "Original" });
  const sheet = await openSheet(page, recipe.id, "Basics");
  const servings = sheet.getByLabel("Servings", { exact: true });
  await servings.fill("0");
  await save(sheet);
  await expect(servings).toHaveAccessibleDescription("Servings must be more than 0.");
  expect((await request.put(`/api/recipes/${recipe.id}`, { data: { name: "Newer", servings: 6, revision: recipe.revision } })).ok()).toBeTruthy();
  await sheet.getByLabel("Recipe name").fill("");
  await save(sheet);
  await expect(sheet.getByRole("alert")).toHaveText("This recipe changed elsewhere, so your edits weren't saved. This is the newer version.");
  await expect(sheet.getByLabel("Recipe name")).toHaveValue("Newer");
  await expect(servings).toHaveValue("6");
  await expect(sheet.getByText("Servings must be more than 0.")).toBeHidden();
  await expect(sheet.getByText("Enter a recipe name.")).toBeHidden();

  await servings.fill("8");
  await save(sheet);
  await expect(sheet).toBeHidden();
  await expect(page.getByRole("heading", { name: "Newer", exact: true })).toBeVisible();
  await expect(page.getByText("8 servings", { exact: true })).toBeVisible();
});

test("a stale save keeps the edits in the sheet if the newer recipe can't be loaded", async ({ page, request }) => {
  const recipe = await storedRecipe(request, { name: "Original" });
  const sheet = await openSheet(page, recipe.id, "Basics");
  await sheet.getByLabel("Recipe name").fill("Stale");
  await request.put(`/api/recipes/${recipe.id}`, { data: { name: "Newer", revision: recipe.revision } });
  await page.route("**/api/recipes/*", (route) => route.request().method() === "GET" ? route.abort() : route.continue());
  await save(sheet);
  await expect(sheet.getByRole("alert")).toHaveText("This recipe changed elsewhere, so your edits weren't saved. Reload the page to see the newer version.");
  await expect(sheet.getByLabel("Recipe name")).toHaveValue("Stale");
});

// Opens a plan from the home page, within the app, so what it read before is kept.
async function openPlan(page: Page, name: string) {
  await page.getByRole("link", { name: "ziva", exact: true }).click();
  await page.getByRole("main").getByRole("link", { name: /^Plans/ }).click();
  await page.getByRole("link", { name: new RegExp(`^${name}`) }).click();
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByText("Monday", { exact: true }).click();
  return page.getByRole("list", { name: "Meals on Monday" }).getByRole("listitem");
}

async function openRecipe(page: Page, name: string) {
  await page.getByRole("link", { name: "ziva", exact: true }).click();
  await page.getByRole("main").getByRole("link", { name: /^Recipes/ }).click();
  await page.getByRole("link", { name: new RegExp(`^${name}`) }).click();
}

test("a recipe edit reaches the plans opened earlier without a reload", async ({ page, request }) => {
  const { id } = await storedRecipe(request, { name: "Stew", macroOverride: { calories: 100, protein: 5, carbs: 10, fat: 2 } });
  const mealTypeId = await firstMealTypeId(request);
  const plan = await savePlan(request, { ...(await createPlan(request, "First plan")), days: [{ label: "Monday", meals: [{ mealTypeId, recipeId: id, servings: 2 }] }] });
  await page.goto("/");
  await expect(await openPlan(page, plan.name)).toContainText(["Stew"]);
  await openRecipe(page, "Stew");
  await page.getByRole("button", { name: "Edit basics" }).click();
  const sheet = page.getByRole("dialog", { name: "Basics" });
  await sheet.getByLabel("Recipe name").fill("Renamed stew");
  await sheet.getByLabel("Calories").fill("250");
  await save(sheet);
  await expect(sheet).toBeHidden();
  await expect(await openPlan(page, plan.name)).toContainText(["Renamed stew"]);
  await page.getByRole("link", { name: "Plans", exact: true }).click();
  const firstPlan = page.getByRole("list", { name: "Plans", exact: true }).getByRole("listitem").filter({ hasText: "First plan" });
  await expect(firstPlan).toContainText("500 kcal");
});

test("a deleted recipe's meals become placeholders in every plan opened earlier, which still save", async ({ page, request }) => {
  const { id } = await storedRecipe(request, { name: "Soup" });
  const meal = { mealTypeId: await firstMealTypeId(request), recipeId: id, servings: 1.5 };
  const first = await savePlan(request, { ...(await createPlan(request, "First plan")), days: [{ label: "Monday", meals: [meal, meal] }], cookOrder: [id] });
  const second = await savePlan(request, { ...(await createPlan(request, "Second plan")), days: [{ label: "Monday", meals: [meal] }], cookOrder: [id] });
  await page.goto("/");
  await expect(await openPlan(page, first.name)).toHaveCount(2);
  await expect(await openPlan(page, second.name)).toHaveCount(1);
  await openRecipe(page, "Soup");
  // A double tap on Delete only asks.
  await page.getByRole("button", { name: "Delete recipe", exact: true }).dblclick();
  const warning = page.getByRole("dialog", { name: "Delete recipe" });
  await expect(warning).toContainText(/Used by 2 plans \((First plan, Second plan|Second plan, First plan)\)\. 3 meals become placeholders named Soup\./);
  expect((await request.get(`/api/recipes/${id}`)).status()).toBe(200);
  await warning.getByRole("button", { name: "Delete recipe", exact: true }).click();
  await expect(page.getByText("No recipes yet.")).toBeVisible();
  for (const [plan, count] of [[first, 2], [second, 1]] as const) {
    await expect(await openPlan(page, plan.name)).toHaveText(Array(count).fill(/Soup.*1\.5 servings · placeholder$/));
    await page.getByRole("button", { name: "Add day", exact: true }).click();
    await expect.poll(async () => (await (await request.get(`/api/plans/${plan.id}`)).json()).days.length).toBe(2);
    await expect(page.getByRole("alert")).toHaveCount(0);
    expect((await (await request.get(`/api/plans/${plan.id}`)).json()).cookOrder).toEqual([]);
  }
});
