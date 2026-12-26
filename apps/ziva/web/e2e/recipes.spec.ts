import { expect } from "@playwright/test";
import { test } from "./own-server";
import { installRetryClock, untilRetriesGiveUp } from "./retries";

test("finds a recipe with search and tag chips and reads its whole recipe", async ({ page, request }) => {
  const created = await request.post("/api/recipes", { data: {
    name: "Red lentil soup", servings: 2.5, tags: ["vegan", "soup"],
    macroOverride: { calories: 320, protein: 18.5, carbs: 45, fat: 6 },
    ingredients: [{ amount: 500, unit: "g", name: "lentils" }, { amount: 2, name: "lemons" }],
    description: "Simmer **slowly**.\n\nServe warm.",
  } });
  expect(created.status()).toBe(201);
  const { id } = await created.json();
  await request.post("/api/recipes", { data: { name: "Green soup", tags: ["vegan"] } });
  await request.post("/api/recipes", { data: { name: "Red cake", tags: ["sweet"] } });
  await page.goto("/");
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Recipes" }).click();
  const recipes = page.getByRole("list", { name: "Recipes", exact: true });
  await expect(recipes.getByRole("link")).toHaveCount(3);
  const vegan = page.getByRole("group", { name: "Filter by tag" }).getByRole("button", { name: "vegan", exact: true });
  await vegan.click();
  await expect(vegan).toHaveAttribute("aria-pressed", "true");
  await expect(recipes.getByRole("link")).toHaveCount(2);
  await page.getByRole("searchbox", { name: "Search recipes" }).fill("RED");
  await expect(recipes.getByRole("link")).toHaveCount(1);
  await page.getByRole("searchbox").fill("missing");
  await expect(page.getByText("No recipes match.")).toBeVisible();
  await page.getByRole("searchbox").fill("red");
  await recipes.getByRole("link", { name: /Red lentil soup/ }).click();
  await expect(page).toHaveURL(new RegExp(`/recipes/${id}$`));
  await expect(page.getByRole("heading", { name: "Red lentil soup", exact: true })).toBeVisible();
  await expect(page.getByText("2.5 servings", { exact: true })).toBeVisible();
  await expect(page.getByRole("list", { name: "Tags" }).getByRole("listitem")).toHaveText(["soup", "vegan"]);
  await expect(page.getByRole("region", { name: "Macros per serving" })).toContainText("320 kcal");
  await expect(page.getByRole("region", { name: "Macros per serving" })).toContainText("18.5 g");
  await expect(page.getByRole("region", { name: "Macros per serving" })).toContainText("45 g");
  await expect(page.getByRole("region", { name: "Macros per serving" })).toContainText("6 g");
  await expect(page.getByRole("list", { name: "Ingredients" }).getByRole("listitem")).toHaveText(["500 g lentils", "2 lemons"]);
  await expect(page.getByRole("region", { name: "Description" }).locator("strong")).toHaveText("slowly");
  await expect(page.getByText("Serve warm.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Edit basics" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { name: "Red lentil soup", exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Recipes", exact: true }).click();
  await expect(recipes.getByRole("link")).toHaveCount(3);
});

test("the library follows a new recipe, its new name and its tags without a reload", async ({ page }) => {
  await page.goto("/recipes");
  await expect(page.getByText("No recipes yet.")).toBeVisible();
  await page.getByRole("button", { name: "New recipe", exact: true }).click();
  await page.getByLabel("Recipe name").fill("Fresh soup");
  await page.getByRole("button", { name: "Create recipe" }).click();
  await expect(page.getByRole("heading", { name: "Fresh soup", exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Recipes", exact: true }).click();
  const rows = page.getByRole("list", { name: "Recipes", exact: true }).getByRole("listitem");
  await expect(rows).toHaveText([/^Fresh soup/]);
  await rows.getByRole("link").click();
  await page.getByRole("button", { name: "Edit basics" }).click();
  await page.getByLabel("Recipe name").fill("Cold soup");
  await page.getByLabel("Tags").fill("summer");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("link", { name: "Recipes", exact: true }).click();
  await expect(rows).toHaveText([/^Cold soup.*summer/]);
  await expect(page.getByRole("group", { name: "Filter by tag" }).getByRole("button")).toHaveText(["summer"]);
});

test("tapping another tag switches the filter, and tapping it again or clearing the search shows every recipe", async ({ page, request }) => {
  for (const [name, tags] of [["Soup", ["hot"]], ["Salad", ["cold"]], ["Bread", []]] as const) await request.post("/api/recipes", { data: { name, tags } });
  await page.goto("/recipes");
  const recipes = page.getByRole("list", { name: "Recipes", exact: true }).getByRole("link");
  const chip = (name: string) => page.getByRole("button", { name, exact: true });
  await expect(recipes).toHaveText([/^Bread/, /^Salad/, /^Soup/]);
  await chip("hot").click();
  await expect(recipes).toHaveText([/^Soup/]);
  await chip("cold").click();
  await expect(chip("hot")).toHaveAttribute("aria-pressed", "false");
  await expect(recipes).toHaveText([/^Salad/]);
  await chip("cold").click();
  await expect(recipes).toHaveCount(3);
  await page.getByRole("searchbox").fill("bread");
  await expect(recipes).toHaveText([/^Bread/]);
  await page.getByRole("searchbox").fill("");
  await expect(recipes).toHaveCount(3);
});

test("says so when the recipes can't be loaded or a recipe doesn't exist", async ({ page, context }) => {
  await page.goto("/recipes/999999999");
  await expect(page.getByRole("alert")).toHaveText("Recipe not found.");
  await context.route("**/api/recipes", (route) => route.abort());
  await installRetryClock(page);
  await page.goto("/recipes");
  await untilRetriesGiveUp(page, page.getByRole("alert"), "Couldn't load the recipes.");
  await expect(page.getByRole("button", { name: "New recipe", exact: true })).toBeVisible();
});
