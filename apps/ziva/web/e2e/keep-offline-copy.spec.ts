import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";

// The browser's storage-persistence API is replaced so each test decides what
// the browser answers. "persist-answer" is what persist() returns; the stub
// counts how often the app asked.
test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    let kept = false;
    Object.defineProperty(navigator, "storage", { configurable: true, value: {
      persisted: () => Promise.resolve(kept),
      persist: () => {
        localStorage.setItem("persist-asked", String(Number(localStorage.getItem("persist-asked") ?? 0) + 1));
        kept = localStorage.getItem("persist-answer") === "kept";
        return Promise.resolve(kept);
      },
    } });
  });
});

const timesAsked = (page: Page) => page.evaluate(() => Number(localStorage.getItem("persist-asked") ?? 0));
// Running from the Home Screen, as an installed app.
const installed = (page: Page) => page.addInitScript(() => Object.defineProperty(navigator, "standalone", { configurable: true, value: true }));

test.describe("installed", () => {
  test("the device asks the browser to keep its data as it starts, and shows that it is kept", async ({ page }) => {
    await installed(page);
    await page.addInitScript(() => localStorage.setItem("persist-answer", "kept"));
    await page.goto("/groceries");
    await expect(page.getByText("Lists are kept on this device.")).toBeVisible();
    expect(await timesAsked(page)).toBe(1);
  });

  test("the device says the browser may clear its data when the browser declines", async ({ page }) => {
    await installed(page);
    await page.addInitScript(() => localStorage.setItem("persist-answer", "declined"));
    await page.goto("/groceries");
    await expect(page.getByText("The browser may clear lists on this device when space runs low.")).toBeVisible();
    await expect.poll(() => timesAsked(page)).toBe(1);
  });

  test("the device asks when it starts on another page, not only on the main page", async ({ page }) => {
    await installed(page);
    await page.addInitScript(() => localStorage.setItem("persist-answer", "kept"));
    await page.goto("/groceries");
    await expect.poll(() => timesAsked(page)).toBe(1);
  });
});

test("in a browser tab, the device asks once the person first uses it, and only once", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("persist-answer", "kept"));
  await page.goto("/");
  // The home address is now today's Intake; retention status lives on Groceries.
  await expect(page).toHaveURL(/\/intake$/);
  expect(await timesAsked(page)).toBe(0);

  await page.mouse.click(2, 2);
  await expect.poll(() => timesAsked(page)).toBe(1);
  await page.mouse.click(2, 2);
  await page.keyboard.press("Shift");
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" }).click();
  await expect(page).toHaveURL(/\/groceries$/);
  await expect(page.getByText("Lists are kept on this device.")).toBeVisible();
  expect(await timesAsked(page)).toBe(1);
});

test("the device says keeping its data isn't supported when the browser can't be asked", async ({ page }) => {
  await page.addInitScript(() => Object.defineProperty(navigator, "storage", { configurable: true, value: undefined }));
  await page.goto("/groceries");
  await expect(page.getByText("This browser can't be asked to keep lists on this device.")).toBeVisible();
});

test("the offline-copy retention status lives on Groceries", async ({ page }) => {
  await page.goto("/intake");
  await expect(page.getByText("The browser may clear lists on this device when space runs low.")).toHaveCount(0);
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" }).click();
  await expect(page.getByText("The browser may clear lists on this device when space runs low.")).toBeVisible();
});
