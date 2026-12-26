import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

async function chooseGroup(page: Page, name: string) {
  await page.getByRole("combobox", { name: "Variant group" }).click();
  await page.getByRole("option", { name, exact: true }).click();
}

async function createRecipe(request: APIRequestContext, name: string, calories: number, protein: number) {
  const response = await request.post("/api/recipes", { data: { name, macroOverride: { calories, protein, carbs: 50, fat: 10 } } });
  expect(response.status()).toBe(201);
  return (await response.json()) as { id: number };
}

async function putInGroup(page: Page, id: number, group: string) {
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Edit basics" }).click();
  await chooseGroup(page, group);
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByText(`Variant in ${group}`)).toBeVisible();
}

test("creates a variant group, puts recipes in it and sees the library grouped", async ({ page, request }) => {
  const banana = await createRecipe(request, "Owsianka z bananem", 450, 22);
  const apple = await createRecipe(request, "Owsianka z jabłkiem", 380.4, 18.5);
  await createRecipe(request, "Dal", 520, 25);

  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/recipes");
  const count = page.getByRole("region", { name: "Recipe count" });
  const createGroup = count.getByRole("button", { name: "New variant group" });
  const createRecipeButton = count.getByRole("button", { name: "New recipe" });
  await expect(createGroup.getByText("Variant group")).toBeVisible();
  const [groupBox, recipeBox] = await Promise.all([createGroup.boundingBox(), createRecipeButton.boundingBox()]);
  if (!groupBox || !recipeBox) throw new Error("Recipe creation actions must be visible");
  expect(groupBox.x + groupBox.width).toBeLessThan(recipeBox.x);
  expect(recipeBox.x + recipeBox.width).toBeLessThanOrEqual(320);
  await createGroup.click();
  await page.getByRole("textbox", { name: "Group name" }).fill("Owsianka");
  await page.getByRole("button", { name: "Create group" }).click();
  const library = page.getByRole("list", { name: "Recipes", exact: true });
  const group = library.getByRole("button", { name: /^Owsianka/ });
  await expect(group).toHaveAccessibleDescription(/no variants/);

  await putInGroup(page, banana.id, "Owsianka");
  await putInGroup(page, apple.id, "Owsianka");

  await page.getByRole("link", { name: "Recipes", exact: true }).click();
  await expect(library.locator(":scope > li")).toHaveCount(2);
  await expect(library.getByRole("link", { name: /Dal/ })).toBeVisible();
  await expect(group).toHaveAttribute("aria-expanded", "false");
  await expect(group).toHaveAccessibleDescription(/2 variants/);
  await expect(group).toHaveAccessibleDescription(/380–450 kcal/);
  await expect(library.getByRole("link", { name: /Owsianka z/ })).toHaveCount(0);

  await group.click();
  await expect(group).toHaveAttribute("aria-expanded", "true");
  const variants = page.getByRole("list", { name: "Variants of Owsianka" });
  await expect(variants.getByRole("link")).toHaveText([/Owsianka z jabłkiem.*380 kcal · P 18.5 /, /Owsianka z bananem.*450 kcal · P 22 /]);

  await page.getByRole("button", { name: "Rename group" }).click();
  await page.getByRole("textbox", { name: "Group name" }).fill("Porridge");
  await page.getByRole("button", { name: "Rename", exact: true }).click();
  await expect(library.getByRole("button", { name: /^Porridge/ })).toHaveAccessibleDescription(/2 variants/);
  await page.getByRole("list", { name: "Variants of Porridge" }).getByRole("link", { name: /Owsianka z bananem/ }).click();
  await expect(page.getByRole("heading", { name: "Owsianka z bananem", exact: true })).toBeVisible();
  await expect(page.getByText("Variant in Porridge")).toBeVisible();

  await page.getByRole("button", { name: "Edit basics" }).click();
  await chooseGroup(page, "None");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("Variant in Porridge")).toBeHidden();
  await page.getByRole("link", { name: "Recipes", exact: true }).click();
  await expect(library.getByRole("link", { name: /Owsianka z bananem/ })).toBeVisible();
  await expect(library.getByRole("button", { name: /^Porridge/ })).toHaveAccessibleDescription(/1 variant/);
});

test("refuses a group name another group has, ignoring case", async ({ page, request }) => {
  await request.post("/api/variant-groups", { data: { name: "Huel shake" } });

  await page.goto("/recipes");
  await page.getByRole("button", { name: "New variant group" }).click();
  await page.getByRole("textbox", { name: "Group name" }).fill("huel SHAKE");
  await page.getByRole("button", { name: "Create group" }).click();

  await expect(page.getByRole("alert")).toHaveText("There is already a variant group with that name.");
});

test("adds existing recipes to a group from the group, moving one from another group, and removes them", async ({ page, request }) => {
  await createRecipe(request, "Owsianka z bananem", 450, 22);
  const apple = await createRecipe(request, "Owsianka z jabłkiem", 380, 18);
  await createRecipe(request, "Dal", 520, 25);
  await request.post("/api/variant-groups", { data: { name: "Owsianka" } });
  const porridge = (await (await request.post("/api/variant-groups", { data: { name: "Porridge" } })).json()) as { id: number };
  expect((await request.put(`/api/variant-groups/${porridge.id}/recipes/${apple.id}`)).status()).toBe(200);

  await page.goto("/recipes");
  const library = page.getByRole("list", { name: "Recipes", exact: true });
  await library.getByRole("button", { name: /^Owsianka/ }).click();
  await page.getByRole("button", { name: "Add recipe" }).click();
  const picker = page.getByRole("dialog", { name: "Add a recipe to Owsianka" });
  await picker.getByRole("button", { name: /Owsianka z bananem/ }).click();
  await expect(picker).toBeHidden();
  const variants = page.getByRole("list", { name: "Variants of Owsianka" });
  await expect(variants.getByRole("link")).toHaveText([/Owsianka z bananem/]);

  // The recipe already in the group is not offered; one from another group moves.
  await page.getByRole("button", { name: "Add recipe" }).click();
  await expect(picker.getByRole("button", { name: /Owsianka z bananem/ })).toHaveCount(0);
  await expect(picker.getByRole("button", { name: /Owsianka z jabłkiem/ })).toHaveAccessibleDescription(/Porridge/);
  // The search narrows the recipes offered.
  await picker.getByRole("searchbox", { name: "Search recipes" }).fill("jablk");
  await expect(picker.getByRole("list").getByRole("button")).toHaveText([/Owsianka z jabłkiem/]);
  await picker.getByRole("button", { name: /Owsianka z jabłkiem/ }).click();
  await expect(variants.getByRole("link")).toHaveText([/Owsianka z jabłkiem/, /Owsianka z bananem/]);
  await expect(library.getByRole("button", { name: /^Porridge/ })).toHaveAccessibleDescription(/no variants/);

  // Removing asks first.
  await page.getByRole("button", { name: "Remove Owsianka z bananem from group" }).click();
  const confirm = page.getByRole("dialog", { name: "Remove Owsianka z bananem from Owsianka?" });
  await confirm.getByRole("button", { name: "Cancel" }).click();
  await expect(variants.getByRole("link")).toHaveCount(2);
  await page.getByRole("button", { name: "Remove Owsianka z bananem from group" }).click();
  await confirm.getByRole("button", { name: "Remove", exact: true }).click();
  await expect(confirm).toBeHidden();
  await page.getByRole("button", { name: "Remove Owsianka z jabłkiem from group" }).click();
  await page.getByRole("dialog", { name: "Remove Owsianka z jabłkiem from Owsianka?" }).getByRole("button", { name: "Remove", exact: true }).click();
  await expect(page.getByText("No recipes in this group yet")).toBeVisible();
  await expect(library.getByRole("button", { name: /^Owsianka/ })).toHaveAccessibleDescription(/no variants/);
  await expect(library.getByRole("link", { name: /Owsianka z bananem/ })).toBeVisible();
  await expect(library.getByRole("link", { name: /Owsianka z jabłkiem/ })).toBeVisible();
});

test("the library search finds groups by name, empty ones too, showing all their variants", async ({ page, request }) => {
  const eggs = await createRecipe(request, "Jajecznica", 400, 25);
  const porridge = await createRecipe(request, "Owsianka", 350, 12);
  await createRecipe(request, "Dal", 520, 25);
  const breakfast = (await (await request.post("/api/variant-groups", { data: { name: "Śniadanie" } })).json()) as { id: number };
  await request.post("/api/variant-groups", { data: { name: "Koktajle" } });
  await request.post("/api/variant-groups", { data: { name: "Huel" } });
  for (const recipe of [eggs, porridge]) expect((await request.put(`/api/variant-groups/${breakfast.id}/recipes/${recipe.id}`)).status()).toBe(200);

  await page.goto("/recipes");
  const library = page.getByRole("list", { name: "Recipes", exact: true });
  const search = page.getByRole("searchbox", { name: "Search recipes" });
  await search.fill("sniad");
  await expect(library.locator(":scope > li")).toHaveCount(1);
  const group = library.getByRole("button", { name: /^Śniadanie/ });
  await expect(group).toHaveAccessibleDescription(/2 variants/);
  await group.click();
  await expect(page.getByRole("list", { name: "Variants of Śniadanie" }).getByRole("link")).toHaveText([/Owsianka/, /Jajecznica/]);

  await search.fill("kokt");
  await expect(library.locator(":scope > li")).toHaveCount(1);
  await expect(library.getByRole("button", { name: /^Koktajle/ })).toHaveAccessibleDescription(/no variants/);
});

test("the library shows a group's macro ranges and can show only the groups", async ({ page, request }) => {
  const banana = await createRecipe(request, "Owsianka z bananem", 450, 22);
  const apple = await createRecipe(request, "Owsianka z jabłkiem", 380, 18.5);
  await createRecipe(request, "Dal", 520, 25);
  const porridge = (await (await request.post("/api/variant-groups", { data: { name: "Owsianka" } })).json()) as { id: number };
  for (const recipe of [banana, apple]) expect((await request.put(`/api/variant-groups/${porridge.id}/recipes/${recipe.id}`)).status()).toBe(200);

  await page.goto("/recipes");
  const library = page.getByRole("list", { name: "Recipes", exact: true });
  await expect(library.getByRole("button", { name: /^Owsianka/ })).toHaveAccessibleDescription(/380–450 kcal · P 18.5–22 · F 10 · C 50/);
  await expect(library.getByRole("link", { name: /^Dal/ })).toContainText("520 kcal · P 25 · F 10 · C 50");

  const groupsOnly = page.getByRole("button", { name: "Variant groups", pressed: false });
  await groupsOnly.click();
  await expect(library.locator(":scope > li")).toHaveCount(1);
  await expect(library.getByRole("button", { name: /^Owsianka/ })).toBeVisible();
  await page.getByRole("button", { name: "Variant groups", pressed: true }).click();
  await expect(library.locator(":scope > li")).toHaveCount(2);
});
