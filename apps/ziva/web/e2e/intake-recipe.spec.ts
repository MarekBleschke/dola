import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";

// Saturday 5 December 2026, in the device's own time zone.
const today = new Date(2026, 11, 5, 9, 30);

test.use({ locale: "en-US" });

const chili = { name: "Chili con carne", servings: 4, macroOverride: { calories: 500, protein: 30, carbs: 40, fat: 20 } };
// No override and nothing counted: its macros are unknown.
const soup = { name: "Grandma's soup", servings: 4, ingredients: [{ amount: 1, unit: "l", name: "stock" }] };

function mealType(page: Page, name: string) {
  return page.getByRole("region", { name });
}

test("a recipe entry copies its recipe: its servings change from that copy, and editing the recipe leaves it alone", async ({ page, request }) => {
  const { id } = (await (await request.post("/api/recipes", { data: chili })).json()) as { id: number };
  await page.clock.setFixedTime(today);
  await page.goto("/intake");

  // Recipes are a section of the search.
  await mealType(page, "Lunch").getByRole("button", { name: "Add to Lunch" }).click();
  const add = page.getByRole("dialog", { name: "Add to Lunch" });
  await add.getByRole("button", { name: "Recipes", exact: true }).click();
  await add.getByRole("searchbox", { name: "Search recipes" }).fill("chili");
  await add.getByRole("list", { name: "Recipes" }).getByRole("button", { name: /^Chili con carne/ }).click();

  const addActions = add.getByRole("button", { name: "Add entry" }).locator("..");
  await addActions.getByRole("button", { name: "Choose another recipe" }).click();
  await add.getByRole("searchbox", { name: "Search recipes" }).fill("chili");
  await add.getByRole("list", { name: "Recipes" }).getByRole("button", { name: /^Chili con carne/ }).click();

  // Servings take fractions with a decimal comma, and the macros follow as I type.
  await expect(add.getByText("500 kcal per serving")).toBeVisible();
  await expect(add.getByLabel("Servings")).toHaveValue("1");
  await add.getByLabel("Servings").fill("1,5");
  await expect(add.getByRole("status")).toHaveText("750 kcal · P 45 · F 30 · C 60");
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await add.getByRole("button", { name: "Add entry" }).click();
  await expect(add).toBeHidden();

  const lunch = mealType(page, "Lunch");
  const entry = lunch.getByRole("button", { name: /^Chili con carne/ });
  await expect(entry).toHaveAccessibleDescription("1.5 servings · 750 kcal · P 45 · F 30 · C 60");
  const totals = mealType(page, "Day totals");
  await expect(totals).toContainText("750 kcal");

  // Change its servings.
  await entry.click();
  const edit = page.getByRole("dialog", { name: "Edit entry" });
  await expect(edit.getByLabel("Servings")).toHaveValue("1.5");
  await edit.getByLabel("Servings").fill("0.5");
  await expect(edit.getByRole("status")).toHaveText("250 kcal · P 15 · F 10 · C 20");
  await edit.getByRole("button", { name: "Save entry" }).click();
  await expect(edit).toBeHidden();
  await expect(entry).toHaveAccessibleDescription("0.5 servings · 250 kcal · P 15 · F 10 · C 20");
  await expect(totals).toContainText("250 kcal");

  // Its recipe is one tap away. Edit it: the entry keeps the macros it copied.
  await lunch.getByRole("link", { name: "Open recipe: Chili con carne" }).click();
  await expect(page).toHaveURL(new RegExp(`/recipes/${id}$`));
  await page.getByRole("button", { name: "Edit basics" }).click();
  const basics = page.getByRole("dialog", { name: "Basics" });
  await basics.getByLabel("Recipe name").fill("Hot chili");
  await basics.getByLabel("Calories").fill("900");
  await basics.getByRole("button", { name: "Save", exact: true }).click();
  await expect(basics).toBeHidden();

  await page.goto("/intake");
  await expect(entry).toHaveAccessibleDescription("0.5 servings · 250 kcal · P 15 · F 10 · C 20");
  await entry.click();
  await expect(edit.getByText("500 kcal per serving")).toBeVisible();
  await edit.getByLabel("Servings").fill("2");
  await edit.getByRole("button", { name: "Save entry" }).click();
  await expect(edit).toBeHidden();
  await expect(entry).toHaveAccessibleDescription("2 servings · 1000 kcal · P 60 · F 40 · C 80");
});

test("a recipe with unknown macros adds nothing and warns, until its kcal are typed by hand", async ({ page, request }) => {
  await request.post("/api/recipes", { data: soup });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  await mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" }).click();
  const breakfast = page.getByRole("dialog", { name: "Add to Breakfast" });
  await breakfast.getByRole("button", { name: "Calorie entry" }).click();
  await breakfast.getByLabel("Name").fill("Coffee");
  await breakfast.getByLabel("Calories (kcal)").fill("30");
  await breakfast.getByRole("button", { name: "Add entry" }).click();
  await expect(breakfast).toBeHidden();

  await mealType(page, "Dinner").getByRole("button", { name: "Add to Dinner" }).click();
  const add = page.getByRole("dialog", { name: "Add to Dinner" });
  await add.getByRole("button", { name: "Recipes", exact: true }).click();
  await add.getByRole("searchbox", { name: "Search recipes" }).fill("grandma");
  await add.getByRole("list", { name: "Recipes" }).getByRole("button", { name: /^Grandma's soup/ }).click();
  await expect(add.getByText("Its macros are unknown, so this entry will add nothing until you type its kcal by hand.")).toBeVisible();
  await add.getByLabel("Servings").fill("2");
  await add.getByRole("button", { name: "Add entry" }).click();
  await expect(add).toBeHidden();

  const dinner = mealType(page, "Dinner");
  const entry = dinner.getByRole("button", { name: /^Grandma's soup/ });
  await expect(entry).toHaveAccessibleDescription("2 servings · Unknown macros: adds nothing");
  const totals = mealType(page, "Day totals");
  await expect(totals).toContainText("30 kcal");

  await entry.click();
  const edit = page.getByRole("dialog", { name: "Edit entry" });
  await expect(edit.getByText("Grandma's soup has unknown macros, so it adds nothing. Type its kcal by hand.")).toBeVisible();
  await edit.getByRole("button", { name: "Type kcal by hand" }).click();
  await expect(edit.getByLabel("Name")).toHaveValue("Grandma's soup");
  await edit.getByLabel("Calories (kcal)").fill("420");
  await edit.getByLabel("Protein (g)").fill("15");
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await edit.getByRole("button", { name: "Save entry" }).click();
  await expect(edit).toBeHidden();

  // It is a calorie entry now, in the same place.
  await expect(entry).toHaveAccessibleDescription("420 kcal · P 15 · F 0 · C 0");
  await expect(totals).toContainText("450 kcal");
  await entry.click();
  await expect(edit.getByLabel("Calories (kcal)")).toHaveValue("420");
});

test("recipe hits group by variant group, and a variant-name search opens its group on the variant to log", async ({ page, request }) => {
  const group = (await (await request.post("/api/variant-groups", { data: { name: "Owsianka" } })).json()) as { id: number };
  for (const [name, calories] of [["Skyr z bananem", 400], ["Skyr z jabłkiem", 350]] as const) {
    await request.post("/api/recipes", { data: { name, servings: 1, variantGroupId: group.id, macroOverride: { calories, protein: 30, carbs: 50, fat: 8 } } });
  }
  await request.post("/api/recipes", { data: chili });
  await page.clock.setFixedTime(today);
  await page.goto("/intake");

  await mealType(page, "Breakfast").getByRole("button", { name: "Add to Breakfast" }).click();
  const add = page.getByRole("dialog", { name: "Add to Breakfast" });
  await add.getByRole("button", { name: "Recipes", exact: true }).click();
  const search = add.getByRole("searchbox", { name: "Search recipes" });
  const recipes = add.getByRole("list", { name: "Recipes" });

  // The group's name finds its variants as one collapsed row.
  await search.fill("owsianka");
  const row = recipes.getByRole("button", { name: /^Owsianka/ });
  await expect(recipes.locator(":scope > li")).toHaveCount(1);
  await expect(row).toHaveAttribute("aria-expanded", "false");
  await expect(row).toHaveAccessibleDescription(/2 variants · 350–400 kcal · P /);
  await row.click();
  const variants = add.getByRole("list", { name: "Variants of Owsianka" });
  await expect(variants.getByRole("button")).toHaveText(["Skyr z jabłkiem", "Skyr z bananem"]);
  await expect(variants.getByRole("button", { name: "Skyr z jabłkiem" })).toHaveAccessibleDescription(/350 kcal · P 30 /);
  await expect(variants.getByRole("button", { name: "Skyr z bananem" })).toHaveAccessibleDescription(/400 kcal · P 30 /);

  // A variant's own name opens its group on it.
  await search.fill("banan");
  await expect(row).toHaveAttribute("aria-expanded", "true");
  const banana = variants.getByRole("button", { name: /Skyr z bananem/ });
  await expect(banana).toHaveAttribute("data-highlighted", "");
  await banana.click();
  await expect(add.getByText("400 kcal per serving")).toBeVisible();
  await add.getByRole("button", { name: "Add entry" }).click();
  await expect(add).toBeHidden();

  // The entry is a copy of the variant alone.
  await expect(mealType(page, "Breakfast").getByRole("listitem").filter({ has: page.getByRole("button", { name: /^Skyr z bananem/ }) })).toHaveText("Skyr z bananem1 serving · 400 kcal · P 30 · F 8 · C 50");
});
