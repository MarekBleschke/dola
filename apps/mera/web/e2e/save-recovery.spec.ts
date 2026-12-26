import { expect, test } from "@playwright/test";
import type { Request } from "@playwright/test";
import { fieldOf, recordedAmount, valueOf } from "./budget-page";

test("the phone confirms an interrupted save that reached Mera without sending another write", async ({
  context, page,
}, testInfo) => {
  test.skip(testInfo.project.name !== "phone", "Phone entry");
  const month = "2033-02";
  const endpoint = `/api/months/${month}/budget/monthly-amount/recorded-amount`;
  await page.goto(`/?miesiac=${month}`);
  const amount = fieldOf(page, "Kwota miesięczna");
  const shown = valueOf(page, "Kwota miesięczna");
  await expect(shown).toHaveText(/\s–$/);

  let writes = 0;
  await page.route(endpoint, async (route) => {
    writes++;
    expect((await route.fetch()).ok()).toBe(true);
    await context.setOffline(true);
    await route.abort();
  });
  await shown.click();
  await amount.fill("125,40");
  await amount.press("Enter");
  await expect(page.getByText("Zapis niepotwierdzony.", { exact: false })).toBeVisible();
  await expect(shown).toHaveText(/\s125,40 zł$/);
  await expect(page.getByRole("button", { name: "Ponów zapis" })).toHaveCount(0);

  await context.setOffline(false);
  await expect(page.getByText("Zapis niepotwierdzony.", { exact: false })).toHaveCount(0);
  await expect(page.getByText("Zapisywanie…")).toHaveCount(0);
  await expect(shown).toHaveText(/\s125,40 zł$/);
  expect(await recordedAmount(page, month)).toBe(12540);
  expect(writes).toBe(1);
});

test("a late original write cannot overwrite a newer amount after a verified retry", async ({
  context, page,
}, testInfo) => {
  test.skip(testInfo.project.name !== "phone", "Phone entry");
  const month = "2033-03";
  const endpoint = `/api/months/${month}/budget/monthly-amount/recorded-amount`;
  await page.goto(`/?miesiac=${month}`);
  const amount = fieldOf(page, "Kwota miesięczna");
  const shown = valueOf(page, "Kwota miesięczna");
  const retry = page.getByRole("button", { name: "Ponów zapis" });
  await expect(shown).toHaveText(/\s–$/);

  let delayed: Request | undefined;
  await page.route(endpoint, async (route) => {
    if (delayed) {
      await route.continue();
      return;
    }
    delayed = route.request();
    await context.setOffline(true);
    await route.abort();
  });
  await shown.click();
  await amount.fill("84,20");
  await amount.press("Enter");
  await expect(page.getByText("Zapis niepotwierdzony.", { exact: false })).toBeVisible();
  await expect(shown).toHaveText(/\s84,20 zł$/);
  await expect(retry).toHaveCount(0);

  await context.setOffline(false);
  await expect(retry).toBeVisible();
  await retry.click();
  await expect(retry).toHaveCount(0);
  await expect(page.getByText("Zapisywanie…")).toHaveCount(0);
  await expect(shown).toHaveText(/\s84,20 zł$/);
  expect(await recordedAmount(page, month)).toBe(8420);

  expect((await page.request.put(endpoint, { data: { recordedAmountGrosz: 9130 } })).ok()).toBe(true);
  if (!delayed) throw new Error("The first request was not intercepted");
  expect((await page.request.put(delayed.url(), {
    data: delayed.postData() ?? "",
    headers: delayed.headers(),
  })).ok()).toBe(true);
  await page.reload();
  await expect(shown).toHaveText(/\s91,30 zł$/);
});

test("the installed app shell opens offline without exposing saved figures or restoring a draft", async ({
  context, page,
}, testInfo) => {
  test.skip(testInfo.project.name !== "phone", "Phone entry");
  const month = "2033-04";
  const response = await page.request.put(`/api/months/${month}/budget/monthly-amount/recorded-amount`, {
    data: { recordedAmountGrosz: 12345 },
  });
  expect(response.ok()).toBe(true);

  await page.goto(`/?miesiac=${month}`);
  const amount = fieldOf(page, "Kwota miesięczna");
  const shown = valueOf(page, "Kwota miesięczna");
  await expect(shown).toHaveText(/\s123,45 zł$/);
  await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true);

  await context.setOffline(true);
  await shown.click();
  await amount.fill("999,25");
  await amount.press("Enter");
  await expect(page.getByText("Zapis niepotwierdzony.", { exact: false })).toBeVisible();
  await page.reload();
  await expect(page.getByText("Nie udało się sprawdzić stanu miesiąca.")).toBeVisible();
  await expect(amount).toHaveCount(0);
  await expect(shown).toHaveCount(0);

  await context.setOffline(false);
  await page.getByRole("button", { name: "Sprawdź stan miesiąca" }).click();
  await expect(shown).toHaveText(/\s123,45 zł$/);
  expect(await recordedAmount(page, month)).toBe(12345);
});

test.describe(() => {
  // The app's service worker claims the page soon after it loads, and requests it
  // controls can no longer be routed, so this test runs without it.
  test.use({ serviceWorkers: "block" });

  test("retains an FWN amount after a write that never reached Mera", async ({ page }, info) => {
    test.skip(info.project.name !== "phone");
    const year = 2034;
    const id = crypto.randomUUID();
    const added = await page.request.put(`/api/fwn/${year}/expenses/${id}`, {
      data: { kind: "recurring", name: "Nowy koszt", amountGrosz: 1000 },
    });
    expect(added.ok()).toBe(true);
    await page.goto(`/?miesiac=${year}-02`);
    await page.getByRole("link", { name: "FWN", exact: true }).click();
    const shown = page.getByRole("button", { name: "Koszt roczny: Nowy koszt" });
    const amount = page.getByRole("textbox", { name: "Koszt roczny: Nowy koszt", exact: true });
    let writes = 0;
    await page.route(`**/api/fwn/${year}/expenses/${id}/amount`, async (route) => {
      writes++;
      if (writes === 1) return route.abort();
      await route.continue();
    });
    await shown.click();
    await amount.fill("25");
    await amount.press("Enter");
    // Mera was never reached, so the check finds nothing and offers to send it again.
    const retry = page.getByRole("button", { name: "Ponów zapis" });
    await expect(retry).toBeVisible();
    await expect(shown).toHaveText(/25,00 zł$/);
    await retry.click();
    await expect(retry).toHaveCount(0);
    await expect(page.getByText("Zapisywanie…")).toHaveCount(0);
    await expect(shown).toHaveText(/25,00 zł$/);
    await page.reload();
    await expect(shown).toHaveText(/25,00 zł$/);
    expect(writes).toBe(2);
    expect((await page.request.delete(`/api/fwn/${year}/expenses/${id}`)).ok()).toBe(true);
  });
});
