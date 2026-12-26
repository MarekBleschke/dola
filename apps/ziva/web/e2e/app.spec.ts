import { expect, test } from "@playwright/test";

test("the root opens today's Intake", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("console", (message) => {
    if (message.type() === "error") errors.push(message.text());
  });

  await page.goto("/");

  await expect(page).toHaveURL(/\/intake$/);
  await expect(page.getByRole("navigation", { name: "Sections", exact: true })).toBeVisible();
  expect(errors).toEqual([]);
});

test("an unknown address opens today's Intake", async ({ page }) => {
  for (const path of ["/lists/1", "/no-such-page"]) {
    await page.goto(path);
    await expect(page).toHaveURL((url) => url.pathname === "/intake");
    await expect(page.getByRole("navigation", { name: "Sections", exact: true })).toBeVisible();
  }
});
