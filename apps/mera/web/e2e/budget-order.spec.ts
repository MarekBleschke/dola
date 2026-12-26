import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";
import { nameOf, rowOf, section as sectionOf, settled } from "./budget-page";

// The browser-test database keeps data between runs, so each run adds its own entries. Entries
// exist in their first month only (retired from the next one), which no other spec uses, so
// nothing is left to clean up. Each test has its own month.
const run = Math.random().toString(36).slice(2, 7);

function following(month: string) {
  const [year, number] = month.split("-").map(Number) as [number, number];
  return number === 12 ? `${year + 1}-01` : `${year}-${String(number + 1).padStart(2, "0")}`;
}

async function addEntries(page: Page, month: string, kind: "fixed" | "variable", names: string[]) {
  const ids = names.map((_, index) => `order-${kind}-${month}-${index}-${run}`);
  for (const [index, name] of names.entries()) {
    const entry = await page.request.put(`/api/months/${month}/budget/${ids[index]}`, {
      data: { name, direction: "expense", kind, defaultAmountGrosz: kind === "fixed" ? 1000 : null },
    });
    expect(entry.ok(), await entry.text()).toBe(true);
    expect((await page.request.delete(`/api/months/${following(month)}/budget/${ids[index]}`)).ok()).toBe(true);
  }
}

async function order(page: Page, names: string[], section: string) {
  const shown = await sectionOf(page, section).getByRole("button", { name: /^Edytuj: / }).allTextContents();
  return shown.filter((name) => names.includes(name));
}

test("holds and drags a row to a new place and keeps the order after a reload", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop");
  const month = "2071-01";
  const names = ["A", "B", "C"].map((letter) => `${letter} zmienna ${run}`);
  await addEntries(page, month, "variable", names);
  await page.goto(`/?miesiac=${month}`);
  await expect.poll(() => order(page, names, "Wydatki")).toEqual(names);

  // Hold the row by its name, past the delay that tells a drag from a tap.
  const held = nameOf(page, names[2] ?? "");
  const target = rowOf(page, names[0] ?? "");
  await target.scrollIntoViewIfNeeded();
  // Other entries of the month can leave it just below the window.
  await held.scrollIntoViewIfNeeded();
  const from = await held.boundingBox();
  const to = await target.boundingBox();
  if (!from || !to) throw new Error("Rows are not visible");
  await page.mouse.move(from.x + 4, from.y + from.height / 2);
  await page.mouse.down();
  await page.waitForTimeout(350);
  // Pulled far above the section, the row stops at the section's edge.
  const rows = sectionOf(page, "Wydatki").getByRole("list");
  const dragged = rowOf(page, names[2] ?? "");
  await page.mouse.move(from.x + 4, 0, { steps: 12 });
  await expect.poll(async () => {
    const [list, row] = [await rows.boundingBox(), await dragged.boundingBox()];
    if (!list || !row) throw new Error("Rows are not visible");
    return list.y - row.y;
  }).toBeLessThanOrEqual(4);
  await page.mouse.move(from.x + 4, to.y + 4, { steps: 12 });
  await page.mouse.up();
  const moved = [names[2], names[0], names[1]];
  await expect.poll(() => order(page, names, "Wydatki")).toEqual(moved);

  await settled(page);
  await page.reload();
  await expect.poll(() => order(page, names, "Wydatki")).toEqual(moved);
});

test("moves a row from its grip with the keyboard", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop");
  const month = "2071-02";
  const names = ["D", "E", "F"].map((letter) => `${letter} stała ${run}`);
  await addEntries(page, month, "fixed", names);
  await page.goto(`/?miesiac=${month}`);
  await expect.poll(() => order(page, names, "Wydatki")).toEqual(names);

  const grip = page.getByRole("button", { name: `Przesuń: ${names[0]}` });
  // Space lifts the row, an arrow moves it one place and Space drops it. A key pressed
  // before the rows are measured does nothing, so wait for each announced place.
  const row = rowOf(page, names[0] ?? "");
  const announced = page.locator("[id^=DndLiveRegion]").filter({ hasText: names[0] });
  const moveBelow = async (name: string | undefined) => {
    // Rows can't be moved while the last move saves.
    await expect(grip).toBeEnabled();
    // Other tests add entries to this list at any time, so theirs can lie before and between
    // these rows. Each arrow passes one row, whoever it belongs to.
    const all = await sectionOf(page, "Wydatki").getByRole("button", { name: /^Przesuń: / }).evaluateAll((grips) => grips.map((each) => each.ariaLabel));
    const from = all.indexOf(`Przesuń: ${names[0]}`) + 1;
    const to = all.indexOf(`Przesuń: ${name}`) + 1;
    expect(to).toBeGreaterThan(from);
    await page.keyboard.press("Space");
    await expect(row).toHaveAttribute("data-dragging", "true");
    await expect(announced).toHaveText(`Podniesiono ${names[0]}.`);
    for (let place = from + 1; place <= to; place++) {
      await expect(async () => {
        await page.keyboard.press("ArrowDown");
        await expect(announced).toHaveText(new RegExp(`^${names[0]}: ${place}\\. miejsce`), { timeout: 1000 });
      }).toPass({ timeout: 10_000 });
    }
    await page.keyboard.press("Space");
    await expect(row).not.toHaveAttribute("data-dragging");
  };
  await grip.focus();
  await moveBelow(names[1]);
  await expect.poll(() => order(page, names, "Wydatki")).toEqual([names[1], names[0], names[2]]);
  await expect(grip).toBeFocused();
  await moveBelow(names[2]);
  await expect.poll(() => order(page, names, "Wydatki")).toEqual([names[1], names[2], names[0]]);

  await settled(page);
  await page.reload();
  await expect.poll(() => order(page, names, "Wydatki")).toEqual([names[1], names[2], names[0]]);
});

test("a finished month has no grips", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop");
  const month = "2071-03";
  const names = ["G", "H"].map((letter) => `${letter} zamknięta ${run}`);
  await addEntries(page, month, "fixed", names);
  // Finishing a real month would block retiring entries in every earlier month for parallel tests.
  await page.route(`**/api/months/${month}/status`, (route) => route.request().method() === "GET"
    ? route.fulfill({ json: { month, status: "finished" } })
    : route.continue());
  await page.goto(`/?miesiac=${month}`);
  await expect(page.getByRole("button", { name: "Otwórz miesiąc ponownie" })).toBeVisible();
  // Nothing there can be tapped, so the rows are read as they are.
  await expect(sectionOf(page, "Wydatki").getByRole("listitem").filter({ hasText: run })).toHaveText(names.map((name) => new RegExp(`^${name}`)));
  await expect(page.getByRole("button", { name: /^Przesuń: / })).toHaveCount(0);
  // The same rows have grips once the month is open.
  await page.unroute(`**/api/months/${month}/status`);
  await settled(page);
  await page.reload();
  for (const name of names) await expect(page.getByRole("button", { name: `Przesuń: ${name}` })).toBeVisible();
});
