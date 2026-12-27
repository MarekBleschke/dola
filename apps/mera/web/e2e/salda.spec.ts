import { expect, test } from "@playwright/test";
import type { Locator, Page, Route } from "@playwright/test";
import type { Snapshot } from "../src/snapshot/api";

// Salda on answers of the tests' own, for what is hard to reach in a real Mera: late
// answers, refused saves and rare states of a month.
test.use({ serviceWorkers: "block" });
// Every answer is a test's own, so the tests can run side by side.
test.describe.configure({ mode: "parallel" });

type Entry = NonNullable<Snapshot["entries"]>[number];
type Transaction = Entry["transactions"][number];
type Write = { method: string; path: string; body: Record<string, unknown>; saveId: string };

const entry = (name: string, kind: Entry["item"]["kind"], amountGrosz: number | null, more: Partial<Entry> = {}): Entry => ({
  item: { id: name, name, kind, accountId: null, holdingIds: kind === "fund" ? ["Konto"] : null }, amountGrosz, startGrosz: amountGrosz, transactions: [], ...more,
});

// Mera with an account, a skarbonka and cash. respond decides what happens to a write before
// Mera has it; without it, Mera saves everything.
async function open(page: Page, respond: (route: Route, write: Write, count: number) => Promise<unknown> | undefined = () => undefined, more: Partial<Snapshot> = {}) {
  const state = { status: "open", ...more, entries: more.entries ?? [entry("Konto", "account", 100000), entry("Wakacje", "fund", 20000), entry("Portfel", "cash", 5000)] };
  const writes: Write[] = [];
  await page.route("**/api/months/*/status", (route) => {
    if (route.request().method() === "PUT") state.status = (route.request().postDataJSON() as { status: string }).status;
    return route.fulfill({ json: { month: "2045-05", status: state.status } });
  });
  await page.route("**/api/months/*/snapshot", (route) => {
    const month = route.request().url().split("/").at(-2) ?? "";
    const { status, ...snapshot } = state;
    return route.fulfill({ json: { status, month, date: `${month}-28`, netWorthGrosz: 105000, complete: true, missingItemIds: [], ...snapshot } });
  });
  await page.route(/\/api\/(snapshot-item|months\/[^/]+\/snapshot\/)/, async (route) => {
    const write = {
      method: route.request().method(),
      path: decodeURIComponent(new URL(route.request().url()).pathname),
      body: (route.request().postDataJSON() ?? {}) as Record<string, unknown>,
      saveId: await route.request().headerValue("Idempotency-Key") ?? "",
    };
    writes.push(write);
    const answered = respond(route, write, writes.length);
    if (answered) return answered;
    if (write.path.endsWith("/retirement")) state.entries = state.entries.filter(({ item }) => item.id !== write.path.split("/").at(-2));
    await route.fulfill({ status: 204 });
  });
  await page.goto("/?miesiac=2045-05&widok=salda");
  return { state, writes };
}

const rowOf = (page: Page, name: string) => page.getByRole("listitem").filter({ hasText: name });
const valueOf = (page: Page, name: string) => page.getByRole("button", { name: `Saldo: ${name}` });
const skarbonki = (page: Page) => page.getByRole("region", { name: "Skarbonki" });
const trigger = (page: Page) => page.getByRole("button", { name: /^Wybierz miesiąc,/ });
const finish = (page: Page) => page.getByRole("button", { name: "Zamknij miesiąc" });

const transaction = (id: string, amountGrosz: number, more: Partial<Transaction> = {}): Transaction => ({ id, day: "2045-05-10", amountGrosz, description: "", isOpening: false, ...more });
const balanceOf = (page: Page, name: string) => page.getByRole("dialog", { name: `Saldo: ${name}` });
const newOf = (page: Page, name: string) => page.getByRole("dialog", { name: `Nowa transakcja: ${name}` });
const editOf = (page: Page, name: string) => page.getByRole("dialog", { name: `Edytuj transakcję: ${name}` });
const moneyIn = (form: Locator, label = "Kwota") => form.getByRole("textbox", { name: label, exact: true });
const refused = (reason: string, month: string) => ({ status: 409, json: { status: 409, errors: [{ message: "refused", value: { reason, month } }] } });

async function openNew(page: Page, name: string) {
  await balanceOf(page, name).getByRole("button", { name: "Dodaj transakcję" }).click();
  return newOf(page, name);
}

async function retire(page: Page, name: string) {
  await page.getByRole("button", { name: `Edytuj: ${name}` }).click();
  await page.getByRole("button", { name: "Usuń", exact: true }).click();
  await page.getByRole("button", { name: `Tak, usuń: ${name}` }).click();
}

test("an item that is still needed says why, with links that open the month and the screen to fix it", async ({ page }) => {
  const blockers = [
    { kind: "contribution-link", name: "Odkładanie", month: "2045-05" },
    { kind: "finished-month", name: "", month: "2045-07" },
    { kind: "recorded-contribution", name: "", month: "2045-06" },
    { kind: "skarbonka", name: "Wakacje", month: "2045-05" },
    { kind: "balance", name: "", month: "2045-04" },
    { kind: "transaction", name: "", month: "2045-08" },
  ];
  await open(page, (route, { path }) => path.endsWith("/retirement")
    ? route.fulfill({ status: 409, json: { status: 409, errors: blockers.map((value) => ({ message: "in use", value })) } })
    : route.fulfill({ status: 422 }));
  await retire(page, "Konto");
  const refusal = page.getByRole("alert").filter({ hasText: "Nie można usunąć „Konto”:" });
  await expect(refusal.getByRole("listitem")).toHaveText([
    "Pozycja budżetu „Odkładanie” kieruje na nią wpłaty. Budżet · 2045-05",
    "Ten lub późniejszy miesiąc jest zamknięty. Najpierw otwórz ponownie ostatni zamknięty. Budżet · 2045-07",
    "W budżecie zapisano wpłatę na tę pozycję. Budżet · 2045-06",
    "Skarbonka „Wakacje” trzyma w niej środki. Salda · 2045-05",
    "Pozycja kończy poprzedni miesiąc z saldem innym niż zero. Salda · 2045-04",
    "Pozycja ma transakcje w tym lub późniejszym miesiącu. Salda · 2045-08",
  ]);
  // It is read before another month is chosen, and a link is the way there.
  await expect(trigger(page)).toBeDisabled();
  const later = refusal.getByRole("link", { name: "Salda · 2045-08" });
  await later.click();
  await expect(trigger(page)).toHaveText(/Sierpień 2045$/);
  await expect(refusal).toHaveCount(0);
  await expect(trigger(page)).toBeEnabled();

  await retire(page, "Konto");
  await refusal.getByRole("link", { name: "Budżet · 2045-07" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Budżet");
  await expect(trigger(page)).toHaveText(/Lipiec 2045$/);
  await expect(page).toHaveURL("/?miesiac=2045-07");
});

test("a refused new item stays for correction, and the month waits until it is dealt with", async ({ page }) => {
  const { writes } = await open(page, (route) => route.fulfill({ status: 409 }));
  const popup = page.getByRole("dialog", { name: "Nowa pozycja zestawienia" });
  await page.getByRole("button", { name: "Nowa pozycja" }).click();
  await popup.getByLabel("Nazwa konta").fill("Nowe konto");
  await expect(moneyIn(popup, "Saldo początkowe")).toHaveValue(/^0(,00)?$/);
  await moneyIn(popup, "Saldo początkowe").fill("120,50");
  await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
  expect(writes[0]?.body).toEqual({ name: "Nowe konto", kind: "account", balanceGrosz: 12050, activeFrom: "2045-05" });
  await expect(page.getByRole("alert")).toContainText("Nie można dodać pozycji. Sprawdź, czy wybrane konta i lokaty są nadal aktywne.");
  await expect(trigger(page)).toBeDisabled();
  await page.getByRole("button", { name: "Wróć do edycji" }).click();
  await expect(trigger(page)).toBeEnabled();
  await page.getByRole("button", { name: "Nowa pozycja" }).click();
  await expect(popup.getByLabel("Nazwa konta")).toHaveValue("Nowe konto");
  await expect(moneyIn(popup, "Saldo początkowe")).toHaveValue(/^120,50$/);
});

test("a balance opens as the month's transactions, and a finished month shows the same without actions", async ({ page }) => {
  const transactions = [
    transaction("first", 100000, { day: "2045-05-01", isOpening: true }),
    transaction("saved", 25000, { day: "2045-05-05", contribution: { entryId: "odkladanie", entryName: "Odkładanie" } }),
    transaction("repair", -5000, { description: "Naprawa roweru" }),
    transaction("gift", 2000, { day: "2045-05-12" }),
  ];
  const { state } = await open(page, undefined, {
    entries: [entry("Wakacje", "fund", 122000, { startGrosz: null, transactions, formerNote: "Różnica z Excela" }), entry("Portfel", "cash", 5000), entry("Koperta", "cash", null)],
  });
  await expect(valueOf(page, "Koperta")).toHaveText(/\s–$/);
  await valueOf(page, "Portfel").click();
  await expect(balanceOf(page, "Portfel").getByText("Brak transakcji w tym miesiącu.")).toBeVisible();
  await page.keyboard.press("Escape");

  await valueOf(page, "Wakacje").click();
  const popup = balanceOf(page, "Wakacje");
  const listed = [
    /^Saldo początkowe1 maja1\s000,00\s+zł$/, /^Odkładanie5 maja · Budżet250,00\s+zł$/, /^Naprawa roweru10 maja · Wypłata-50,00\s+zł$/, /^Wpłata12 maja20,00\s+zł$/,
  ];
  const rows = popup.getByRole("region", { name: "Transakcje w tym miesiącu" }).getByRole("listitem");
  await expect(popup.getByRole("term")).toHaveText(["Na początku miesiąca", "Teraz"]);
  await expect(popup.getByRole("definition")).toHaveText(["–", /^1\s220,00\s+zł$/]);
  await expect(rows).toHaveText(listed);
  await expect(popup.getByText("Różnica z Excela")).toBeVisible();
  await expect(popup.getByRole("button", { name: /^Edytuj: / })).toHaveText(["Saldo początkowe", "Odkładanie", "Naprawa roweru", "Wpłata"]);

  state.status = "finished";
  await page.reload();
  await expect(page.getByRole("button", { name: /^(Nowa pozycja|Edytuj|Przesuń)/ })).toHaveCount(0);
  await valueOf(page, "Wakacje").click();
  await expect(popup.getByRole("term")).toHaveText(["Na początku miesiąca", "Na koniec miesiąca"]);
  await expect(rows).toHaveText(listed);
  await expect(popup.getByText("Różnica z Excela")).toBeVisible();
  await expect(rows.getByRole("button")).toHaveCount(0);
  await expect(popup.getByRole("button", { name: "Dodaj transakcję" })).toHaveCount(0);
});

for (const [kind, kinds, first] of [
  ["account", ["Wpłata", "Wypłata", "Ustaw kwotę"], { amountGrosz: 6000 }],
  ["liability", ["Spłata", "Zwiększenie długu", "Ustaw kwotę"], { amountGrosz: -6000 }],
  ["investment", ["Ustaw kwotę", "Wpłata", "Wypłata"], { balanceGrosz: 6000 }],
  ["asset", ["Ustaw kwotę", "Wpłata", "Wypłata"], { balanceGrosz: 6000 }],
] as const) {
  test(`the form for ${kind} offers its own kinds, and starts with the usual one`, async ({ page }) => {
    const { writes } = await open(page, undefined, { entries: [entry("Pozycja", kind, 100000)] });
    await valueOf(page, "Pozycja").click();
    const form = await openNew(page, "Pozycja");
    const choices = form.getByRole("group", { name: "Rodzaj transakcji" }).getByRole("button");
    await expect(choices).toHaveText([...kinds]);
    await expect(choices.first()).toHaveAttribute("aria-pressed", "true");
    // The first day, as the month is still to come.
    await expect(form.getByLabel("Dzień")).toHaveValue("2045-05-01");
    await moneyIn(form, "balanceGrosz" in first ? "Saldo" : "Kwota").fill("60");
    await form.getByRole("button", { name: "Zapisz", exact: true }).click();
    await expect.poll(() => writes.map(({ body }) => body)).toEqual([expect.objectContaining({ ...first, day: "2045-05-01", description: "" })]);
  });
}

test("an item without a balance only gets its amount set, and a wrong amount or day isn't sent", async ({ page }) => {
  const { writes } = await open(page, undefined, { entries: [entry("Kredyt", "liability", null), entry("Koperta", "cash", 0)] });
  await valueOf(page, "Kredyt").click();
  let form = await openNew(page, "Kredyt");
  const save = async () => form.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(form.getByRole("group", { name: "Rodzaj transakcji" })).toHaveCount(0);
  await moneyIn(form, "Saldo").fill("-5");
  await save();
  await expect(moneyIn(form, "Saldo")).toHaveAccessibleDescription(/Wpisz dodatnie saldo zobowiązania lub zero\./);
  await moneyIn(form, "Saldo").fill("500");
  await form.getByLabel("Dzień").fill("2045-06-01");
  await save();
  await expect(form.getByLabel("Dzień")).toHaveAccessibleDescription(/Podaj dzień nie późniejszy niż/);
  await form.getByLabel("Dzień").fill("");
  await save();
  await expect(form.getByLabel("Dzień")).toHaveAccessibleDescription(/Podaj dzień\./);
  await form.getByRole("button", { name: "Anuluj" }).click();
  await balanceOf(page, "Kredyt").getByRole("button", { name: "Zamknij" }).last().click();

  await valueOf(page, "Koperta").click();
  form = await openNew(page, "Koperta");
  await moneyIn(form).fill("0");
  await save();
  await expect(moneyIn(form)).toHaveAccessibleDescription(/Wpisz kwotę większą od zera/);
  // Another month's day is fine, and the form says where the transaction goes.
  await form.getByLabel("Dzień").fill("2045-06-03");
  await expect(form.getByLabel("Dzień")).toHaveAccessibleDescription(/Transakcja będzie w miesiącu: czerwiec 2045/i);
  expect(writes).toEqual([]);
});

for (const [reason, text] of [
  ["month-finished", /Najpierw otwórz ponownie: lipiec 2045\./i],
  ["debt-below-zero", /poniżej zera: lipiec 2045\./i],
  ["no-balance", /Najpierw użyj „Ustaw kwotę”\./],
  ["before-opening", /zaczyna się później: lipiec 2045\./i],
  ["opening-needed", /potrzebne innym transakcjom: lipiec 2045\./i],
  ["deleted-with-balance", /^Pozycja jest usunięta od: lipiec 2045\..*saldo inne niż zero/i],
  ["contribution-before-opening", /zaczyna się później: lipiec 2045\. Najpierw przenieś w Saldach/i],
  ["pair-not-allowed", /nie można połączyć tych pozycji jedną transakcją: lipiec 2045\./i],
] as const) {
  test(`a transaction refused with ${reason} says why`, async ({ page }) => {
    await open(page, (route) => route.fulfill(refused(reason, "2045-07")));
    await valueOf(page, "Konto").click();
    const form = await openNew(page, "Konto");
    await moneyIn(form).fill("5");
    await form.getByRole("button", { name: "Zapisz", exact: true }).click();
    await expect(balanceOf(page, "Konto").getByRole("alert")).toContainText(text);
  });
}

test("a transfer goes to an item that allows it, and one that the other item refuses names it and stays", async ({ page }) => {
  const { writes } = await open(page, (route, _write, count) => count === 1
    ? route.fulfill({ status: 409, json: { status: 409, errors: [{ message: "refused", value: { reason: "debt-below-zero", month: "2045-07", item: "Kredyt" } }] } })
    : route.fulfill({ status: 204 }), {
    entries: [entry("Konto", "account", 100000), entry("Portfel", "cash", 5000), entry("Koperta", "cash", null), entry("Kredyt", "liability", 9000), entry("Wakacje", "fund", 20000)],
  });
  await valueOf(page, "Konto").click();
  const popup = balanceOf(page, "Konto");
  let form = await openNew(page, "Konto");
  const target = form.getByRole("combobox", { name: "Przelew na" });
  const save = async () => form.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(form.getByRole("group", { name: "Rodzaj transakcji" }).getByRole("button")).toHaveText(["Wpłata", "Wypłata", "Przelew", "Ustaw kwotę"]);
  await expect(target).toHaveCount(0);
  await form.getByRole("button", { name: "Przelew", exact: true }).click();
  await moneyIn(form).fill("100");
  await save();
  await expect(target).toHaveAccessibleDescription("Wybierz pozycję, na którą idzie przelew.");
  expect(writes).toEqual([]);
  await target.click();
  await expect(page.getByRole("option")).toHaveText(["Portfel", "Kredyt"]);
  await page.getByRole("option", { name: "Kredyt" }).click();
  await save();
  await expect(popup.getByRole("alert")).toContainText(/Kredyt: Saldo zobowiązania spadłoby poniżej zera: lipiec 2045\./i);
  await popup.getByRole("button", { name: "Wróć do edycji" }).click();

  form = await openNew(page, "Konto");
  await expect(target).toHaveText("Kredyt");
  await moneyIn(form).fill("90");
  await save();
  await expect.poll(() => writes.length).toBe(2);
  expect(writes[1]?.path).toBe(writes[0]?.path);
  expect(writes.map(({ body }) => body)).toEqual([-10000, -9000].map((amountGrosz) => ({ amountGrosz, day: "2045-05-01", description: "", otherItemId: "Kredyt" })));
});

test("a skarbonka's transaction is also recorded on what backs it only when asked", async ({ page }) => {
  const wakacje = entry("Wakacje", "fund", 20000);
  const { writes } = await open(page, undefined, { entries: [
    entry("Konto", "account", 100000), entry("Lokata", "deposit", 5000), entry("Obce", "account", 5000),
    { ...wakacje, item: { ...wakacje.item, holdingIds: ["Konto", "Lokata"] } }, entry("Auto", "fund", 100),
  ] });
  await valueOf(page, "Wakacje").click();
  const popup = balanceOf(page, "Wakacje");
  let form = await openNew(page, "Wakacje");
  const also = form.getByRole("checkbox", { name: "Także na koncie" });
  const place = form.getByRole("combobox", { name: "Konto lub lokata" });
  const save = async () => form.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(also).not.toBeChecked();
  await moneyIn(form).fill("1");
  await save();
  await expect.poll(() => writes.length).toBe(1);

  form = await openNew(page, "Wakacje");
  await form.getByRole("button", { name: "Wypłata", exact: true }).click();
  await moneyIn(form).fill("2");
  await also.check();
  await save();
  await expect(place).toHaveAccessibleDescription("Wybierz konto lub lokatę.");
  await place.click();
  await expect(page.getByRole("option")).toHaveText(["Konto", "Lokata"]);
  await page.getByRole("option", { name: "Lokata" }).click();
  await save();
  await expect.poll(() => writes.length).toBe(2);

  // Another skarbonka is the only one to transfer to, so it needs no choice.
  form = await openNew(page, "Wakacje");
  await form.getByRole("button", { name: "Przelew", exact: true }).click();
  await expect(also).toHaveCount(0);
  await expect(form.getByRole("combobox", { name: "Przelew na" })).toHaveText("Auto");
  await moneyIn(form).fill("3");
  await save();
  await expect.poll(() => writes.length).toBe(3);
  const common = { day: "2045-05-01", description: "" };
  expect(writes.map(({ body }) => body)).toEqual([
    { ...common, amountGrosz: 100 }, { ...common, amountGrosz: -200, otherItemId: "Lokata" }, { ...common, amountGrosz: -300, otherItemId: "Auto" },
  ]);
  await expect(popup).toBeVisible();
});

test("a refused transaction keeps what was typed, for its own item", async ({ page }) => {
  const { writes } = await open(page, (route, _write, count) => route.fulfill({ status: count === 1 ? 409 : 204 }));
  await valueOf(page, "Wakacje").click();
  const popup = balanceOf(page, "Wakacje");
  let form = await openNew(page, "Wakacje");
  await form.getByRole("button", { name: "Wypłata", exact: true }).click();
  await moneyIn(form).fill("1500");
  await form.getByLabel("Dzień").fill("2045-05-20");
  await form.getByLabel("Opis (opcjonalnie)").fill("Naprawa auta");
  await form.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(form).toBeHidden();
  await expect(popup.getByRole("alert")).toContainText("Nie można zapisać transakcji.");
  await popup.getByRole("button", { name: "Wróć do edycji" }).click();

  // It outlives the popup.
  await page.keyboard.press("Escape");
  await valueOf(page, "Portfel").click();
  await expect(moneyIn(await openNew(page, "Portfel"))).toHaveValue("");
  await page.keyboard.press("Escape");
  await page.keyboard.press("Escape");
  await valueOf(page, "Wakacje").click();
  form = await openNew(page, "Wakacje");
  await expect(form.getByRole("button", { name: "Wypłata", exact: true })).toHaveAttribute("aria-pressed", "true");
  await expect(moneyIn(form)).toHaveValue(/^1\s500(,00)?$/);
  await expect(form.getByLabel("Dzień")).toHaveValue("2045-05-20");
  await expect(form.getByLabel("Opis (opcjonalnie)")).toHaveValue("Naprawa auta");
  await form.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect.poll(() => writes.length).toBe(2);
  // Under the same ID, so that Mera never has it twice.
  expect(writes.map(({ path, body }) => [path, body])).toEqual(Array(2).fill([writes[0]?.path, { amountGrosz: -150000, day: "2045-05-20", description: "Naprawa auta" }]));

  // Saved, so the next one starts blank.
  await expect(moneyIn(await openNew(page, "Wakacje"))).toHaveValue("");
});

test("a transaction whose answer was lost is sent again as the same one, and the month waits for it", async ({ page }) => {
  const { writes } = await open(page, (route, _write, count) => count === 1 ? route.abort() : route.fulfill({ status: 204 }));
  await page.route("**/api/saves/**", (route) => route.fulfill({ json: { applied: false } }));
  await valueOf(page, "Konto").click();
  const popup = balanceOf(page, "Konto");
  const form = await openNew(page, "Konto");
  await moneyIn(form).fill("15");
  await form.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(popup.getByRole("button", { name: "Ponów zapis" })).toBeVisible();
  await expect(popup.getByRole("button", { name: "Dodaj transakcję" })).toBeDisabled();
  // With the popup closed, the screen says it.
  await page.keyboard.press("Escape");
  await expect(popup).toHaveCount(0);
  for (const control of [trigger(page), finish(page), page.getByRole("link", { name: "Opłaty", exact: true })]) await expect(control).toBeDisabled();
  await page.getByRole("button", { name: "Ponów zapis" }).click();
  await expect(trigger(page)).toBeEnabled();
  await expect(finish(page)).toBeEnabled();
  expect(writes).toHaveLength(2);
  expect(writes[1]).toEqual(writes[0]);
});

test("editing a transaction sends only what was edited, and a refused edit stays apart from a new one", async ({ page }) => {
  const { state, writes } = await open(page, (route) => route.fulfill({ status: 409 }),
    { entries: [entry("Wakacje", "fund", 20000, { transactions: [transaction("auto", -5000, { description: "Auto" })] })] });
  const popup = balanceOf(page, "Wakacje");
  const edit = editOf(page, "Wakacje");
  const save = edit.getByRole("button", { name: "Zapisz", exact: true });
  await valueOf(page, "Wakacje").click();
  await popup.getByRole("button", { name: "Edytuj: Auto" }).click();
  await expect(edit.getByRole("group", { name: "Rodzaj transakcji" }).getByRole("button")).toHaveText(["Wpłata", "Wypłata"]);
  await expect(save).toBeDisabled();
  await moneyIn(edit).fill("60");
  // Another device corrects the rest meanwhile.
  state.entries = [entry("Wakacje", "fund", 20000, { transactions: [transaction("auto", -5000, { description: "Rower", day: "2045-05-11" })] })];
  await save.click();
  await expect(popup.getByRole("alert")).toContainText("Nie można zapisać zmian transakcji.");
  await popup.getByRole("button", { name: "Wróć do edycji" }).click();

  await expect(moneyIn(await openNew(page, "Wakacje"))).toHaveValue("");
  await page.keyboard.press("Escape");

  // What was typed is still there, and the rest is what Mera holds now.
  await popup.getByRole("button", { name: "Edytuj: Rower" }).click();
  await expect(moneyIn(edit)).toHaveValue(/^60(,00)?$/);
  await expect(edit.getByLabel("Opis (opcjonalnie)")).toHaveValue("Rower");
  await expect(edit.getByLabel("Dzień")).toHaveValue("2045-05-11");
  await save.click();
  await popup.getByRole("button", { name: "Wróć do edycji" }).click();
  // Given up, so it opens with what Mera holds.
  await popup.getByRole("button", { name: "Edytuj: Rower" }).click();
  await edit.getByRole("button", { name: "Anuluj" }).click();
  await popup.getByRole("button", { name: "Edytuj: Rower" }).click();
  await expect(moneyIn(edit)).toHaveValue(/^50(,00)?$/);
  expect(writes.map(({ method, path, body }) => [method, path, body])).toEqual(Array(2).fill(["PATCH", "/api/snapshot-items/Wakacje/transactions/auto", { amountGrosz: -6000 }]));
});

test("a contribution from Budżet is edited within its month, and removed only in Budżet", async ({ page }) => {
  const saved = transaction("odkladanie", 25000, { day: "2045-05-05", contribution: { entryId: "odkladanie", entryName: "Odkładanie" } });
  const { writes } = await open(page, (route, _write, count) => route.fulfill(count === 1 ? refused("month-finished", "2045-07") : { status: 204 }),
    { entries: [entry("Wakacje", "fund", 25000, { transactions: [saved] })] });
  const popup = balanceOf(page, "Wakacje");
  const edit = editOf(page, "Wakacje");
  const save = edit.getByRole("button", { name: "Zapisz", exact: true });
  await valueOf(page, "Wakacje").click();
  await popup.getByRole("button", { name: "Edytuj: Odkładanie" }).click();
  await expect(edit.getByRole("group", { name: "Rodzaj transakcji" })).toHaveCount(0);
  await expect(moneyIn(edit)).toHaveAccessibleDescription(/Zmieni się też kwota wykonania w budżecie\./);
  await expect(edit.getByText("Tę wpłatę można usunąć tylko w budżecie.")).toBeVisible();
  await expect(edit.getByRole("button", { name: "Usuń", exact: true })).toHaveCount(0);
  await expect(save).toBeDisabled();

  await moneyIn(edit).fill("270");
  await edit.getByLabel("Dzień").fill("2045-06-01");
  await expect(edit.getByText(/Transakcja będzie w miesiącu/)).toHaveCount(0);
  await save.click();
  await expect(edit.getByLabel("Dzień")).toHaveAccessibleDescription(/Podaj dzień w miesiącu: maj 2045\./i);
  await edit.getByLabel("Dzień").fill("2045-05-31");
  await save.click();
  await expect(popup.getByRole("alert")).toContainText(/Najpierw otwórz ponownie: lipiec 2045\./i);
  await popup.getByRole("button", { name: "Wróć do edycji" }).click();
  await popup.getByRole("button", { name: "Edytuj: Odkładanie" }).click();
  await expect(moneyIn(edit)).toHaveValue(/^270(,00)?$/);
  await save.click();
  await expect.poll(() => writes.map(({ method, path, body }) => [method, path, body])).toEqual(
    Array(2).fill(["PATCH", "/api/months/2045-05/snapshot/Wakacje/contributions/odkladanie", { amountGrosz: 27000, day: "2045-05-31" }]));
});

test("shows the coverage of the skarbonki, what is missing, and a month with only Excel's totals", async ({ page }) => {
  const { state } = await open(page, undefined, {
    complete: false, missingItemIds: ["Portfel"],
    entries: [
      entry("Konto", "account", 10000), entry("Lokata", "deposit", 5000), entry("Oszczędności", "account", 4000),
      entry("Wakacje", "fund", 20000), entry("Auto", "fund", 15000), entry("Dach", "fund", 3000), entry("Portfel", "cash", null),
    ],
    coverage: {
      pending: false, shortageGrosz: 20000, unallocatedGrosz: 1000, groups: [
        { holdingIds: ["Konto", "Lokata"], skarbonkaIds: ["Wakacje", "Auto"], availableGrosz: 15000, neededGrosz: 35000 },
        { holdingIds: ["Oszczędności"], skarbonkaIds: ["Dach"], availableGrosz: 4000, neededGrosz: 3000 },
      ],
    },
  });
  const skarbonki = page.getByRole("region", { name: "Skarbonki", exact: true });
  await expect(page.getByRole("region", { name: "Majątek netto (częściowo) · 28 maja 2045" }).getByText("Brakuje: Portfel")).toBeVisible();
  await skarbonki.getByRole("button", { name: /^Brakuje 200,00\s+zł$/ }).click();
  const popup = page.getByRole("dialog", { name: "Pokrycie skarbonek" });
  await expect(popup.getByRole("listitem")).toHaveText([
    /^Konto \+ LokataSaldo 150,00\s+złSkarbonki 350,00\s+zł-200,00\s+złBrakujeWakacje · Auto$/,
    /^OszczędnościSaldo 40,00\s+złSkarbonki 30,00\s+zł\+10,00\s+złBez przypisaniaDach$/,
  ]);
  await expect(popup.getByText("liczą się razem")).toBeVisible();
  await popup.getByRole("button", { name: "Zamknij" }).last().click();
  await expect(popup).toBeHidden();

  state.coverage = { pending: true, shortageGrosz: 0, unallocatedGrosz: 0, groups: [] };
  await page.reload();
  await expect(skarbonki.getByText("Pokrycie po uzupełnieniu sald")).toBeVisible();

  state.coverage = { pending: false, shortageGrosz: 0, unallocatedGrosz: 1000, groups: [] };
  await page.reload();
  await expect(skarbonki.getByRole("button", { name: /^Bez przypisania 10,00\s+zł$/ })).toBeVisible();

  // Nothing is missing or spare, so there is nothing to say.
  state.coverage = { pending: false, shortageGrosz: 0, unallocatedGrosz: 0, groups: [] };
  await page.reload();
  await expect(skarbonki.getByRole("button", { name: "Edytuj: Dach" })).toBeVisible();
  await expect(skarbonki.getByText(/Brakuje|Bez przypisania/)).toHaveCount(0);

  Object.assign(state, { entries: [], missingItemIds: [], historicalTotalsOnly: true, coverage: undefined });
  await page.reload();
  const summary = page.getByRole("region", { name: "Majątek netto · 28 maja 2045" });
  await expect(summary.getByText("Tylko sumy z Excela")).toBeVisible();
  await expect(summary.getByText("–", { exact: true })).toBeVisible();
  await expect(page.getByText("Brak aktywnych pozycji w tym miesiącu.")).toBeVisible();
});

test("a balance that is right is confirmed as it is, for the items that finishing a month asks about", async ({ page }) => {
  const { writes } = await open(page, undefined, {
    entries: [
      entry("Konto", "account", 100000), entry("Kredyt", "liability", 7000), entry("Wakacje", "fund", 20000), entry("Dom", "asset", 100),
      entry("Portfel", "cash", null), entry("Lokata", "deposit", 300, { checked: true }),
    ],
  });
  const confirm = page.getByRole("button", { name: "Saldo się zgadza" });
  for (const [name, count] of [["Wakacje", 0], ["Dom", 0], ["Portfel", 0], ["Lokata", 0], ["Konto", 1], ["Kredyt", 1]] as const) {
    await valueOf(page, name).click();
    await expect(balanceOf(page, name)).toBeVisible();
    await expect(confirm).toHaveCount(count);
    if (count) await confirm.click();
    await expect(confirm.and(page.locator(":disabled"))).toHaveCount(0);
    await page.keyboard.press("Escape");
    await expect(balanceOf(page, name)).toHaveCount(0);
  }
  expect(writes.map(({ method, path, body }) => [method, path, body.balanceGrosz])).toEqual([
    ["PUT", "/api/months/2045-05/snapshot/Konto/set-amount", 100000], ["PUT", "/api/months/2045-05/snapshot/Kredyt/set-amount", 7000],
  ]);
});

test("offers another try when the balances can't be read", async ({ page }) => {
  await page.route("**/api/months/2045-05/status", (route) => route.fulfill({ json: { month: "2045-05", status: "open" } }));
  let calls = 0;
  await page.route("**/api/months/2045-05/snapshot", (route) => calls++ === 0 ? route.fulfill({ status: 500 })
    : route.fulfill({ json: { month: "2045-05", date: "2045-05-31", entries: [], netWorthGrosz: 0, complete: true, missingItemIds: [] } }));
  await page.goto("/?miesiac=2045-05&widok=salda");
  await expect(page.getByRole("alert")).toContainText("Nie udało się odczytać sald. Sprawdź połączenie z Merą.");
  await page.getByRole("button", { name: "Spróbuj ponownie" }).click();
  await expect(page.getByText("Brak aktywnych pozycji w tym miesiącu.")).toBeVisible();
});

const amountField = (popup: Locator) => popup.getByRole("textbox", { name: "Kwota docelowa (opcjonalnie)" });
const noteField = (popup: Locator) => popup.getByLabel("Notatka (opcjonalnie)");
const saving = (target: Partial<Entry["item"]>) => {
  const wakacje = entry("Wakacje", "fund", 20000);
  return [entry("Konto", "account", 100000), { ...wakacje, item: { ...wakacje.item, ...target } }];
};

test("editing a target sends only what was edited, and a refused edit opens again over what Mera holds", async ({ page }) => {
  const { state, writes } = await open(page, (route, _write, count) => count <= 2 ? route.fulfill({ status: 409 }) : undefined,
    { entries: saving({ targetGrosz: 600000, targetMonth: "2046-05", note: "Morze" }) });
  const popup = page.getByRole("dialog", { name: "Edytuj: Wakacje" });
  const edit = async () => page.getByRole("button", { name: "Edytuj: Wakacje" }).click();
  const save = async () => popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  await edit();
  await amountField(popup).fill("7000");
  // Another device changes the rest meanwhile.
  state.entries = saving({ targetGrosz: 600000, targetMonth: "2047-01", note: "Góry" });
  await save();
  await expect(page.getByRole("alert")).toContainText("Nie można zapisać zmian pozycji.");
  await page.getByRole("button", { name: "Wróć do edycji" }).click();

  await edit();
  await expect(amountField(popup)).toHaveValue(/^7\s000(,00)?$/);
  await expect(popup.getByRole("button", { name: /^Miesiąc docelowy/ })).toContainText("Styczeń 2047");
  await expect(noteField(popup)).toHaveValue("Góry");
  await save();
  await expect(page.getByRole("alert")).toContainText("Nie można zapisać zmian pozycji.");
  await page.getByRole("button", { name: "Wróć do edycji" }).click();
  // Given up, so it opens with what Mera holds.
  await edit();
  await popup.getByRole("button", { name: "Anuluj" }).click();
  await edit();
  await expect(amountField(popup)).toHaveValue(/^6\s000(,00)?$/);
  await popup.getByRole("button", { name: "Wyczyść miesiąc docelowy" }).click();
  await noteField(popup).fill(" ");
  await save();
  await expect(trigger(page)).toBeEnabled();
  expect(writes.map(({ path, body }) => [path, body])).toEqual([
    ["/api/snapshot-items/Wakacje/target", { targetGrosz: 700000 }],
    ["/api/snapshot-items/Wakacje/target", { targetGrosz: 700000 }],
    ["/api/snapshot-items/Wakacje/target", { targetMonth: null, note: "" }],
  ]);
});

test("an edit of the name, the target and the accounts whose answer was lost is sent again as the same one", async ({ page }) => {
  const { writes } = await open(page, (route, _write, count) => count === 3 ? route.abort() : route.fulfill({ status: 204 }),
    { entries: [...saving({}), entry("Bank", "account", 100000)] });
  await page.route("**/api/saves/**", (route) => route.fulfill({ json: { applied: false } }));
  await page.getByRole("button", { name: "Edytuj: Wakacje" }).click();
  const popup = page.getByRole("dialog", { name: "Edytuj: Wakacje" });
  await popup.getByLabel("Nazwa pozycji").fill("Urlop");
  await popup.getByRole("checkbox", { name: "Bank" }).check();
  await amountField(popup).fill("6000");
  await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  await page.getByRole("button", { name: "Ponów zapis" }).click();
  await expect(trigger(page)).toBeEnabled();
  expect(writes).toHaveLength(6);
  expect(writes.slice(0, 3).map(({ path }) => path.split("/").at(-1))).toEqual(["name", "target", "holdings"]);
  expect(writes.slice(3)).toEqual(writes.slice(0, 3));
  expect(new Set(writes.map(({ saveId }) => saveId)).size).toBe(3);
});

test("a refused new skarbonka keeps its target for correction", async ({ page }) => {
  await open(page, (route) => route.fulfill({ status: 409 }));
  const popup = page.getByRole("dialog", { name: "Nowa pozycja zestawienia" });
  await page.getByRole("button", { name: "Nowa pozycja" }).click();
  await popup.getByRole("combobox", { name: "Rodzaj pozycji" }).click();
  await page.getByRole("option", { name: "Skarbonka", exact: true }).click();
  await popup.getByLabel("Nazwa pozycji").fill("Dach");
  await popup.getByRole("checkbox", { name: "Konto" }).check();
  await amountField(popup).fill("6000");
  await noteField(popup).fill("Blacha");
  await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
  await page.getByRole("button", { name: "Wróć do edycji" }).click();
  await page.getByRole("button", { name: "Nowa pozycja" }).click();
  await expect(amountField(popup)).toHaveValue(/^6\s000(,00)?$/);
  await expect(noteField(popup)).toHaveValue("Blacha");
});

test("a skarbonka kept apart from the accounts can get a target", async ({ page }) => {
  const { writes } = await open(page, undefined, { entries: saving({ holdingIds: null }) });
  await page.getByRole("button", { name: "Edytuj: Wakacje" }).click();
  const popup = page.getByRole("dialog", { name: "Edytuj: Wakacje" });
  await amountField(popup).fill("6000");
  await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect.poll(() => writes.map(({ path, body }) => [path, body])).toEqual([["/api/snapshot-items/Wakacje/target", { targetGrosz: 600000 }]]);
});

test("a finished month shows nothing of a skarbonka's target", async ({ page }) => {
  const { state } = await open(page, undefined, { entries: saving({ targetGrosz: 600000, targetMonth: "2046-05", note: "Morze" }) });
  state.entries = state.entries.map((each) => each.item.kind === "fund" ? { ...each, suggestedContributionGrosz: 50000 } : each);
  await page.reload();
  const row = rowOf(page, "Wakacje");
  await expect(row).toContainText("Konto · cel 6 000 zł · do 2046-05");
  await expect(row).toContainText("+500 zł/mies.");
  await expect(skarbonki(page)).toContainText("Sugerowane wpłaty: 500 zł");
  await expect(row).toContainText("Morze");
  await finish(page).click();
  await expect(page.getByRole("button", { name: "Otwórz miesiąc ponownie" })).toBeVisible();
  await expect(row).toHaveText(/^WakacjeKontoSaldo: Wakacje 200,00 zł$/);
  await expect(skarbonki(page)).not.toContainText("Sugerowane");
});

// What Mera says of a skarbonka saved for by May 2046, seen from May 2045.
const aimed = (name: string, amountGrosz: number | null, more: Partial<Entry>, targetMonth = "2046-05"): Entry => {
  const saved = entry(name, "fund", amountGrosz, more);
  return { ...saved, item: { ...saved.item, targetGrosz: 600000, targetMonth } };
};

test("skarbonki show what to save, that the target is reached or that it is late, and their section the total", async ({ page }) => {
  await open(page, undefined, {
    coverage: { pending: false, shortageGrosz: 0, unallocatedGrosz: 12300, groups: [] },
    entries: [
      entry("Konto", "account", 9000000),
      aimed("Wakacje", 20000, { suggestedContributionGrosz: 50000 }),
      // Reached this month, so it still counts in the month's total.
      aimed("Dach", 600000, { suggestedContributionGrosz: 120000, targetStatus: "reached" }),
      aimed("Auto", 599950, { suggestedContributionGrosz: 50050, targetStatus: "overdue" }, "2045-04"),
      // Its amount was there before the month, and a part of it is spent.
      aimed("Rower", 100, { suggestedContributionGrosz: 0 }, "2045-04"),
      entry("Kiedyś", "fund", 100),
    ],
  });
  await expect(rowOf(page, "Wakacje")).toContainText("+500 zł/mies.");
  await expect(rowOf(page, "Wakacje")).not.toContainText(/Cel osiągnięty|Po terminie/);
  await expect(rowOf(page, "Dach")).toContainText("Cel osiągnięty");
  await expect(rowOf(page, "Dach")).not.toContainText("/mies.");
  await expect(rowOf(page, "Auto")).toContainText("do 2045-04 · Po terminie");
  await expect(rowOf(page, "Auto")).toContainText("+500,50 zł/mies.");
  for (const name of ["Rower", "Kiedyś"]) await expect(rowOf(page, name)).not.toContainText(/mies\.|Cel osiągnięty|Po terminie/);
  await expect(skarbonki(page)).toContainText("Sugerowane wpłaty: 2 200,50 zł");
  await expect(skarbonki(page)).toContainText("Bez przypisania 123,00 zł");
});

test("without suggestions the Skarbonki section has no total of them", async ({ page }) => {
  await open(page, undefined, { entries: [entry("Konto", "account", 100000), aimed("Dach", 600000, { suggestedContributionGrosz: 0, targetStatus: "reached" }), entry("Wakacje", "fund", 1)] });
  await expect(rowOf(page, "Dach")).toContainText("Cel osiągnięty");
  await expect(skarbonki(page)).not.toContainText("Sugerowane");
});
