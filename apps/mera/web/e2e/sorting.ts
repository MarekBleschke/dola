import { expect } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";

// Moves a row below another one of its section, with the keyboard on its focused grip. Space
// lifts the row, each arrow moves it one place and Space drops it. Other tests can add rows to
// the section at any time, so theirs can lie before and between these two: the places are
// counted, and each arrow passes one row, whoever it belongs to.
export async function moveBelow(page: Page, section: Locator, name: string, other: string) {
  const grip = page.getByRole("button", { name: `Przesuń: ${name}`, exact: true });
  const row = section.getByRole("listitem").filter({ has: grip });
  // Each section has its own live region; this one speaks for the moving row.
  const announced = page.locator("[id^=DndLiveRegion]").filter({ hasText: name });
  // Rows can't be moved while the last move saves.
  await expect(grip).toBeEnabled();
  const all = await section.getByRole("button", { name: /^Przesuń: / }).evaluateAll((grips) => grips.map((each) => each.ariaLabel));
  const from = all.indexOf(`Przesuń: ${name}`) + 1;
  const to = all.indexOf(`Przesuń: ${other}`) + 1;
  expect(to).toBeGreaterThan(from);
  await page.keyboard.press("Space");
  await expect(row).toHaveAttribute("data-dragging", "true");
  await expect(announced).toHaveText(`Podniesiono ${name}.`);
  for (let place = from + 1; place <= to; place++) {
    // A key pressed before the rows are measured does nothing, so wait for each announced place.
    await expect(async () => {
      await page.keyboard.press("ArrowDown");
      await expect(announced).toHaveText(new RegExp(`^${name}: ${place}\\. miejsce`), { timeout: 1000 });
    }).toPass({ timeout: 10_000 });
  }
  await page.keyboard.press("Space");
  await expect(row).not.toHaveAttribute("data-dragging");
}
