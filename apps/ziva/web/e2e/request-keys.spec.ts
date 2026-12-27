import { expect } from "@playwright/test";
import { loseNextAnswer } from "./lost-answers";
import { test } from "./own-server";

test("saves a new recipe once when its answer is lost and it is sent again", async ({ page, request }) => {
  await loseNextAnswer(page, "**/api/recipes");
  await page.goto("/recipes");
  await page.getByRole("button", { name: "New recipe", exact: true }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Recipe name").fill("Dal");
  await sheet.getByRole("button", { name: "Create recipe" }).click();
  await expect(sheet.getByRole("alert")).toContainText("Couldn't save the recipe.");
  // ziva has it already, and the form can't know.
  expect(await (await request.get("/api/recipes")).json()).toHaveLength(1);

  await sheet.getByRole("button", { name: "Create recipe" }).click();

  await expect(page).toHaveURL(/\/recipes\/\d+$/);
  await expect(page.getByRole("heading", { name: "Dal", exact: true })).toBeVisible();
  expect(await (await request.get("/api/recipes")).json()).toHaveLength(1);
});

test("duplicates a variant once when the answer is lost and it is sent again", async ({ page, request }) => {
  const group = await (await request.post("/api/variant-groups", { data: { name: "Dals" } })).json();
  const original = await (await request.post("/api/recipes", { data: { name: "Dal", variantGroupId: group.id } })).json();
  await loseNextAnswer(page, "**/duplicate-as-variant");
  await page.goto(`/recipes/${original.id}`);
  await page.getByRole("button", { name: "Duplicate as variant" }).click();
  const sheet = page.getByRole("dialog", { name: "Duplicate as variant" });
  await sheet.getByRole("textbox", { name: "Recipe name" }).fill("Red dal");
  await sheet.getByRole("button", { name: "Duplicate", exact: true }).click();
  await expect(sheet.getByRole("alert")).toBeVisible();

  await sheet.getByRole("button", { name: "Duplicate", exact: true }).click();

  await expect(page.getByRole("heading", { name: "Red dal", exact: true })).toBeVisible();
  expect(await (await request.get("/api/recipes")).json()).toHaveLength(2);
});

test("saves a new food once when its answer is lost and it is sent again", async ({ page, request }) => {
  await loseNextAnswer(page, "**/api/foods");
  await page.goto("/food-library");
  await page.getByRole("button", { name: "New food" }).click();
  const sheet = page.getByRole("dialog", { name: "New food" });
  await sheet.getByLabel("Food name").fill("Red lentils");
  for (const [field, value] of [["Calories", "350"], ["Protein", "24"], ["Fat", "1"], ["Carbs", "60"]] as const) await sheet.getByLabel(field).fill(value);
  // Without its key, a repeat would be refused for its own barcode.
  await sheet.getByLabel("Barcode (optional)").fill("5900259000002");
  await sheet.getByRole("button", { name: "Create food" }).click();
  await expect(sheet.getByRole("alert")).toContainText("Couldn't save the food.");
  expect(await (await request.get("/api/foods")).json()).toHaveLength(1);

  await sheet.getByRole("button", { name: "Create food" }).click();

  await expect(sheet).toBeHidden();
  expect(await (await request.get("/api/foods")).json()).toHaveLength(1);
});

test("creates a new plan once when its answer is lost and it is sent again", async ({ page, request }) => {
  await loseNextAnswer(page, "**/api/plans");
  await page.goto("/plans");
  await page.getByRole("button", { name: "New plan" }).click();
  const sheet = page.getByRole("dialog", { name: "New plan" });
  await sheet.getByLabel("Plan name").fill("Sample week");
  await sheet.getByRole("button", { name: "Create plan" }).click();
  await expect(sheet.getByRole("alert")).toBeVisible();
  expect(await (await request.get("/api/plans")).json()).toHaveLength(1);

  await sheet.getByRole("button", { name: "Create plan" }).click();

  await expect(page).toHaveURL(/\/plans\/\d+$/);
  expect(await (await request.get("/api/plans")).json()).toHaveLength(1);
});

test("duplicates a plan once when the answer is lost and it is sent again", async ({ page, request }) => {
  const source = await (await request.post("/api/plans", { data: { name: "Sample week" } })).json();
  await loseNextAnswer(page, "**/duplicate");
  await page.goto(`/plans/${source.id}`);
  await page.getByRole("button", { name: "Plan actions" }).click();
  const menu = page.getByRole("dialog", { name: "Plan actions" });
  await menu.getByRole("button", { name: "Duplicate" }).click();
  await expect(menu.getByRole("alert")).toBeVisible();

  await menu.getByRole("button", { name: "Duplicate" }).click();

  await expect(menu).toBeHidden();
  await expect(page).not.toHaveURL(new RegExp(`/plans/${source.id}$`));
  expect(await (await request.get("/api/plans")).json()).toHaveLength(2);
});
