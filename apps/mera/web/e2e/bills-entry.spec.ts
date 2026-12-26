import { expect, test } from "@playwright/test";
import type { Budget } from "../src/budget/api";
import { section, settled } from "./budget-page";

// The opłaty entry of Budżet. Its amount covers every opłata, which other tests add and delete at the
// same time, so these answer for Mera.
test.use({ serviceWorkers: "block" });

const month = "2061-03";
const name = "Opłaty miesięczne";

const billsEntry: Budget["entries"][number] = {
  id: "monthly-bills", name, kind: "fixed", cadence: "monthly", defaultAmountGrosz: null, direction: "expense", type: "expense", fromBills: true,
  plannedOverrideGrosz: null, plannedAmountGrosz: 12000, recordedAmountGrosz: 12000,
};

test("shows what Opłaty charges as its final amount, and opens Opłaty for the month", async ({ page }) => {
  await page.route(`**/api/months/${month}/budget`, (route) => route.fulfill({ json: { month, entries: [billsEntry] } }));
  await page.goto(`/?miesiac=${month}`);
  const row = section(page, "Wydatki").getByRole("listitem");
  await expect(row.getByText("Stała · z Opłat")).toBeVisible();
  await expect(row.getByText("120,00 zł", { exact: true })).toBeVisible();
  await expect(row.getByText(/^plan/)).toHaveCount(0);
  // It counts, and nothing waits for the owner.
  await expect(page.getByText(/^[-−]120,00\s+zł$/)).toBeVisible();
  await expect(page.getByText("Kompletne")).toBeVisible();
  // The row has only its grip to press.
  await expect(row.getByRole("button")).toHaveCount(1);
  await expect(row.getByRole("button", { name: `Przesuń: ${name}` })).toBeEnabled();

  await row.getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { name, level: 1 })).toBeVisible();
  await expect(page.getByRole("region", { name: "Do zapłaty · Marzec 2061" })).toBeVisible();
  await page.goBack();
  await expect(row.getByRole("link", { name })).toBeVisible();
});

test("moves among the other expenses from its grip", async ({ page }) => {
  let entries: Budget["entries"] = [billsEntry, { ...billsEntry, id: "food", name: "Jedzenie", fromBills: false, defaultAmountGrosz: 100, plannedAmountGrosz: 100 }];
  let sent: unknown;
  await page.route(`**/api/months/${month}/budget`, (route) => route.fulfill({ json: { month, entries } }));
  await page.route("**/api/budget-entry-order", (route) => {
    sent = route.request().postDataJSON();
    entries = entries.toReversed();
    return route.fulfill({ status: 204 });
  });
  await page.goto(`/?miesiac=${month}`);
  const grips = section(page, "Wydatki").getByRole("button", { name: /^Przesuń: / });
  await expect(grips).toHaveCount(2);

  const announced = page.locator("[id^=DndLiveRegion]").filter({ hasText: name });
  await grips.first().focus();
  await page.keyboard.press("Space");
  await expect(announced).toHaveText(`Podniesiono ${name}.`);
  // An arrow pressed before the rows are measured is ignored.
  await expect(async () => {
    await page.keyboard.press("ArrowDown");
    await expect(announced).toHaveText(`${name}: 2. miejsce z 2.`, { timeout: 1000 });
  }).toPass({ timeout: 10_000 });
  await page.keyboard.press("Space");
  await expect.poll(() => sent).toEqual({ entryIds: ["food", "monthly-bills"] });
  await settled(page);
  await page.reload();
  await expect(grips.last()).toHaveAccessibleName(`Przesuń: ${name}`);
});
