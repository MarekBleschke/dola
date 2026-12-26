import { expect } from "@playwright/test";
import { test } from "./own-server";

test("the section menu fits a wide screen without horizontal scrolling", async ({ page }) => {
  await page.goto("/plans");
  const menu = page.getByRole("navigation", { name: "Sections", exact: true });
  await expect(menu.getByRole("link")).toHaveText(["Intake", "Plans", "Recipes", "Groceries", "Foods"]);
  await expect(menu.getByRole("link", { name: "Plans", exact: true })).toHaveAttribute("aria-current", "page");
  expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);
  expect(await menu.evaluate((nav) => nav.scrollWidth > nav.clientWidth)).toBe(false);
});
