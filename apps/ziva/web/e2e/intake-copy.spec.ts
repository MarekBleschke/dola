import AxeBuilder from "@axe-core/playwright";
import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

// Saturday 5 December 2026, in the device's own time zone.
const today = new Date(2026, 11, 5, 9, 30);

test.use({ locale: "en-US" });

// The seeded meal types of a fresh database.
const breakfast = 1;
const lunch = 2;

async function eat(request: APIRequestContext, date: string, mealTypeId: number, name: string, calories: number) {
  const added = await request.post(`/api/intake-days/${date}/entries`, { data: { mealTypeId, name, calories } });
  expect(added.status()).toBe(201);
}

function mealType(page: Page, name: string) {
  return page.getByRole("region", { name });
}

function entries(page: Page, name: string) {
  return page.getByRole("list", { name: `${name} entries` }).getByRole("listitem");
}

test("a past day is copied onto today, after what is there", async ({ page, request }) => {
  await eat(request, "2026-12-04", breakfast, "Toast", 200);
  await eat(request, "2026-12-04", lunch, "Soup", 300);
  await eat(request, "2026-12-05", breakfast, "Coffee", 30);
  await page.clock.setFixedTime(today);
  await page.goto("/intake/2026-12-04");

  await page.getByRole("button", { name: "Copy day" }).click();
  const sheet = page.getByRole("dialog", { name: "Copy day" });
  await expect(sheet.getByText("2 entries from Friday, December 4, 2026.")).toBeVisible();
  await expect(sheet.getByLabel("Onto date")).toHaveValue("2026-12-05");
  await expect(sheet.getByText("Added to what's already on Saturday, December 5, 2026.")).toBeVisible();
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);

  // A day can't go onto itself.
  await sheet.getByLabel("Onto date").fill("2026-12-04");
  await sheet.getByRole("button", { name: "Copy day" }).click();
  await expect(sheet.getByText("Choose another date.")).toBeVisible();

  await sheet.getByLabel("Onto date").fill("2026-12-05");
  await sheet.getByRole("button", { name: "Copy day" }).click();
  await expect(sheet).toBeHidden();
  await expect(page).toHaveURL(/\/intake$/);
  await expect(entries(page, "Breakfast")).toHaveCount(2);
  await expect(entries(page, "Breakfast").nth(0)).toContainText("Coffee");
  await expect(entries(page, "Breakfast").nth(1)).toContainText("Toast");
  await expect(entries(page, "Lunch")).toContainText(["Soup"]);
  await expect(mealType(page, "Day totals")).toContainText("530 kcal");
});

test("a meal is copied to another meal type on the same day, and to tomorrow", async ({ page, request }) => {
  await eat(request, "2026-12-05", lunch, "Soup", 300);
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  await expect(entries(page, "Lunch")).toHaveCount(1);
  // Only a meal type with entries can be copied.
  await expect(page.getByRole("button", { name: "Copy Dinner" })).toBeHidden();

  await page.getByRole("button", { name: "Copy Lunch" }).click();
  const sheet = page.getByRole("dialog", { name: "Copy Lunch" });
  await expect(sheet.getByLabel("Onto date")).toHaveValue("2026-12-06");
  await sheet.getByLabel("Onto date").fill("2026-12-05");
  await sheet.getByRole("combobox", { name: "Meal type" }).click();
  await page.getByRole("option", { name: "Dinner" }).click();
  await sheet.getByRole("button", { name: "Copy Lunch" }).click();
  await expect(sheet).toBeHidden();
  await expect(page).toHaveURL(/\/intake$/);
  await expect(entries(page, "Dinner")).toContainText(["Soup"]);
  await expect(mealType(page, "Day totals")).toContainText("600 kcal");

  await page.getByRole("button", { name: "Copy Lunch" }).click();
  await sheet.getByRole("button", { name: "Copy Lunch" }).click();
  await expect(sheet).toBeHidden();
  await expect(page).toHaveURL(/\/intake\/2026-12-06$/);
  await expect(entries(page, "Lunch")).toContainText(["Soup"]);
  await expect(mealType(page, "Day totals")).toContainText("300 kcal");

  // From another day than today, it still goes to the day after the copied one.
  for (const name of ["Copy Lunch", "Copy day"]) {
    await page.getByRole("button", { name }).click();
    await expect(page.getByRole("dialog", { name }).getByLabel("Onto date")).toHaveValue("2026-12-07");
    await page.getByRole("button", { name: "Close" }).click();
  }
});

test("an empty day has nothing to copy", async ({ page }) => {
  await page.clock.setFixedTime(today);
  await page.goto("/intake");
  await expect(mealType(page, "Lunch")).toBeVisible();
  await expect(page.getByRole("button", { name: "Copy day" })).toBeDisabled();
});
