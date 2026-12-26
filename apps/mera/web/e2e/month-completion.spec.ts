import { expect, test } from "@playwright/test";

// The only tests that really finish a month. A finished month keeps balances and items from
// changing in every month up to it, so theirs are earlier than those of all other tests, they
// go one after the other, and each reopens its month.
test.describe.configure({ mode: "serial" });

test("reviews a skarbonka shortage before closing the month", async ({ page, request }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop");
  const month = "2024-01";
  const run = crypto.randomUUID().slice(0, 8);
  const items = [
    { id: `account-${run}`, name: `Oszczędności testowe ${run}`, kind: "account", amount: 10_000 },
    { id: `deposit-${run}`, name: `Lokata testowa ${run}`, kind: "deposit", amount: 90_000 },
    { id: `shared-${run}`, name: `Poduszka testowa ${run}`, kind: "fund", amount: 70_000, holdingIds: [`account-${run}`, `deposit-${run}`] },
    { id: `holiday-${run}`, name: `Wakacje testowe ${run}`, kind: "fund", amount: 30_000, holdingIds: [`account-${run}`] },
  ];
  for (const { id, name, kind, amount, holdingIds } of items) {
    expect((await request.put(`/api/snapshot-items/${id}`, {
      data: { name, kind, holdingIds, activeFrom: month, balanceGrosz: amount },
    })).ok()).toBe(true);
  }

  await page.goto(`/?miesiac=${month}&widok=salda`);
  const skarbonki = page.getByRole("region", { name: "Skarbonki", exact: true });
  // The deposit can't help the skarbonka that is kept only on the account.
  await skarbonki.getByRole("button", { name: /^Brakuje 200,00/ }).click();
  const coverage = page.getByRole("dialog", { name: "Pokrycie skarbonek" });
  await expect(coverage.getByRole("listitem").filter({ hasText: `Oszczędności testowe ${run}` })).toContainText(/-200,00\s+złBrakuje/);
  await expect(coverage.getByRole("listitem").filter({ hasText: `Lokata testowa ${run}` })).toContainText(/\+200,00\s+złBez przypisania/);
  await page.keyboard.press("Escape");
  await expect(coverage).toBeHidden();
  await page.getByRole("button", { name: "Zamknij miesiąc", exact: true }).click();
  // The balances that weren't checked are listed with it, without the skarbonki.
  const review = page.getByRole("alert").filter({ hasText: new RegExp(`Brakuje 200,00.*Wakacje testowe ${run}`) });
  await expect(review.getByRole("listitem")).toHaveText([`Oszczędności testowe ${run}`, `Lokata testowa ${run}`]);
  await page.getByRole("button", { name: "Potwierdź niedobór i zamknij miesiąc" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Miesiąc zamknięty" })).toBeAttached();
  await expect(skarbonki.getByText(/Brakuje 200,00/)).toBeVisible();
  await expect(skarbonki.getByRole("button", { name: /^(Przesuń|Edytuj): / })).toHaveCount(0);
  // Nothing can be added or edited, and the month can be reopened from Budżet too.
  await expect(page.getByRole("button", { name: "Nowa pozycja" })).toHaveCount(0);
  await page.getByRole("link", { name: "Budżet", exact: true }).click();
  await page.getByRole("button", { name: "Otwórz miesiąc ponownie" }).click();
  await expect(page.getByRole("button", { name: "Zamknij miesiąc" })).toBeVisible();
  // Taken out of the month, for the other test.
  for (const { id } of items.toReversed()) {
    expect((await request.put(`/api/snapshot-items/${id}/retirement`, { data: { retiredFrom: month } })).ok()).toBe(true);
  }
});

test("finishes months in order, and reopens the latest one to correct a balance", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop");
  const run = crypto.randomUUID().slice(0, 8);
  const name = `Portfel ${run}`;
  const item = `/api/snapshot-items/cash-${run}`;
  expect((await page.request.put(item, { data: { name, kind: "cash", activeFrom: "2023-03" } })).ok()).toBe(true);

  await page.goto("/?miesiac=2023-03");
  const finish = page.getByRole("button", { name: "Zamknij miesiąc" });
  const reopen = page.getByRole("button", { name: "Otwórz miesiąc ponownie" });
  const value = page.getByRole("button", { name: `Saldo: ${name}` });
  const popup = page.getByRole("dialog", { name: `Saldo: ${name}` });
  const form = page.getByRole("dialog", { name: `Nowa transakcja: ${name}` });
  const set = async (text: string) => {
    await value.click();
    await popup.getByRole("button", { name: "Dodaj transakcję" }).click();
    // Without a balance there is nothing else to choose.
    const choice = form.getByRole("button", { name: "Ustaw kwotę" });
    if (await choice.isVisible()) await choice.click();
    await form.getByRole("textbox", { name: "Saldo", exact: true }).fill(text);
    await form.getByRole("button", { name: "Zapisz", exact: true }).click();
    await expect(popup.getByRole("button", { name: "Dodaj transakcję" })).toBeEnabled();
  };
  const close = () => popup.getByRole("button", { name: "Zamknij" }).last().click();
  // Without its opening transaction the item has no balance.
  await page.getByRole("link", { name: "Salda", exact: true }).click();
  await value.click();
  await popup.getByRole("button", { name: "Edytuj: Saldo początkowe" }).click();
  await page.getByRole("button", { name: "Usuń", exact: true }).click();
  await page.getByRole("button", { name: "Tak, usuń: Saldo początkowe" }).click();
  await expect(popup.getByText("Brak transakcji w tym miesiącu.")).toBeVisible();
  await close();
  await expect(value).toHaveText(/\s–$/);
  await page.getByRole("link", { name: "Budżet", exact: true }).click();
  await finish.click();
  await expect(page.getByText("Brak kwoty wykonania: Kwota miesięczna")).toHaveCount(0);
  await expect(page.getByText(`Brak salda: ${name}`)).toBeVisible();

  await page.getByRole("link", { name: "Salda", exact: true }).click();
  // The message came along, and goes once something is corrected.
  await expect(page.getByText(`Brak salda: ${name}`)).toBeVisible();
  await expect(page.getByText(`Brakuje: ${name}`)).toBeVisible();
  await set("0");
  await close();
  const row = page.getByRole("listitem").filter({ has: value });
  await expect(row.getByText("Sprawdzone", { exact: true })).toBeVisible();
  await expect(page.getByText("Kompletne", { exact: true })).toBeVisible();
  await expect(page.getByText(`Brak salda: ${name}`)).toHaveCount(0);
  await finish.click();
  await expect(page.getByRole("status").filter({ hasText: "Miesiąc zamknięty" })).toBeAttached();
  await page.reload();
  await expect(reopen).toBeVisible();
  await expect(value).toHaveText(/\s0,00 zł$/);
  await expect(row.getByText("Sprawdzone")).toHaveCount(0);

  // A later one waits for each month before it.
  await page.goto("/?miesiac=2023-05&widok=salda");
  await finish.click();
  await expect(page.getByText(/^Najpierw zamknij wcześniejszy miesiąc: kwiecień 2023$/i)).toBeVisible();
  // Its balance carried forward unchecked. The owner goes back, and then finishes anyway.
  await page.goto("/?miesiac=2023-04&widok=salda");
  await finish.click();
  const unchecked = page.getByRole("alert").filter({ hasText: "Salda niesprawdzone w tym miesiącu:" });
  await expect(unchecked.getByRole("listitem")).toHaveText([name]);
  await unchecked.getByRole("button", { name: "Wróć" }).click();
  await expect(unchecked).toHaveCount(0);
  await expect(finish).toBeVisible();
  await finish.click();
  await unchecked.getByRole("button", { name: "Zamknij mimo to" }).click();
  await expect(reopen).toBeVisible();

  // Only the latest is reopened, and nothing moves a balance in a month before it.
  await page.goto("/?miesiac=2023-03&widok=salda");
  await reopen.click();
  await expect(page.getByText(/^Najpierw otwórz ponownie późniejszy miesiąc: kwiecień 2023$/i)).toBeVisible();
  await page.goto("/?miesiac=2023-02&widok=salda");
  await page.getByRole("button", { name: "Nowa pozycja" }).click();
  const adding = page.getByRole("dialog", { name: "Nowa pozycja zestawienia" });
  await adding.getByLabel("Nazwa konta").fill(`Za wcześnie ${run}`);
  await adding.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText(/Najpierw otwórz ponownie: kwiecień 2023\./i);

  await page.goto("/?miesiac=2023-04&widok=salda");
  await reopen.click();
  await expect(finish).toBeVisible();
  await page.goto("/?miesiac=2023-03&widok=salda");
  await reopen.click();
  await expect(finish).toBeVisible();
  await set("25,50");
  await close();
  await expect(page.getByRole("region", { name: "Majątek netto · 31 marca 2023" }).getByText(/^25,50\s+zł$/)).toBeVisible();
  await set("0");
  // Later months don't have it.
  expect((await page.request.put(`${item}/retirement`, { data: { retiredFrom: "2023-04" } })).ok()).toBe(true);
});
