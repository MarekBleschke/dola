import AxeBuilder from "@axe-core/playwright";
import { expect, type APIRequestContext, type BrowserContext, type Page } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan } from "./plans";

const schemes = ["light", "dark"] as const;
type Scheme = (typeof schemes)[number];

async function cookingPlan(request: APIRequestContext) {
  const recipeResponse = await request.post("/api/recipes", {
    data: {
      name: "Soup",
      servings: 3,
      description: "# Method\n\nSimmer the [carrots](https://example.com).\n\n- Stir",
      ingredients: [{ name: "Carrots", amount: 4, unit: "kg" }, { name: "Salt", amount: 1 }],
    },
  });
  expect(recipeResponse.status()).toBe(201);
  const recipe: { id: number } = await recipeResponse.json();
  const type = await firstMealTypeId(request);
  const plan = await createPlan(request, "Cooking plan");
  await savePlan(request, {
    ...plan,
    days: [
      { label: "Monday", meals: [{ mealTypeId: type, recipeId: recipe.id, servings: 2 }] },
      { label: "Tuesday", meals: [{ mealTypeId: type, recipeId: null, placeholderName: "Takeaway", servings: 1 }] },
    ],
  });
  await request.put("/api/current-plan", { data: { planId: plan.id } });
  const list = await request.post("/api/grocery-lists", { data: { planId: plan.id } });
  expect(list.status()).toBe(201);
  const { id: listId }: { id: number } = await list.json();
  const book = await request.post("/api/recipe-books", { data: { name: "Weeknight dinners" } });
  expect(book.status()).toBe(201);
  const { id: bookId }: { id: number } = await book.json();
  const filledBook = await request.post("/api/recipe-books", { data: { name: "Freezer meals" } });
  expect(filledBook.status()).toBe(201);
  const { id: filledBookId }: { id: number } = await filledBook.json();
  expect((await request.put(`/api/recipe-books/${filledBookId}/recipes/${recipe.id}`)).status()).toBe(204);
  const group = await request.post("/api/variant-groups", { data: { name: "Lasagna" } });
  expect(group.status()).toBe(201);
  const { id: groupId }: { id: number } = await group.json();
  expect((await request.put(`/api/recipe-books/${filledBookId}/variant-groups/${groupId}`)).status()).toBe(204);
  return { planId: plan.id, recipeId: recipe.id, listId, bookId, filledBookId };
}

type Seeded = Awaited<ReturnType<typeof cookingPlan>>;

type View = { name: string; path: (seeded: Seeded) => string; ready: string };

const views: View[] = [
  { name: "plan", path: ({ planId }) => `/plans/${planId}`, ready: "Soup" },
  { name: "recipe", path: ({ recipeId }) => `/recipes/${recipeId}`, ready: "Soup" },
  { name: "recipe books", path: () => "/recipes/books", ready: "Weeknight dinners" },
  { name: "recipe book", path: ({ bookId }) => `/recipes/books/${bookId}`, ready: "No recipes in this book yet." },
  { name: "recipe book with recipes", path: ({ filledBookId }) => `/recipes/books/${filledBookId}`, ready: "Soup" },
  { name: "meal types", path: () => "/meal-types", ready: "Breakfast" },
  { name: "intake", path: () => "/", ready: "Intake" },
  { name: "plans", path: () => "/plans", ready: "Cooking plan" },
  { name: "prep guide", path: ({ planId }) => `/plans/${planId}/guide`, ready: "Cooking plan" },
  { name: "groceries", path: ({ listId }) => `/groceries/${listId}`, ready: "Cooking plan" },
];

async function openView(page: Page, request: APIRequestContext, { path, ready }: View) {
  const seeded = await cookingPlan(request);
  await page.goto(path(seeded));
  await expect(page.getByText(ready).first()).toBeVisible();
}

// Computed colours can be in any CSS colour space, so a canvas turns them into sRGB.
function pageColours(page: Page) {
  return page.evaluate(() => {
    const context = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
    if (!context) throw new Error("no canvas");
    const brightness = (colour: string) => {
      context.clearRect(0, 0, 1, 1);
      context.fillStyle = colour;
      context.fillRect(0, 0, 1, 1);
      const [red = 0, green = 0, blue = 0, alpha = 0] = context.getImageData(0, 0, 1, 1).data;
      return alpha === 0 ? null : Math.round((red + green + blue) / 3);
    };
    const style = getComputedStyle(document.body);
    return { background: brightness(style.backgroundColor), text: brightness(style.color) };
  });
}

function expectAppearance(colours: { background: number | null; text: number | null }, scheme: Scheme) {
  if (colours.background === null || colours.text === null) throw new Error("the page sets no background or text colour");
  if (scheme === "dark") {
    expect(colours.background).toBeLessThan(60);
    expect(colours.text).toBeGreaterThan(200);
  } else {
    expect(colours.background).toBeGreaterThan(240);
    expect(colours.text).toBeLessThan(60);
  }
}

for (const colorScheme of schemes) {
  test.describe(`${colorScheme} system preference`, () => {
    test.use({ colorScheme });

    for (const view of views) {
      test(`the ${view.name} view has a ${colorScheme} page background and matching text`, async ({ page, request }) => {
        await openView(page, request, view);
        expectAppearance(await pageColours(page), colorScheme);
      });
    }
  });
}

test("changing the system preference restyles an open page without a reload", async ({ page, request }) => {
  await cookingPlan(request);
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Intake", exact: true })).toBeVisible();
  await page.evaluate(() => { document.documentElement.dataset.notReloaded = "true"; });
  const rootScheme = () => page.evaluate(() => getComputedStyle(document.documentElement).colorScheme);
  expectAppearance(await pageColours(page), "light");
  expect(await rootScheme()).toBe("light");

  await page.emulateMedia({ colorScheme: "dark" });
  expectAppearance(await pageColours(page), "dark");
  expect(await rootScheme()).toBe("dark");

  await page.emulateMedia({ colorScheme: "light" });
  expectAppearance(await pageColours(page), "light");
  expect(await rootScheme()).toBe("light");
  await expect(page.locator("html")).toHaveAttribute("data-not-reloaded", "true");
});

test("the document names a title bar colour for each theme and supports both before styles load", async ({ page }) => {
  await page.goto("/");
  const metas = await page.locator('meta[name="theme-color"]').evaluateAll((elements) =>
    elements.map((element) => ({ media: element.getAttribute("media"), content: element.getAttribute("content") })),
  );
  expect(metas).toEqual([
    { media: "(prefers-color-scheme: light)", content: "#ffffff" },
    { media: "(prefers-color-scheme: dark)", content: "#171717" },
  ]);
  await expect(page.locator('meta[name="color-scheme"]')).toHaveAttribute("content", "light dark");
});

function failDeletes(page: Page, url: string) {
  return page.route(url, (route) =>
    route.request().method() === "DELETE" ? route.fulfill({ status: 500, json: { message: "Nope" } }) : route.continue(),
  );
}

type State = View & { beforeOpen?: (page: Page) => Promise<unknown>; prepare?: (page: Page, context: BrowserContext) => Promise<void> };

const states: State[] = [
  ...views,
  {
    name: "plan's days with a day open",
    path: ({ planId }) => `/plans/${planId}`,
    ready: "Soup",
    prepare: async (page) => {
      await page.getByRole("tab", { name: "Days", exact: true }).click();
      await page.getByText("Monday", { exact: true }).click();
      await expect(page.getByRole("button", { name: "Edit Soup", exact: true })).toBeVisible();
    },
  },
  {
    name: "plan with a failed delete",
    path: ({ planId }) => `/plans/${planId}`,
    ready: "Soup",
    beforeOpen: (page) => failDeletes(page, "**/api/plans/*"),
    prepare: async (page) => {
      await page.getByRole("button", { name: "Plan actions" }).click();
      await page.getByRole("button", { name: "Delete", exact: true }).click();
      const confirmation = page.getByRole("dialog", { name: "Delete this plan?" });
      await confirmation.getByRole("button", { name: "Delete plan" }).click();
      await expect(confirmation.getByRole("alert")).toBeVisible();
    },
  },
  {
    name: "recipe picker",
    path: ({ planId }) => `/plans/${planId}`,
    ready: "Soup",
    prepare: async (page) => {
      await page.getByRole("tab", { name: "Days", exact: true }).click();
      await page.getByText("Monday", { exact: true }).click();
      await page.getByRole("button", { name: "Edit Soup", exact: true }).click();
      await page.getByRole("button", { name: "Change recipe", exact: true }).click();
      await expect(page.getByRole("list", { name: "Recipes" }).getByRole("button", { name: /^Soup/ })).toBeVisible();
    },
  },
  {
    name: "recipe's ingredients with a warning",
    path: ({ recipeId }) => `/recipes/${recipeId}`,
    ready: "Soup",
    prepare: async (page) => {
      await page.getByRole("button", { name: "Edit ingredients" }).click();
      await page.getByLabel("Quick add").fill("500 ml milk");
      await expect(page.getByText(/looks like a unit/).first()).toBeVisible();
    },
  },
  {
    name: "recipe description preview",
    path: ({ recipeId }) => `/recipes/${recipeId}`,
    ready: "Soup",
    prepare: async (page) => {
      await page.getByRole("button", { name: "Edit description" }).click();
      const sheet = page.getByRole("dialog", { name: "Description" });
      await sheet.getByRole("tab", { name: "Preview" }).click();
      await expect(sheet.getByRole("heading", { name: "Method" })).toBeVisible();
    },
  },
  {
    name: "offline Intake",
    path: () => "/",
    ready: "Intake",
    prepare: async (page, context) => {
      await context.setOffline(true);
      await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
    },
  },
  {
    name: "opened prep guide recipe",
    path: ({ planId }) => `/plans/${planId}/guide`,
    ready: "Cooking plan",
    prepare: async (page) => {
      await page.getByRole("button", { name: /1. Soup/ }).click();
      await expect(page.getByRole("heading", { name: "Method" })).toBeVisible();
      await page.getByText(/^Ingredients for/).click();
    },
  },
  {
    name: "saved grocery list actions",
    path: ({ listId }) => `/groceries/${listId}`,
    ready: "Cooking plan",
    prepare: async (page) => {
      await page.getByRole("button", { name: "List actions" }).click();
      await page.getByRole("button", { name: "Delete list", exact: true }).click();
      await expect(page.getByRole("dialog", { name: "Delete list?" })).toBeVisible();
    },
  },
];

for (const colorScheme of schemes) {
  test.describe(`contrast with a ${colorScheme} system preference`, () => {
    test.use({ colorScheme, contextOptions: { reducedMotion: "reduce" } });

    for (const state of states) {
      test(`text in the ${state.name} meets WCAG AA`, async ({ page, context, request }) => {
        await state.beforeOpen?.(page);
        await openView(page, request, state);
        await state.prepare?.(page, context);
        const { violations } = await new AxeBuilder({ page }).withRules(["color-contrast"]).analyze();
        const failures = violations.flatMap(({ nodes }) => nodes.map(({ target, any }) => `${target.join(" ")}: ${any[0]?.message}`));
        expect(failures).toEqual([]);
      });
    }
  });
}
