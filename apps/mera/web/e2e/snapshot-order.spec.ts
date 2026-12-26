import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";
import { moveBelow } from "./sorting";

// The browser-test database keeps data between runs, so each run adds its own items.
// Retiring them from their first month afterwards keeps the list short.
// Each test uses its own section, since the tests run side by side.
async function addItems(page: Page, kind: "cash" | "asset", names: string[]) {
  const ids = names.map(() => crypto.randomUUID());
  for (const [index, name] of names.entries()) {
    const item = await page.request.put(`/api/snapshot-items/${ids[index]}`, {
      data: { name, kind, activeFrom: "2047-03" },
    });
    expect(item.ok()).toBe(true);
  }
  return async () => {
    for (const id of ids) {
      const retired = await page.request.put(`/api/snapshot-items/${id}/retirement`, { data: { retiredFrom: "2047-03" } });
      expect(retired.ok()).toBe(true);
    }
  };
}

async function order(page: Page, names: string[], section = "Gotówka") {
  const shown = await page.getByRole("region", { name: section, exact: true })
    .getByRole("button", { name: /^Edytuj: / }).allTextContents();
  return shown.filter((name) => names.includes(name));
}

test("holds and drags a row to a new place and keeps the order after a reload", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop");
  const run = Date.now().toString(36);
  const names = ["A", "B", "C"].map((letter) => `${letter} ${run}`);
  const cleanUp = await addItems(page, "cash", names);
  await page.goto("/?miesiac=2047-03&widok=salda");
  await expect.poll(() => order(page, names)).toEqual(names);

  // Hold the row by its name, past the delay that tells a drag from a tap.
  const rowOf = (name: string | undefined) => page.getByRole("listitem").filter({ has: page.getByRole("button", { name: `Edytuj: ${name}`, exact: true }) });
  const held = page.getByRole("button", { name: `Edytuj: ${names[2]}`, exact: true });
  const target = rowOf(names[0]);
  // Gotówka is the last section. A drag that scrolls the page keeps the row inside
  // the list as it stood when the drag began, so start from the bottom of the page.
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  const from = await held.boundingBox();
  const to = await target.boundingBox();
  if (!from || !to) throw new Error("Rows are not visible");
  await page.mouse.move(from.x + 4, from.y + from.height / 2);
  await page.mouse.down();
  await page.waitForTimeout(350);
  // Pulled far past the section either way, the row stops at the section's edge.
  const rows = page.getByRole("region", { name: "Gotówka", exact: true }).getByRole("list");
  const dragged = rowOf(names[2]);
  const edges = async () => {
    const [list, row] = [await rows.boundingBox(), await dragged.boundingBox()];
    if (!list || !row) throw new Error("Rows are not visible");
    // The lifted row is drawn slightly larger, so allow a few pixels.
    return { above: list.y - row.y, below: row.y + row.height - (list.y + list.height) };
  };
  await page.mouse.move(from.x + 4, 0, { steps: 12 });
  await expect.poll(async () => (await edges()).above).toBeLessThanOrEqual(4);
  await page.mouse.move(from.x + 4, from.y + 2000, { steps: 12 });
  await expect.poll(async () => (await edges()).below).toBeLessThanOrEqual(4);
  await page.mouse.move(from.x + 4, to.y + 4, { steps: 12 });
  await page.mouse.up();
  const moved = [names[2], names[0], names[1]];
  await expect.poll(() => order(page, names)).toEqual(moved);

  await page.reload();
  await expect.poll(() => order(page, names)).toEqual(moved);
  await page.goto("/?miesiac=2047-05&widok=salda");
  await expect.poll(() => order(page, names)).toEqual(moved);
  await cleanUp();
});

test("moves a row from its grip with the keyboard", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop");
  const run = Date.now().toString(36);
  const [d, e, f] = [`D ${run}`, `E ${run}`, `F ${run}`] as const;
  const names = [d, e, f];
  const cleanUp = await addItems(page, "asset", names);
  await page.goto("/?miesiac=2047-03&widok=salda");
  await expect.poll(() => order(page, names, "Majątek trwały")).toEqual(names);

  const grip = page.getByRole("button", { name: `Przesuń: ${d}` });
  const section = page.getByRole("region", { name: "Majątek trwały", exact: true });
  await grip.focus();
  await moveBelow(page, section, d, e);
  await expect.poll(() => order(page, names, "Majątek trwały")).toEqual([e, d, f]);
  await expect(grip).toBeFocused();
  await moveBelow(page, section, d, f);
  await expect.poll(() => order(page, names, "Majątek trwały")).toEqual([e, f, d]);

  await page.reload();
  await expect.poll(() => order(page, names, "Majątek trwały")).toEqual([e, f, d]);
  await cleanUp();
});
