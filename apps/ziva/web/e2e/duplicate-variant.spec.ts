import { expect } from "@playwright/test";
import { test } from "./own-server";

test("duplicates a grouped recipe as a variant, then edits the copy", async ({ page, request }) => {
  const group = await (await request.post("/api/variant-groups", { data: { name: "Owsianka" } })).json();
  const created = await request.post("/api/recipes", {
    data: {
      name: "Owsianka z bananem",
      servings: 2,
      tags: ["breakfast"],
      description: "Cook the oats.",
      ingredients: [{ amount: 100, unit: "g", name: "oats" }, { amount: 1, name: "banana" }],
      variantGroupId: group.id,
    },
  });
  expect(created.status()).toBe(201);
  const original = await created.json();

  await page.goto(`/recipes/${original.id}`);
  await page.getByRole("button", { name: "Duplicate as variant" }).click();
  const sheet = page.getByRole("dialog", { name: "Duplicate as variant" });
  await sheet.getByRole("textbox", { name: "Recipe name" }).fill("   ");
  await sheet.getByRole("button", { name: "Duplicate", exact: true }).click();
  await expect(sheet.getByRole("alert")).toContainText("Enter a recipe name.");
  await sheet.getByRole("textbox", { name: "Recipe name" }).fill("Owsianka z jabłkiem");
  await sheet.getByRole("button", { name: "Duplicate", exact: true }).click();

  await expect(page.getByRole("heading", { name: "Owsianka z jabłkiem", exact: true })).toBeVisible();
  await expect(page.getByText("Variant in Owsianka")).toBeVisible();
  await expect(page.getByText("2 servings", { exact: true })).toBeVisible();
  await expect(page.getByRole("list", { name: "Tags" })).toHaveText("breakfast");
  await expect(page.getByRole("list", { name: "Ingredients" }).getByRole("listitem")).toHaveText(["100 g oats", "1 banana"]);
  await expect(page.getByText("Cook the oats.")).toBeVisible();

  await page.getByRole("button", { name: "Edit ingredients" }).click();
  const ingredients = page.getByRole("dialog", { name: "Ingredients" });
  await ingredients.getByRole("textbox", { name: "Amount" }).first().fill("150");
  await ingredients.getByRole("button", { name: "Save", exact: true }).click();
  await expect(ingredients).toHaveCount(0);
  await expect(page.getByRole("list", { name: "Ingredients" }).getByRole("listitem").first()).toHaveText("150 g oats");

  await page.goto(`/recipes/${original.id}`);
  await expect(page.getByRole("heading", { name: "Owsianka z bananem", exact: true })).toBeVisible();
  await expect(page.getByRole("list", { name: "Ingredients" }).getByRole("listitem").first()).toHaveText("100 g oats");
});

test("offers no duplicate action on a recipe in no group", async ({ page, request }) => {
  const created = await (await request.post("/api/recipes", { data: { name: "Dal" } })).json();

  await page.goto(`/recipes/${created.id}`);

  await expect(page.getByRole("heading", { name: "Dal", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Duplicate as variant" })).toHaveCount(0);
});
