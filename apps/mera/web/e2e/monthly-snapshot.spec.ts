import { expect, test } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";
import type { Snapshot } from "../src/snapshot/api";
import { record, rowOf as entryOf, settled, valueOf as recordedOf } from "./budget-page";

const rowOf = (page: Page, name: string) => page.getByRole("listitem").filter({ has: page.getByRole("button", { name: `Edytuj: ${name}`, exact: true }) });
const valueOf = (page: Page, name: string) => page.getByRole("button", { name: `Saldo: ${name}` });
const balanceOf = (page: Page, name: string) => page.getByRole("dialog", { name: `Saldo: ${name}` });
const summary = (page: Page) => page.getByRole("region", { name: /^Majątek netto/ });

type Typed = { kind?: string; amount?: string; day?: string; description?: string };

async function fill(form: Locator, { kind, amount, day, description }: Typed) {
  if (kind) await form.getByRole("button", { name: kind, exact: true }).click();
  if (amount !== undefined) await form.getByRole("textbox", { name: /^(Kwota|Saldo|Saldo początkowe)$/ }).fill(amount);
  if (day) await form.getByLabel("Dzień").fill(day);
  if (description !== undefined) await form.getByLabel("Opis (opcjonalnie)").fill(description);
  await form.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(form).toBeHidden();
}

// From the open popup of the balance, which stays.
async function transact(page: Page, name: string, typed: Typed) {
  await balanceOf(page, name).getByRole("button", { name: "Dodaj transakcję" }).click();
  await fill(page.getByRole("dialog", { name: `Nowa transakcja: ${name}` }), typed);
}

async function close(page: Page, name: string) {
  await balanceOf(page, name).getByRole("button", { name: "Zamknij" }).last().click();
  await expect(balanceOf(page, name)).toBeHidden();
}

async function add(page: Page, kind: string, name: string, balance?: string) {
  await page.getByRole("button", { name: "Nowa pozycja" }).click();
  const popup = page.getByRole("dialog", { name: "Nowa pozycja zestawienia" });
  await popup.getByRole("combobox", { name: "Rodzaj pozycji" }).click();
  await page.getByRole("option", { name: kind, exact: true }).click();
  await popup.getByLabel("Nazwa pozycji").fill(name);
  if (balance) await popup.getByRole("textbox", { name: "Saldo początkowe" }).fill(balance);
  await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(popup).toBeHidden();
}

async function retire(page: Page, name: string) {
  await page.getByRole("button", { name: `Edytuj: ${name}`, exact: true }).click();
  const popup = page.getByRole("dialog", { name: `Edytuj: ${name}` });
  await popup.getByRole("button", { name: "Usuń", exact: true }).click();
  await expect(popup.getByText("Usunąć od tego miesiąca?")).toBeVisible();
  await popup.getByRole("button", { name: `Tak, usuń: ${name}` }).click();
  await expect(popup).toBeHidden();
}

test("a balance that is right is checked in one tap, which records nothing", async ({ page }, testInfo) => {
  const run = `${testInfo.project.name}-${crypto.randomUUID().slice(0, 8)}`;
  const name = `Koperta ${run}`;
  expect((await page.request.put(`/api/snapshot-items/${run}`, { data: { name, kind: "cash", activeFrom: "2098-01", balanceGrosz: 50000 } })).ok()).toBe(true);
  await page.goto("/?miesiac=2098-02&widok=salda");
  await valueOf(page, name).click();
  const popup = balanceOf(page, name);
  const confirm = popup.getByRole("button", { name: "Saldo się zgadza" });
  await confirm.click();
  await expect(popup.getByText("Sprawdzone w tym miesiącu.")).toBeVisible();
  await expect(confirm).toHaveCount(0);
  await expect(popup.getByText("Brak transakcji w tym miesiącu.")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(popup).toBeHidden();
  await expect(rowOf(page, name).getByText("Sprawdzone")).toBeVisible();
  await expect(valueOf(page, name)).toHaveText(/\s500,00 zł$/);
});

test("a balance is the sum of its transactions, which are added, edited, moved and deleted", async ({ page }, testInfo) => {
  const run = `${testInfo.project.name}-${crypto.randomUUID().slice(0, 8)}`;
  const name = `Naprawy ${run}`;
  const month = "/api/months/2098-02";
  const put = async (path: string, data: object) => expect((await page.request.put(path, { data })).ok()).toBe(true);
  await put(`/api/snapshot-items/${run}`, { name, kind: "fund", activeFrom: "2098-01", balanceGrosz: 1000000 });
  await put(`${month}/budget/${run}`, { name: `Wpłata ${run}`, kind: "variable", defaultAmountGrosz: null });
  await put(`${month}/budget/${run}/destination`, { destinationId: run });
  await put(`${month}/budget/${run}/recorded-amount`, { recordedAmountGrosz: 80000 });
  // The budget of later months has nothing of this.
  expect((await page.request.delete(`/api/months/2098-03/budget/${run}`)).ok()).toBe(true);

  await page.goto("/?miesiac=2098-02&widok=salda");
  const popup = balanceOf(page, name);
  const rows = popup.getByRole("region", { name: "Transakcje w tym miesiącu" }).getByRole("listitem");
  const figures = popup.getByRole("definition");
  const contribution = new RegExp(`^Wpłata ${run}1 lutego · Budżet800,00\\s+zł$`);
  await expect(valueOf(page, name)).toHaveText(/\s10\s800,00 zł$/);
  await valueOf(page, name).click();
  await expect(figures).toHaveText([/^10\s000,00\s+zł$/, /^10\s800,00\s+zł$/]);
  await expect(rows).toHaveText([contribution]);

  await transact(page, name, { kind: "Wypłata", amount: "1500", day: "2098-02-10", description: "Naprawa auta" });
  await expect(rows).toHaveText([contribution, /^Naprawa auta10 lutego · Wypłata-1\s500,00\s+zł$/]);
  await expect(figures.last()).toHaveText(/^9\s300,00\s+zł$/);
  // The difference to the amount is what is recorded, and the same amount again records nothing.
  await transact(page, name, { kind: "Ustaw kwotę", amount: "9500", day: "2098-02-20" });
  await expect(rows).toHaveText([contribution, /^Naprawa auta/, /^Wpłata20 lutego200,00\s+zł$/]);
  await transact(page, name, { kind: "Ustaw kwotę", amount: "9500", day: "2098-02-21" });
  await expect(popup.getByRole("button", { name: "Dodaj transakcję" })).toBeEnabled();
  await expect(rows).toHaveCount(3);
  // Either way it is checked, until something changes it.
  await close(page, name);
  await expect(rowOf(page, name).getByText("Sprawdzone")).toBeVisible();
  await valueOf(page, name).click();

  // What was set stays what it was when an earlier transaction is corrected.
  const edit = page.getByRole("dialog", { name: `Edytuj transakcję: ${name}` });
  await popup.getByRole("button", { name: "Edytuj: Naprawa auta" }).click();
  await fill(edit, { amount: "1600", description: "Naprawa roweru" });
  await expect(rows).toHaveText([contribution, /^Naprawa roweru10 lutego · Wypłata-1\s600,00\s+zł$/, /^Wpłata20 lutego200,00\s+zł$/]);
  await expect(figures.last()).toHaveText(/^9\s400,00\s+zł$/);
  await close(page, name);
  await expect(rowOf(page, name).getByText("Sprawdzone")).toHaveCount(0);
  await valueOf(page, name).click();

  // Moved to the next month, it counts from there.
  await popup.getByRole("button", { name: "Edytuj: Naprawa roweru" }).click();
  await fill(edit, { day: "2098-03-02" });
  await expect(rows).toHaveText([contribution, /^Wpłata20 lutego/]);
  await expect(figures.last()).toHaveText(/^11\s000,00\s+zł$/);

  // Deleted, after asking.
  await popup.getByRole("button", { name: "Edytuj: Wpłata", exact: true }).click();
  await edit.getByRole("button", { name: "Usuń", exact: true }).click();
  await edit.getByRole("button", { name: "Tak, usuń: Wpłata" }).click();
  await expect(rows).toHaveText([contribution]);
  await close(page, name);
  await expect(valueOf(page, name)).toHaveText(/\s10\s800,00 zł$/);

  await settled(page);
  await page.goto("/?miesiac=2098-03&widok=salda");
  await expect(valueOf(page, name)).toHaveText(/\s9\s200,00 zł$/);
  await valueOf(page, name).click();
  await expect(rows).toHaveText([/^Naprawa roweru2 marca/]);
  await expect(figures.first()).toHaveText(/^10\s800,00\s+zł$/);
});

test("a contribution is one amount, changed in Budżet or in Salda", async ({ page }, testInfo) => {
  const month = testInfo.project.name === "phone" ? "2099-02" : "2099-01";
  const run = `${testInfo.project.name}-${crypto.randomUUID().slice(0, 8)}`;
  const [fund, savings] = [`Wakacje ${run}`, `Wpłata ${run}`];
  const budget = `/api/months/${month}/budget`;
  const put = async (path: string, data: object) => expect((await page.request.put(path, { data })).ok()).toBe(true);
  await put(`/api/snapshot-items/${run}`, { name: fund, kind: "fund", activeFrom: month });
  await put(`${budget}/savings-${run}`, { name: savings, kind: "fixed", defaultAmountGrosz: 90000, destinationId: run });
  await put(`${budget}/savings-${run}/recorded-amount`, { recordedAmountGrosz: 80000 });

  await page.goto(`/?miesiac=${month}&widok=salda`);
  const popup = balanceOf(page, fund);
  const rows = popup.getByRole("region", { name: "Transakcje w tym miesiącu" }).getByRole("listitem");
  const edit = page.getByRole("dialog", { name: `Edytuj transakcję: ${fund}` });
  await valueOf(page, fund).click();
  await popup.getByRole("button", { name: `Edytuj: ${savings}` }).click();
  await fill(edit, { amount: "850", day: `${month}-12`, description: "Z premią" });
  const contribution = (amount: string) => rows.filter({ hasText: new RegExp(`^Z premią12 (stycznia|lutego) · Budżet${amount},00\\s+zł$`) });
  await expect(contribution("850")).toBeVisible();
  await expect(popup.getByRole("definition").last()).toHaveText(/^850,00\s+zł$/);
  await close(page, fund);

  // It is the entry's recorded amount, and its plan stays.
  await settled(page);
  await page.getByRole("link", { name: "Budżet", exact: true }).click();
  await expect(recordedOf(page, savings)).toHaveText(/\s850,00 zł$/);
  await expect(entryOf(page, savings)).toContainText(/plan 900,00 zł/);

  // Changed in Budżet, it keeps its day and description.
  await record(page, savings, "700");
  await page.getByRole("link", { name: "Salda", exact: true }).click();
  await valueOf(page, fund).click();
  await expect(contribution("700")).toBeVisible();
  await close(page, fund);

  expect((await page.request.delete(`${budget}/savings-${run}`)).ok()).toBe(true);
  await put(`/api/snapshot-items/${run}/retirement`, { retiredFrom: month });
});

test("a debt is paid off, never below zero", async ({ page }, testInfo) => {
  const run = `${testInfo.project.name}-${crypto.randomUUID().slice(0, 8)}`;
  const name = `Pożyczka ${run}`;
  expect((await page.request.put(`/api/snapshot-items/${run}`, { data: { name, kind: "liability", activeFrom: "2098-05", balanceGrosz: 50000 } })).ok()).toBe(true);
  await page.goto("/?miesiac=2098-05&widok=salda");
  await valueOf(page, name).click();
  const popup = balanceOf(page, name);
  const balance = popup.getByRole("definition").last();
  await transact(page, name, { kind: "Zwiększenie długu", amount: "100" });
  await expect(balance).toHaveText(/^600,00\s+zł$/);
  await transact(page, name, { kind: "Spłata", amount: "700" });
  await expect(popup.getByRole("alert")).toContainText(/Saldo zobowiązania spadłoby poniżej zera: maj 2098\./i);
  await popup.getByRole("button", { name: "Wróć do edycji" }).click();
  await transact(page, name, { amount: "600" });
  await expect(balance).toHaveText(/^0,00\s+zł$/);
});

test("a transfer is one change of two items, from either of them", async ({ page }, testInfo) => {
  const run = `${testInfo.project.name}-${crypto.randomUUID().slice(0, 8)}`;
  const [bank, loan, fund] = [`Konto ${run}`, `Kredyt ${run}`, `Skarbonka ${run}`];
  const month = "2098-07";
  for (const [id, data] of [
    ["bank", { name: bank, kind: "account", balanceGrosz: 100000 }], ["loan", { name: loan, kind: "liability", balanceGrosz: 50000 }],
    ["fund", { name: fund, kind: "fund", balanceGrosz: 20000, holdingIds: [`${run}-bank`] }],
  ] as const) {
    expect((await page.request.put(`/api/snapshot-items/${run}-${id}`, { data: { ...data, activeFrom: month } })).ok()).toBe(true);
  }
  await page.goto(`/?miesiac=${month}&widok=salda`);
  const rows = (name: string) => balanceOf(page, name).getByRole("region", { name: "Transakcje w tym miesiącu" }).getByRole("listitem");
  const balance = (name: string) => balanceOf(page, name).getByRole("definition").last();

  await valueOf(page, bank).click();
  await balanceOf(page, bank).getByRole("button", { name: "Dodaj transakcję" }).click();
  const added = page.getByRole("dialog", { name: `Nowa transakcja: ${bank}` });
  await added.getByRole("button", { name: "Przelew", exact: true }).click();
  await added.getByRole("combobox", { name: "Przelew na" }).click();
  // The account backs the skarbonka, which is no transfer.
  await expect(page.getByRole("option", { name: fund })).toHaveCount(0);
  await page.getByRole("option", { name: loan }).click();
  await fill(added, { amount: "300", day: "2098-07-10" });
  await expect(rows(bank).last()).toHaveText(new RegExp(`^Przelew na: ${loan}10 lipca-300,00\\s+zł$`));
  await expect(balance(bank)).toHaveText(/^700,00\s+zł$/);
  await close(page, bank);

  await valueOf(page, loan).click();
  await expect(balance(loan)).toHaveText(/^200,00\s+zł$/);
  await rows(loan).getByRole("button", { name: `Edytuj: Przelew z: ${bank}` }).click();
  const edited = page.getByRole("dialog", { name: `Edytuj transakcję: ${loan}` });
  await expect(edited.getByText(`Zmiany i usunięcie obejmą też pozycję: ${bank}.`)).toBeVisible();
  await expect(edited.getByRole("group", { name: "Rodzaj transakcji" })).toHaveCount(0);
  await fill(edited, { amount: "400", day: "2098-07-12", description: "Rata" });
  await expect(rows(loan).last()).toHaveText(new RegExp(`^Rata12 lipca · Przelew z: ${bank}-400,00\\s+zł$`));
  await close(page, loan);

  await valueOf(page, bank).click();
  await expect(rows(bank).last()).toHaveText(new RegExp(`^Rata12 lipca · Przelew na: ${loan}-400,00\\s+zł$`));
  await expect(balance(bank)).toHaveText(/^600,00\s+zł$/);
  await rows(bank).getByRole("button", { name: "Edytuj: Rata" }).click();
  const deleted = page.getByRole("dialog", { name: `Edytuj transakcję: ${bank}` });
  await deleted.getByRole("button", { name: "Usuń", exact: true }).click();
  await expect(deleted.getByText("Usunąć z obu pozycji?")).toBeVisible();
  await deleted.getByRole("button", { name: "Tak, usuń: Rata" }).click();
  await expect(balance(bank)).toHaveText(/^1\s000,00\s+zł$/);
  await close(page, bank);
  await expect(valueOf(page, loan)).toHaveText(/\s500,00 zł$/);

  // A skarbonka's withdrawal, on its account too.
  await valueOf(page, fund).click();
  await balanceOf(page, fund).getByRole("button", { name: "Dodaj transakcję" }).click();
  const withdrawn = page.getByRole("dialog", { name: `Nowa transakcja: ${fund}` });
  await withdrawn.getByRole("checkbox", { name: "Także na koncie" }).check();
  await expect(withdrawn.getByRole("combobox", { name: "Konto lub lokata" })).toHaveText(bank);
  await fill(withdrawn, { kind: "Wypłata", amount: "50", day: "2098-07-20" });
  await expect(rows(fund).last()).toHaveText(new RegExp(`^Wypłata20 lipca · także: ${bank}-50,00\\s+zł$`));
  await close(page, fund);
  await expect(valueOf(page, bank)).toHaveText(/\s950,00 zł$/);
  await expect(valueOf(page, fund)).toHaveText(/\s150,00 zł$/);

  // Gone from later months, whose totals other tests check.
  for (const id of ["fund", "bank", "loan"]) {
    const set = { transactionId: crypto.randomUUID(), balanceGrosz: 0, day: "2098-07-31" };
    expect((await page.request.put(`/api/months/${month}/snapshot/${run}-${id}/set-amount`, { data: set })).ok()).toBe(true);
    expect((await page.request.put(`/api/snapshot-items/${run}-${id}/retirement`, { data: { retiredFrom: "2098-08" } })).ok()).toBe(true);
  }
});

test("carries a balance on, and deletes an item only once nothing needs it", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop");
  const name = "Gotówka USD";
  await page.goto("/?miesiac=2041-02");
  await page.getByRole("link", { name: "Salda", exact: true }).click();
  await add(page, "Gotówka", name);
  await expect(valueOf(page, name)).toHaveText(/\s0,00 zł$/);
  await expect(page.getByText("Kompletne", { exact: true })).toBeVisible();
  await valueOf(page, name).click();
  await transact(page, name, { amount: "10" });
  await expect(balanceOf(page, name).getByRole("definition").last()).toHaveText(/^10,00\s+zł$/);
  await close(page, name);

  await settled(page);
  await page.goto("/?miesiac=2041-03&widok=salda");
  await expect(valueOf(page, name)).toHaveText(/\s10,00 zł$/);
  await retire(page, name);
  const refusal = page.getByRole("alert").filter({ hasText: `Nie można usunąć „${name}”` });
  await expect(refusal.getByRole("listitem")).toHaveText("Pozycja kończy poprzedni miesiąc z saldem innym niż zero. Salda · 2041-02");
  await refusal.getByRole("link", { name: "Salda · 2041-02" }).click();
  await valueOf(page, name).click();
  await transact(page, name, { kind: "Ustaw kwotę", amount: "0" });
  await expect(balanceOf(page, name).getByRole("definition").last()).toHaveText(/^0,00\s+zł$/);
  await close(page, name);
  await settled(page);
  await page.goto("/?miesiac=2041-03&widok=salda");
  await retire(page, name);
  await expect(rowOf(page, name)).toHaveCount(0);
  await settled(page);
  await page.goto("/?miesiac=2041-02&widok=salda");
  await expect(valueOf(page, name)).toHaveText(/\s0,00 zł$/);
});

test("a deleted item stays empty, and a contribution waits for the balance it goes to", async ({ page }, testInfo) => {
  const run = `${testInfo.project.name}-${crypto.randomUUID().slice(0, 8)}`;
  const [closed, later, savings] = [`Zamknięte ${run}`, `Późniejsze ${run}`, `Wpłata ${run}`];
  const put = async (path: string, data: object) => expect((await page.request.put(path, { data })).ok()).toBe(true);
  await put(`/api/snapshot-items/closed-${run}`, { name: closed, kind: "cash", activeFrom: "2080-01" });
  await put(`/api/snapshot-items/closed-${run}/retirement`, { retiredFrom: "2080-03" });
  await put(`/api/snapshot-items/later-${run}`, { name: later, kind: "cash", activeFrom: "2080-02" });
  // Its opening transaction is moved to March.
  const { entries } = await (await page.request.get("/api/months/2080-02/snapshot")).json() as Snapshot;
  const opening = entries?.find(({ item }) => item.name === later)?.transactions[0]?.id;
  expect((await page.request.patch(`/api/snapshot-items/later-${run}/transactions/${opening}`, { data: { day: "2080-03-01" } })).ok()).toBe(true);
  await put(`/api/months/2080-02/budget/${run}`, { name: savings, kind: "variable", defaultAmountGrosz: null, destinationId: `later-${run}` });

  await page.goto("/?miesiac=2080-02&widok=salda");
  await valueOf(page, closed).click();
  await transact(page, closed, { kind: "Wpłata", amount: "4" });
  await expect(balanceOf(page, closed).getByRole("alert")).toContainText(/Pozycja jest usunięta od: marzec 2080\./i);
  await balanceOf(page, closed).getByRole("button", { name: "Wróć do edycji" }).click();
  await close(page, closed);
  await expect(valueOf(page, closed)).toHaveText(/\s0,00 zł$/);

  await page.getByRole("link", { name: "Budżet", exact: true }).click();
  await recordedOf(page, savings).click();
  await page.getByRole("textbox", { name: `Kwota wykonania: ${savings}` }).fill("5");
  await page.keyboard.press("Enter");
  await expect(entryOf(page, savings).getByRole("alert")).toContainText(new RegExp(`${later}: Saldo tej pozycji zaczyna się później: marzec 2080\\.`, "i"));

  expect((await page.request.delete(`/api/months/2080-02/budget/${run}`)).ok()).toBe(true);
  await put(`/api/snapshot-items/later-${run}/retirement`, { retiredFrom: "2080-03" });
});

test("checks an interrupted transaction by itself, and sends it again only when asked", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "phone");
  const item = await page.request.put("/api/snapshot-items/phone-cash", {
    data: { name: "Portfel", kind: "cash", activeFrom: "2042-06", balanceGrosz: 0 },
  });
  expect(item.ok()).toBe(true);
  const writeURL = "**/api/snapshot-items/phone-cash/transactions/*";
  let writes = 0;
  await page.route(writeURL, async (route) => {
    writes++;
    expect((await route.fetch()).ok()).toBe(true);
    await route.abort();
  });

  await page.goto("/?miesiac=2042-06&widok=salda");
  const balance = balanceOf(page, "Portfel").getByRole("definition").last();
  await valueOf(page, "Portfel").click();
  await transact(page, "Portfel", { amount: "15,25" });
  // Mera has it, though its answer was lost.
  await expect(balance).toHaveText(/^15,25\s+zł$/);
  expect(writes).toBe(1);

  await page.unroute(writeURL);
  await page.route(writeURL, async (route) => {
    writes++;
    await route.abort();
  }, { times: 1 });
  await transact(page, "Portfel", { amount: "1" });
  const retry = balanceOf(page, "Portfel").getByRole("button", { name: "Ponów zapis" });
  await expect(retry).toBeVisible();
  await expect(balance).toHaveText(/^15,25\s+zł$/);
  await retry.click();
  await expect(balance).toHaveText(/^16,25\s+zł$/);
  await close(page, "Portfel");
  await expect(summary(page).getByText(/^16,25\s+zł$/)).toBeVisible();
  expect(writes).toBe(2);
});

test("links a skarbonka to accounts and lokaty from its edit popup", async ({ page, request }, info) => {
  test.skip(info.project.name !== "desktop");
  const month = "9998-01";
  const items = [
    ["parent", { name: "Bank testowy · oszczędności", kind: "account", activeFrom: month }, 100_000],
    ["reserve", { name: "Rezerwa testowa", kind: "fund", activeFrom: month, holdingIds: ["parent"] }, 25_000],
  ] as const;
  for (const [id, data, balanceGrosz] of items) {
    expect((await request.put(`/api/snapshot-items/${id}`, { data: { ...data, balanceGrosz } })).ok()).toBe(true);
  }
  await page.goto(`/?miesiac=${month}&widok=salda`);
  const account = "Bank testowy · oszczędności";
  const fund = "Rezerwa testowa";
  const deposit = "Lokata do odłożenia";
  const holdings = page.getByRole("region", { name: "Konta i lokaty", exact: true });
  const edit = (name: string) => page.getByRole("dialog", { name: `Edytuj: ${name}` });
  const openEdit = (name: string) => page.getByRole("button", { name: `Edytuj: ${name}`, exact: true }).click();
  await expect(holdings.getByRole("button", { name: `Edytuj: ${account}` })).toHaveAccessibleDescription("Konto");
  await openEdit(account);
  await expect(edit(account).getByRole("group", { name: "Gdzie są środki?" })).toHaveCount(0);
  await edit(account).getByRole("button", { name: "Zamknij" }).click();
  await expect(edit(account)).toBeHidden();

  const openFund = page.getByRole("region", { name: "Skarbonki", exact: true }).getByRole("button", { name: `Edytuj: ${fund}` });
  await expect(openFund).toHaveAccessibleDescription(account);
  await expect(valueOf(page, fund)).toHaveText(/\s250,00 zł$/);

  await add(page, "Lokata", deposit, "400");
  await expect(holdings.getByRole("button", { name: `Edytuj: ${deposit}` })).toHaveAccessibleDescription("Lokata");
  await expect(holdings.getByText(/^1\s400,00\s+zł$/)).toBeVisible();

  await openFund.click();
  const popup = edit(fund);
  await expect(popup.getByText("Zmiana kont i lokat obowiązuje od tego miesiąca.")).toBeVisible();
  await expect(popup.getByRole("button", { name: "Zapisz", exact: true })).toBeDisabled();
  // A skarbonka has to be kept somewhere.
  await popup.getByRole("checkbox", { name: account }).uncheck();
  await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(popup.getByText("Wybierz co najmniej jedno konto lub lokatę.")).toBeVisible();
  await popup.getByRole("checkbox", { name: account }).check();
  await popup.getByRole("checkbox", { name: deposit }).check();
  await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(popup).toBeHidden();
  await expect(openFund).toHaveAccessibleDescription(`${account} · ${deposit}`);
  await expect(valueOf(page, fund)).toHaveText(/\s250,00 zł$/);

  await retire(page, deposit);
  const refusal = page.getByRole("alert").filter({ hasText: `Nie można usunąć „${deposit}”` });
  await expect(refusal.getByRole("listitem")).toHaveText(`Skarbonka „${fund}” trzyma w niej środki. Salda · ${month}`);
  await refusal.getByRole("link", { name: `Salda · ${month}` }).click();
  await expect(page).toHaveURL(`/?widok=salda&miesiac=${month}`);
  await expect(refusal).toBeHidden();
  await expect(valueOf(page, deposit)).toBeVisible();
});

test("adds a skarbonka with its accounts, and says what is missing first", async ({ page, request }, info) => {
  const month = info.project.name === "phone" ? "9997-02" : "9997-01";
  const run = Math.random().toString(36).slice(2, 7);
  const account = `Konto zaplecze ${run}`;
  const name = `Skarbonka nowa ${run}`;
  expect((await request.put(`/api/snapshot-items/backing-${run}`, { data: { name: account, kind: "account", activeFrom: month } })).ok()).toBe(true);
  await page.goto(`/?miesiac=${month}&widok=salda`);
  await page.getByRole("button", { name: "Nowa pozycja" }).click();
  const popup = page.getByRole("dialog", { name: "Nowa pozycja zestawienia" });
  await expect(popup.getByLabel("Nazwa konta")).toBeVisible();
  await popup.getByRole("combobox", { name: "Rodzaj pozycji" }).click();
  await page.getByRole("option", { name: "Skarbonka" }).click();
  await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(popup.getByLabel("Nazwa pozycji")).toHaveAccessibleDescription("Podaj nazwę pozycji.");
  await expect(popup.getByText("Wybierz co najmniej jedno konto lub lokatę.")).toBeVisible();
  await popup.getByLabel("Nazwa pozycji").fill(name);
  await popup.getByRole("checkbox", { name: account }).check();
  await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(popup).toBeHidden();
  await expect(page.getByRole("button", { name: `Edytuj: ${name}` })).toHaveAccessibleDescription(account);
  await retire(page, name);
  await expect(rowOf(page, name)).toHaveCount(0);
  await retire(page, account);
  await expect(rowOf(page, account)).toHaveCount(0);
});

test("renames an item from its edit popup", async ({ page, request }, info) => {
  const month = info.project.name === "phone" ? "9996-02" : "9996-01";
  const run = Math.random().toString(36).slice(2, 7);
  const id = `rename-${month}-${run}`;
  const before = `Konto przed ${month} ${run}`;
  const after = `Konto po ${month} ${run}`;
  expect((await request.put(`/api/snapshot-items/${id}`, {
    data: { name: before, kind: "account", activeFrom: month },
  })).ok()).toBe(true);

  await page.goto(`/?miesiac=${month}&widok=salda`);
  const open = page.getByRole("button", { name: `Edytuj: ${before}` });
  const popup = page.getByRole("dialog", { name: `Edytuj: ${before}` });
  const name = popup.getByLabel("Nazwa pozycji");
  await open.click();
  await expect(name).toHaveValue(before);
  await expect(name).toHaveAccessibleDescription("Zmiana nazwy dotyczy wszystkich miesięcy.");
  await name.fill("Inna nazwa");
  await popup.getByRole("button", { name: "Anuluj" }).click();
  await expect(popup).toBeHidden();
  await expect(open).toBeVisible();

  await open.click();
  await name.fill(" ");
  await name.press("Enter");
  await expect(popup.getByText("Podaj nazwę pozycji.")).toBeVisible();
  await name.fill(after);
  await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(popup).toBeHidden();
  await expect(valueOf(page, after)).toHaveText(/\s0,00 zł$/);
  await page.reload();
  await expect(rowOf(page, after)).toBeVisible();
  await expect(open).toHaveCount(0);
  expect((await request.put(`/api/snapshot-items/${id}/retirement`, { data: { retiredFrom: month } })).ok()).toBe(true);
});
