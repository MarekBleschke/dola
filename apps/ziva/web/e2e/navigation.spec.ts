import { expect } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, createRecipe } from "./plans";

test("the root opens today's Intake in the shared section menu", async ({ page }) => {
  await page.goto("/");

  await expect(page).toHaveURL(/\/intake$/);
  const menu = page.getByRole("navigation", { name: "Sections", exact: true });
  await expect(menu.getByRole("link")).toHaveText(["Intake", "Plans", "Recipes", "Groceries", "Foods"]);
  await expect(menu.getByRole("link", { name: "Intake", exact: true })).toHaveAttribute("aria-current", "page");
  await expect(page.getByRole("heading", { name: "Intake", exact: true })).toBeVisible();
});

test("the shared shell isolates page layers and follows both system themes", async ({ page }) => {
  await page.goto("/intake");
  expect(await page.locator("#root").evaluate((root) => getComputedStyle(root).isolation)).toBe("isolate");
  expect(await page.locator("body").evaluate((body) => getComputedStyle(body).position)).toBe("relative");

  const active = page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Intake", exact: true });
  await page.emulateMedia({ colorScheme: "light" });
  const light = await active.evaluate((link) => getComputedStyle(link).backgroundColor);
  await page.emulateMedia({ colorScheme: "dark" });
  const dark = await active.evaluate((link) => getComputedStyle(link).backgroundColor);
  expect(light).not.toBe(dark);
  expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);
});


test("the section menu stays selected on detail routes and keeps every direct link", async ({ page, request }) => {
  const plan = await createPlan(request, "Weekend cooking");
  const recipeId = await createRecipe(request, "Soup", 2);
  const listResponse = await request.post("/api/grocery-lists", { data: { name: "Saturday shop" } });
  const list: { id: number } = await listResponse.json();
  const menu = page.getByRole("navigation", { name: "Sections", exact: true });
  const current = (label: string) => expect(menu.getByRole("link", { name: label, exact: true })).toHaveAttribute("aria-current", "page");

  await page.goto("/recipes");
  await current("Recipes");
  const plansLink = menu.getByRole("link", { name: "Plans", exact: true });
  await plansLink.focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/plans$/);
  await current("Plans");
  await expect(page.getByRole("link", { name: "Meal types", exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Meal types", exact: true }).click();
  await expect(page).toHaveURL(/\/meal-types$/);
  await current("Plans");

  await page.goto(`/recipes/${recipeId}/`);
  await current("Recipes");
  await expect(page.getByRole("heading", { name: "Soup", exact: true })).toBeVisible();
  await page.goto(`/groceries/${list.id}`);
  await current("Groceries");
  await menu.getByRole("link", { name: "Foods", exact: true }).tap();
  await expect(page).toHaveURL(/\/food-library$/);
  await current("Foods");

  await page.goto(`/intake/2024-01-03/`);
  await current("Intake");
  await page.goto(`/plans/${plan.id}/guide/`);
  await current("Plans");
  await page.goto("/guide/");
  await current("Plans");
});
