import { expect, test, type Page } from "@playwright/test";
import { looks, violations } from "./axe";

const phone = { width: 412, height: 839 };
const wide = { width: 1280, height: 800 };

const popup = (page: Page) => page.getByRole("dialog", { name: "Edit: Rent" });
async function openBill(page: Page) {
  await page.goto("/");
  await page.getByRole("button", { name: "Edit the bill" }).click();
  await expect(popup(page)).toBeFocused();
}

for (const [size, viewport] of Object.entries({ phone, wide })) {
  test.describe(size, () => {
    test.use({ viewport });

    test("a tap or click outside leaves the popup open with its typed values", async ({ page }) => {
      await openBill(page);
      await page.getByLabel("Name", { exact: true }).last().fill("Rent and bills");
      await popup(page).getByLabel("Amount").fill("1,250.5");
      // Beside the popup at the top, which is free at both sizes.
      await page.mouse.click(5, 5);
      await page.touchscreen.tap(viewport.width - 5, 5);
      await page.mouse.move(5, 5);
      await page.mouse.down();
      await page.mouse.move(60, 20);
      await page.mouse.up();
      await expect(popup(page)).toBeVisible();
      await expect(popup(page).getByLabel("Name")).toHaveValue("Rent and bills");
      await expect(popup(page).getByLabel("Amount")).toHaveValue("1,250.50");
      await popup(page).getByRole("button", { name: "Save" }).click();
      await expect(page.getByText("Saved: Rent and bills")).toBeVisible();
    });

    test("the popup is a sheet on a phone and a centred dialog on a wide screen", async ({ page }) => {
      await openBill(page);
      await expect(async () => {
        const box = await popup(page).boundingBox();
        if (!box) throw new Error("no popup");
        if (size === "phone") expect([box.x, box.width, box.y + box.height]).toEqual([0, viewport.width, viewport.height]);
        else {
          expect(box.width).toBeLessThan(500);
          expect(Math.abs(box.x + box.width / 2 - viewport.width / 2)).toBeLessThan(2);
          expect(Math.abs(box.y + box.height / 2 - viewport.height / 2)).toBeLessThan(2);
        }
      }).toPass();
    });

    test("a long popup scrolls within itself, and the page behind stays", async ({ page }) => {
      await page.goto("/");
      const opener = page.getByRole("button", { name: "Read it all" });
      await opener.click();
      const long = page.getByRole("dialog");
      await expect(long).toBeFocused();
      const before = await page.evaluate(() => window.scrollY);
      await expect.poll(async () => (await long.boundingBox())?.y ?? -1).toBeGreaterThanOrEqual(0);
      await expect.poll(async () => { const box = await long.boundingBox(); return box ? box.y + box.height : Infinity; }).toBeLessThanOrEqual(viewport.height);
      await page.mouse.move(viewport.width / 2, viewport.height / 2);
      await page.mouse.wheel(0, 20_000);
      await expect(page.getByRole("button", { name: "Done" })).toBeInViewport();
      // Already at its end, so this would reach the page.
      await page.mouse.wheel(0, 2_000);
      await page.mouse.move(3, 3);
      await page.mouse.wheel(0, 2_000);
      await expect(page.getByRole("button", { name: "Close" })).toBeInViewport();
      expect(await page.evaluate(() => window.scrollY)).toBe(before);
    });
  });
}

for (const way of ["Close", "Cancel", "Escape"]) {
  test(`${way} closes the popup without saving and returns the focus`, async ({ page }) => {
    await openBill(page);
    await popup(page).getByLabel("Name").fill("Changed");
    if (way === "Escape") await page.keyboard.press("Escape");
    else await popup(page).getByRole("button", { name: way }).click();
    await expect(popup(page)).toBeHidden();
    await expect(page.getByText("Saved: Rent", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Edit the bill" })).toBeFocused();
  });
}

test("opening a popup focuses no field, so a phone's keyboard stays closed", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Edit the bill" }).tap();
  await expect(popup(page)).toBeFocused();
});

test("the focus returns to a button that the browser didn't focus, as in Safari", async ({ page }) => {
  await page.goto("/");
  const opener = page.getByRole("button", { name: "Edit the bill" });
  // A click from a script doesn't move the focus either.
  await opener.evaluate((button: HTMLElement) => button.click());
  await expect(popup(page)).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(popup(page)).toBeHidden();
  await expect(opener).toBeFocused();
});

test("the focus stays inside the popup", async ({ page }) => {
  await openBill(page);
  for (const key of ["Tab", "Shift+Tab"]) {
    for (let press = 0; press < 14; press++) {
      await page.keyboard.press(key);
      // Going round from the last control to the first takes a moment.
      await expect.poll(() => popup(page).evaluate((element) => element.contains(document.activeElement))).toBe(true);
    }
  }
});

test("Enter in a field saves the popup", async ({ page }) => {
  await openBill(page);
  await popup(page).getByLabel("Name").fill("Mortgage");
  await page.keyboard.press("Enter");
  await expect(popup(page)).toBeHidden();
  await expect(page.getByText("Saved: Mortgage")).toBeVisible();
});

test("a wrong value keeps the popup open with its error", async ({ page }) => {
  await openBill(page);
  await popup(page).getByLabel("Amount").fill("12..5");
  await popup(page).getByRole("button", { name: "Save" }).click();
  await expect(popup(page).getByLabel("Amount")).toHaveAccessibleDescription("£ Applies from this month Enter an amount, such as 12.50");
  await popup(page).getByLabel("Amount").fill("12.5");
  await popup(page).getByRole("button", { name: "Save" }).click();
  await expect(popup(page)).toBeHidden();
});

test("Escape closes only an open dropdown, then the popup", async ({ page }) => {
  await openBill(page);
  const dropdown = popup(page).getByRole("combobox", { name: "Category" });
  await dropdown.click();
  await expect(page.getByRole("listbox")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("listbox")).toBeHidden();
  await expect(popup(page)).toBeVisible();
  await expect(dropdown).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(popup(page)).toBeHidden();
});

test("Escape in an edited value or a delete question leaves the popup open", async ({ page }) => {
  await openBill(page);
  await popup(page).getByRole("button", { name: "Paid so far" }).click();
  await popup(page).getByRole("textbox", { name: "Paid so far" }).fill("1");
  await page.keyboard.press("Escape");
  await expect(popup(page).getByRole("button", { name: "Paid so far 300.00 £" })).toBeFocused();
  await popup(page).getByRole("button", { name: "Delete", exact: true }).click();
  await expect(popup(page).getByRole("button", { name: "Keep Rent" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(popup(page).getByRole("button", { name: "Delete", exact: true })).toBeFocused();
  await expect(popup(page)).toBeVisible();
});

test("Escape closes only the top popup", async ({ page }) => {
  await openBill(page);
  const opener = popup(page).getByRole("button", { name: "Delete the whole year" });
  await opener.click();
  const top = page.getByRole("dialog", { name: "Delete all bills of 2026?" });
  await expect(top).toBeFocused();
  await page.mouse.click(5, 5);
  await expect(top).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(top).toBeHidden();
  await expect(popup(page)).toBeVisible();
  await expect(opener).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(popup(page)).toBeHidden();
});

test("a dropdown works from the keyboard", async ({ page }) => {
  await page.goto("/");
  const dropdown = page.getByRole("combobox", { name: "Category" }).first();
  await expect(dropdown).toHaveText("Choose one");
  await dropdown.focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("option", { name: "Home" })).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(dropdown).toHaveText("Car");
  await expect(dropdown).toBeFocused();
});

test("a menu works from the keyboard", async ({ page }) => {
  await page.goto("/");
  const menu = page.getByRole("button", { name: "More for Week 12" });
  await menu.focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("menuitem", { name: "Copy" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.getByText("Copies: 1")).toBeVisible();
  await expect(menu).toBeFocused();
  await page.keyboard.press("Enter");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("menu")).toBeHidden();
  await expect(menu).toBeFocused();
});

test("a popup opened from a menu takes the focus, and returns it to the menu's button", async ({ page }) => {
  await page.goto("/");
  const menu = page.getByRole("button", { name: "More for Week 12" });
  await menu.click();
  await page.getByRole("menuitem", { name: "Delete" }).click();
  const dialog = page.getByRole("dialog", { name: "Delete Week 12?" });
  await expect(dialog).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(menu).toBeFocused();
});

test("a value is edited from the keyboard", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Czynsz" }).focus();
  await page.keyboard.press("Enter");
  // What is there is selected, so typing replaces it.
  await page.keyboard.type("2500,5");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("button", { name: "Czynsz 2 500,50 zł" })).toBeFocused();
});

test("a checkbox and a delete question work from the keyboard", async ({ page }) => {
  await page.goto("/");
  const checkbox = page.getByRole("checkbox", { name: "Paid" });
  await checkbox.focus();
  await page.keyboard.press("Space");
  await expect(checkbox).toBeChecked();
  await openBill(page);
  await popup(page).getByRole("button", { name: "Delete", exact: true }).focus();
  await page.keyboard.press("Enter");
  await expect(popup(page).getByRole("button", { name: "Keep Rent" })).toBeFocused();
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("Enter");
  await expect(popup(page)).toBeHidden();
});

test("a popup's last row stays above the phone's home bar", async ({ page }) => {
  const session = await page.context().newCDPSession(page);
  await session.send("Emulation.setSafeAreaInsetsOverride", { insets: { bottom: 34 } });
  await openBill(page);
  await expect(popup(page)).toHaveCSS("padding-bottom", "34px");
});

test("a long delete question fits on a phone", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Delete it all" }).click();
  await expect(page.getByRole("button", { name: "Keep it" })).toBeFocused();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
});

test("controls have the approved sizes, larger in popups, and fields don't make iOS zoom", async ({ page }) => {
  const height = async (locator: ReturnType<Page["getByRole"]>) => (await locator.boundingBox())?.height;
  await page.goto("/");
  expect(await height(page.getByLabel("Name", { exact: true }).first())).toBe(40);
  expect(await height(page.getByRole("combobox").first())).toBe(40);
  const sizes = await page.locator("input:not([type=checkbox], [type=radio]), textarea").evaluateAll((fields) => fields.map((field) => parseFloat(getComputedStyle(field).fontSize)));
  expect(Math.min(...sizes)).toBeGreaterThanOrEqual(16);
  await page.getByRole("button", { name: "Edit the bill" }).click();
  await expect(popup(page)).toBeFocused();
  expect(await height(popup(page).getByLabel("Name"))).toBe(44);
  expect(await height(popup(page).getByRole("combobox"))).toBe(44);
  expect(await height(popup(page).getByRole("button", { name: "Save" }))).toBe(44);
  expect(await height(popup(page).getByRole("button", { name: "Close" }))).toBe(40);
  expect(await height(popup(page).getByLabel("Notes"))).toBe(96);
  await popup(page).getByRole("button", { name: "Paid so far" }).click();
  expect(await popup(page).getByRole("textbox", { name: "Paid so far" }).evaluate((field) => parseFloat(getComputedStyle(field).fontSize))).toBeGreaterThanOrEqual(16);
});

for (const look of looks) {
  const { app, theme } = look;
  test(`what opens is accessible for ${app} in ${theme}`, async ({ page }) => {
    // Only what opened: the catalogue's own test checks the page around it. "region" wants
    // everything inside a landmark, which what opens over the page never is.
    const problems = async (...opened: string[]) => {
      for (const selector of opened) await expect(page.locator(selector).first()).toBeVisible();
      return violations(page, look, opened, { rules: { region: { enabled: false } } });
    };
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto(`/?app=${app}&theme=${theme}`);
    await page.getByRole("button", { name: "Rent 1,234.50 £" }).click();
    await page.getByRole("textbox", { name: "Rent" }).fill("x");
    await page.keyboard.press("Enter");
    await expect(page.getByRole("textbox", { name: "Rent" })).toHaveAttribute("aria-invalid", "true");
    await page.getByRole("button", { name: "Delete: Internet" }).click();
    expect(await problems("section:has([aria-invalid=true])", "[data-ui-inline-confirm][role=group]")).toEqual([]);
    await page.getByRole("button", { name: "More for Week 12" }).click();
    await expect(page.getByRole("menu")).toBeVisible();
    expect(await problems("[role=menu]")).toEqual([]);
    await page.keyboard.press("Escape");
    await page.getByRole("button", { name: "Edit the bill" }).click();
    await expect(popup(page)).toBeFocused();
    expect(await problems("[role=dialog]")).toEqual([]);
    await popup(page).getByRole("combobox").click();
    await expect(page.getByRole("listbox")).toBeVisible();
    expect(await problems("[role=listbox]")).toEqual([]);
    await page.keyboard.press("Escape");
    await page.keyboard.press("Escape");
    for (const opener of ["Delete the plan", "Read it all"]) {
      await page.getByRole("button", { name: opener }).click();
      await expect(page.getByRole("dialog")).toBeFocused();
      expect(await problems("[role=dialog]")).toEqual([]);
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toBeHidden();
    }
  });
}
