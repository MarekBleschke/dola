import { expect, test } from "@playwright/test";

test("stops double-tap zoom and iOS focus zoom on a phone", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "phone");
  await page.goto("/?miesiac=9993-04&widok=salda");
  await expect(page.locator("html")).toHaveCSS("touch-action", "manipulation");
  await page.getByRole("button", { name: "Nowa pozycja" }).click();
  const name = page.getByRole("dialog").getByLabel("Nazwa konta");
  const size = await name.evaluate((input) => parseFloat(getComputedStyle(input).fontSize));
  expect(size).toBeGreaterThanOrEqual(16);
});
