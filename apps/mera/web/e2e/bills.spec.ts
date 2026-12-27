import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";
import { clear, openPopup, rowOf, tag } from "./bills-page";

// Opłaty is one list shared by every test, and the desktop and phone projects share the
// database. Each test names its opłaty uniquely, looks only at those, and deletes them.

// The calendar month n months from today, 1–12.
function calendarMonth(n: number) {
  const date = new Date();
  date.setDate(1);
  date.setMonth(date.getMonth() + n);
  return date.getMonth() + 1;
}

const monthNames = [
  "Styczeń", "Luty", "Marzec", "Kwiecień", "Maj", "Czerwiec",
  "Lipiec", "Sierpień", "Wrzesień", "Październik", "Listopad", "Grudzień",
];

const bills = (page: Page) => page.getByRole("region", { name: "Opłaty", exact: true });
const later = (page: Page) => page.getByRole("region", { name: "Nie w tym miesiącu", exact: true });

// The list's address, with the month it is read for or without one.
const listAddress = /\/api\/bills(\?|$)/;

async function choose(page: Page, label: string, option: string) {
  await page.getByRole("dialog").getByRole("combobox", { name: label }).click();
  await page.getByRole("option", { name: option, exact: true }).click();
}

test("adds opłaty due in the month or later, and deletes them", { tag: "@desktop" }, async ({ page }, testInfo) => {
  const id = tag(testInfo);
  const water = `Woda ${id}`;
  const service = `Serwis ${id}`;
  await page.goto("/?widok=oplaty");
  await expect(page.getByRole("heading", { name: "Opłaty miesięczne", level: 1 })).toBeVisible();
  // A month to look at, but not to finish.
  await expect(page.getByRole("button", { name: /^Wybierz miesiąc,/ })).toBeVisible();
  await expect(page.getByRole("button", { name: "Zamknij miesiąc" })).toHaveCount(0);

  // Four payments of 250 zł a year, the first this month: pick the months, then one shared amount fills them.
  await page.getByRole("button", { name: "Dodaj opłatę" }).click();
  let dialog = page.getByRole("dialog", { name: "Dodaj opłatę" });
  await dialog.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(dialog.getByText("Podaj nazwę opłaty.")).toBeVisible();
  await expect(dialog.getByText("Wpisz kwotę w każdym wybranym miesiącu.")).toBeVisible();
  await dialog.getByLabel("Nazwa", { exact: true }).fill(water);
  // Every month is picked by default, behind the calendar button.
  await expect(dialog.getByRole("checkbox", { name: "Styczeń", exact: true })).toBeHidden();
  const pick = dialog.getByRole("button", { name: "Wybierz miesiące płatności" });
  await expect(pick).toHaveAttribute("aria-expanded", "false");
  await pick.click();
  await expect(pick).toHaveAttribute("aria-expanded", "true");
  for (const month of monthNames) await expect(dialog.getByRole("checkbox", { name: month, exact: true })).toBeChecked();
  const quarterly = [0, 3, 6, 9].map((n) => monthNames[calendarMonth(n) - 1]);
  for (const month of monthNames) {
    if (!quarterly.includes(month)) await dialog.getByRole("checkbox", { name: month, exact: true }).uncheck();
  }
  await expect(dialog.getByRole("textbox", { name: monthNames[calendarMonth(1) - 1], exact: true })).toHaveCount(0);
  // The shared amount fills the picked months only once confirmed.
  await dialog.getByRole("textbox", { name: "Kwota w każdym miesiącu" }).fill("250");
  await expect(dialog.getByRole("textbox", { name: quarterly[0], exact: true })).toHaveValue("");
  await dialog.getByRole("button", { name: "Wpisz we wszystkich wybranych miesiącach" }).click();
  for (const month of quarterly) await expect(dialog.getByRole("textbox", { name: month, exact: true })).toHaveValue("250,00");
  // An invalid amount keeps the dialog open with what to fix.
  const first = dialog.getByRole("textbox", { name: quarterly[0], exact: true });
  await first.fill("abc");
  await dialog.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(dialog.getByText("Wpisz nieujemną kwotę w PLN")).toBeVisible();
  await first.fill("250");
  await dialog.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(dialog).toBeHidden();

  const waterRow = rowOf(page, water);
  await expect(waterRow.getByText("4× w roku")).toBeVisible();
  // Payment defaults to automatic.
  await expect(waterRow.getByRole("img", { name: "Płatność automatyczna" })).toBeVisible();
  await expect(waterRow.getByRole("img", { name: "Przelew ręczny" })).toHaveCount(0);
  await expect(waterRow.getByText("250,00 zł", { exact: true })).toBeVisible();
  // The charge is only text: the row has its grip and its name to press.
  await expect(waterRow.getByRole("button")).toHaveCount(2);

  // The same name in another case is refused.
  await page.getByRole("button", { name: "Dodaj opłatę" }).click();
  dialog = page.getByRole("dialog", { name: "Dodaj opłatę" });
  await dialog.getByLabel("Nazwa", { exact: true }).fill(water.toUpperCase());
  await expect(dialog.getByText("Taka opłata już jest na liście.")).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Dodaj", exact: true })).toBeDisabled();

  // One paid once a year, next month, isn't due in this one.
  await dialog.getByLabel("Nazwa", { exact: true }).fill(service);
  await dialog.getByRole("button", { name: "Wybierz miesiące płatności" }).click();
  const next = monthNames[calendarMonth(1) - 1] ?? "";
  for (const month of monthNames) if (month !== next) await dialog.getByRole("checkbox", { name: month, exact: true }).uncheck();
  await dialog.getByRole("textbox", { name: next, exact: true }).fill("360");
  await dialog.getByRole("button", { name: "Dodaj", exact: true }).click();
  const serviceRow = rowOf(page, service);
  const payment = new RegExp(`^następna: ${next.toLowerCase()} [0-9]{4} · 360,00 zł$`);
  await expect(serviceRow.getByText("1× w roku")).toBeVisible();
  await expect(later(page).getByRole("listitem").filter({ hasText: service }).getByText(payment)).toBeVisible();

  // It is due once the next month is chosen.
  await page.getByRole("button", { name: /^Następny miesiąc/ }).click();
  await expect(serviceRow.getByText("360,00 zł", { exact: true })).toBeVisible();
  await expect(later(page).getByRole("listitem").filter({ hasText: water })).toBeVisible();
  await page.getByRole("button", { name: /^Poprzedni miesiąc/ }).click();
  await expect(waterRow.getByText("250,00 zł", { exact: true })).toBeVisible();

  await page.reload();
  await expect(serviceRow.getByText(payment)).toBeVisible();

  // Deleting asks in the popup, and nothing goes until it is confirmed.
  dialog = await openPopup(page, service);
  await dialog.getByRole("button", { name: "Usuń", exact: true }).click();
  await expect(dialog.getByText("Usunąć?")).toBeVisible();
  await dialog.getByRole("button", { name: `Nie usuwaj: ${service}` }).click();
  await dialog.getByRole("button", { name: "Zamknij" }).click();
  await expect(dialog).toBeHidden();
  await expect(serviceRow.getByText(payment)).toBeVisible();
  dialog = await openPopup(page, service);
  await dialog.getByRole("button", { name: "Usuń", exact: true }).click();
  await dialog.getByRole("button", { name: `Tak, usuń: ${service}` }).click();
  await expect(dialog).toBeHidden();
  await expect(serviceRow).toHaveCount(0);
  await expect(waterRow).toBeVisible();
  await clear(page, id);
});

test("links an opłata to a Salda account in the add dialog and clears it in the popup", async ({ page }, testInfo) => {
  const id = tag(testInfo);
  const account = `Konto ${id}`;
  const bill = `Internet ${id}`;
  const month = new Date().toISOString().slice(0, 7);
  expect((await page.request.put(`/api/snapshot-items/link-${id}`, {
    headers: { "Idempotency-Key": crypto.randomUUID() },
    data: { name: account, kind: "account", activeFrom: month },
  })).ok()).toBe(true);
  await page.goto("/?widok=oplaty");

  await page.getByRole("button", { name: "Dodaj opłatę" }).click();
  const dialog = page.getByRole("dialog", { name: "Dodaj opłatę" });
  await expect(dialog.getByRole("combobox", { name: "Konto" })).toHaveText("— brak —");
  await dialog.getByLabel("Nazwa").fill(bill);
  await choose(page, "Konto", account);
  await dialog.getByRole("textbox", { name: "Kwota w każdym miesiącu" }).fill("10");
  await dialog.getByRole("button", { name: "Wpisz we wszystkich wybranych miesiącach" }).click();
  await dialog.getByRole("button", { name: "Dodaj", exact: true }).click();
  const row = rowOf(page, bill);
  await expect(row.getByText(`${account} · co miesiąc`)).toBeVisible();

  const popup = await openPopup(page, bill);
  await expect(popup.getByRole("combobox", { name: "Konto" })).toHaveText(account);
  await choose(page, "Konto", "— brak —");
  await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(popup).toBeHidden();
  await expect(row.getByText("co miesiąc")).toBeVisible();
  await expect(row.getByText(account)).toHaveCount(0);
  await clear(page, id);
  expect((await page.request.put(`/api/snapshot-items/link-${id}/retirement`, {
    headers: { "Idempotency-Key": crypto.randomUUID() }, data: { retiredFrom: month },
  })).ok()).toBe(true);
});

test("edits an opłata in the popup, and Anuluj leaves it unchanged", async ({ page }, testInfo) => {
  const id = tag(testInfo);
  const power = `Prąd ${id}`;
  const renamed = `Energia ${id}`;
  expect((await page.request.post("/api/bills", {
    headers: { "Idempotency-Key": crypto.randomUUID() },
    data: { id: `e-${id}`, name: power, charges: [{ month: calendarMonth(0), amountGrosz: 12000 }] },
  })).ok()).toBe(true);
  await page.goto("/?widok=oplaty");
  const row = rowOf(page, power);
  await expect(row.getByText("120,00 zł", { exact: true })).toBeVisible();

  // Anuluj closes the popup without saving.
  let dialog = await openPopup(page, power);
  await expect(dialog.getByLabel("Nazwa", { exact: true })).toHaveValue(power);
  await expect(dialog.getByRole("combobox", { name: "Sposób płatności" })).toHaveText("Płatność automatyczna");
  await expect(dialog.getByRole("textbox", { name: monthNames[calendarMonth(0) - 1], exact: true })).toHaveValue("120,00");
  // Only the charged month is picked.
  await dialog.getByRole("button", { name: "Wybierz miesiące płatności" }).click();
  await expect(dialog.getByRole("checkbox", { name: monthNames[calendarMonth(1) - 1], exact: true })).not.toBeChecked();
  await dialog.getByLabel("Nazwa", { exact: true }).fill("Zmieniona");
  await dialog.getByRole("button", { name: "Anuluj" }).click();
  await expect(dialog).toBeHidden();
  await expect(row).toBeVisible();

  // Zapisz is not offered until something changed; then the change saves.
  dialog = await openPopup(page, power);
  await expect(dialog.getByRole("button", { name: "Zapisz", exact: true })).toBeDisabled();
  await dialog.getByLabel("Nazwa", { exact: true }).fill(renamed);
  await choose(page, "Sposób płatności", "Przelew ręczny");
  await dialog.getByRole("textbox", { name: monthNames[calendarMonth(0) - 1], exact: true }).fill("50");
  await dialog.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(dialog).toBeHidden();
  const renamedRow = rowOf(page, renamed);
  await expect(renamedRow.getByText("50,00 zł", { exact: true })).toBeVisible();
  await expect(renamedRow.getByRole("img", { name: "Przelew ręczny" })).toBeVisible();
  await expect(renamedRow.getByRole("img", { name: "Płatność automatyczna" })).toHaveCount(0);
  await expect(rowOf(page, power)).toHaveCount(0);
  await clear(page, id);
});

async function addBill(page: Page, name: string) {
  const response = await page.request.post("/api/bills", { data: { id: crypto.randomUUID(), name, charges: [{ month: calendarMonth(0), amountGrosz: 120000 }] } });
  expect(response.ok()).toBe(true);
}

async function order(page: Page, tag: string) {
  const names = await bills(page).getByRole("button", { name: /^Edytuj: / }).allTextContents();
  return names.filter((name) => name.includes(tag));
}

test.describe("reorder", () => {
  // Other tests add opłaty to the shared list at the same time, and their rows would land between
  // these and push the held row out of view. The page shows only this test's opłaty, so the order
  // saves list only them, and blocking the service worker lets the route see every read.
  test.use({ serviceWorkers: "block" });

  // The row shows its new place before Mera saves it: wait for the save before reloading.
  const orderSaved = (page: Page) => page.waitForResponse((response) =>
    response.url().endsWith("/api/bill-order") && response.request().method() === "PUT" && response.ok());

  async function showOnly(page: Page, tag: string) {
    await page.route(listAddress, async (route) => {
      const response = await route.fetch();
      const list = await response.json() as { bills: { name: string }[] };
      await route.fulfill({ response, json: { ...list, bills: list.bills.filter(({ name }) => name.includes(tag)) } });
    });
  }

  test("drags an opłata with the mouse and moves another from its grip, and the order survives a reload", { tag: "@desktop-only" }, async ({ page }, testInfo) => {
    const id = tag(testInfo);
    const names = ["A", "B", "C"].map((name) => `${name} ${id}`);
    for (const name of names) await addBill(page, name);
    await showOnly(page, id);
    await page.goto("/?widok=oplaty");
    await expect.poll(() => order(page, id)).toEqual(names);

    // Held past 250 ms, the last row lifts, then drops onto the first place.
    const held = page.getByRole("button", { name: `Edytuj: ${names[2]}` });
    const target = rowOf(page, names[0] ?? "");
    await target.scrollIntoViewIfNeeded();
    const from = await held.boundingBox();
    const to = await target.boundingBox();
    if (!from || !to) throw new Error("Rows are not visible");
    await page.mouse.move(from.x + 4, from.y + from.height / 2);
    await page.mouse.down();
    await expect(rowOf(page, names[2] ?? "")).toHaveAttribute("data-dragging", "true");
    await page.mouse.move(from.x + 4, to.y + 4, { steps: 12 });
    let saved = orderSaved(page);
    await page.mouse.up();
    const moved = [names[2], names[0], names[1]];
    await expect.poll(() => order(page, id)).toEqual(moved);
    await saved;
    await page.reload();
    await expect.poll(() => order(page, id)).toEqual(moved);

    // The keyboard lifts a row from its grip and moves it one place down, waiting for each announcement.
    const grip = page.getByRole("button", { name: `Przesuń: ${names[2]}` });
    const row = rowOf(page, names[2] ?? "");
    const announced = page.locator("[id^=DndLiveRegion]");
    await grip.focus();
    await page.keyboard.press("Space");
    await expect(row).toHaveAttribute("data-dragging", "true");
    await expect(announced).toHaveText(`Podniesiono ${names[2]}.`);
    // An arrow pressed before the rows are measured is ignored.
    await expect(async () => {
      await page.keyboard.press("ArrowDown");
      await expect(announced).toHaveText(`${names[2]}: 2. miejsce z 3.`, { timeout: 1000 });
    }).toPass({ timeout: 10_000 });
    saved = orderSaved(page);
    await page.keyboard.press("Space");
    const keyed = [names[0], names[2], names[1]];
    await expect.poll(() => order(page, id)).toEqual(keyed);
    await saved;
    // The focus stays on the grip, for another move.
    await expect(grip).toBeFocused();
    await page.reload();
    await expect.poll(() => order(page, id)).toEqual(keyed);
    await clear(page, id);
  });
});

test.describe("summary", () => {
  // The summary covers every opłata, so these tests answer for Mera.
  test.use({ serviceWorkers: "block" });

  const bill = (name: string, fields: Record<string, unknown>) => ({
    id: name, name, charges: [{ month: 9, amountGrosz: 10000 }], chargeGrosz: 10000, nextPayment: { month: "2028-09", date: null, amountGrosz: 10000 },
    paymentDay: null, paymentsInMonth: null, linkedItemId: null, linkedItemName: null, linkedItemRetired: false, paymentMethod: "automatic", ...fields,
  });
  const list = (bills: ReturnType<typeof bill>[], totals = {}) => ({
    month: "2027-09", bills, amountDueGrosz: 0, manualAmountDueGrosz: 0, monthlyAverageGrosz: 0, ...totals,
  });

  test("shows what is due in the month, and the other opłaty by their next payment", async ({ page }) => {
    const monthly = Array.from({ length: 12 }, (_, index) => ({ month: index + 1, amountGrosz: 15000 }));
    const asked: (string | null)[] = [];
    await page.route(listAddress, (route) => {
      asked.push(new URL(route.request().url()).searchParams.get("month"));
      return route.fulfill({
        json: list([
          bill("Serwis", { chargeGrosz: null, nextPayment: { month: "2028-02", date: "2028-02-10", amountGrosz: 36000 }, paymentDay: 10 }),
          bill("Ubezpieczenie", { chargeGrosz: 120000, paymentMethod: "manual" }),
          bill("Woda", { chargeGrosz: null, nextPayment: { month: "2027-10", date: null, amountGrosz: 123456 } }),
          bill("Gaz", { chargeGrosz: null, nextPayment: { month: "2027-10", date: "2027-10-31", amountGrosz: 100 } }),
          bill("Prąd", { charges: monthly, chargeGrosz: 15000 }),
        ], { amountDueGrosz: 135000, manualAmountDueGrosz: 120000, monthlyAverageGrosz: 28000 }),
      });
    });
    await page.goto("/?widok=oplaty&miesiac=2027-09");
    const summary = page.getByRole("region", { name: "Do zapłaty · Wrzesień 2027" });
    await expect(summary.getByText(/^1\s350,00\s+zł$/)).toBeVisible();
    await expect(summary.getByText(/^ręcznie: 1\s200,00\s+zł · średnio 280,00\s+zł\/mies\.$/)).toBeVisible();
    expect(asked).toEqual(["2027-09"]);

    const section = bills(page);
    await expect(section.getByText(/^1\s350,00\s+zł$/)).toBeVisible();
    await expect(section.getByRole("button", { name: /^Edytuj: / })).toHaveText(["Ubezpieczenie", "Prąd"]);
    await expect(rowOf(page, "Ubezpieczenie").getByText("1× w roku")).toBeVisible();
    await expect(rowOf(page, "Prąd").getByText("150,00 zł", { exact: true })).toBeVisible();
    await expect(rowOf(page, "Ubezpieczenie").getByRole("img", { name: "Przelew ręczny" })).toBeVisible();
    // The icon's meaning is spoken with the name, like the rest of the line.
    await expect(page.getByRole("button", { name: "Edytuj: Prąd" })).toHaveAccessibleDescription("Płatność automatyczna co miesiąc");

    // The soonest first, the one without a day last in its month, and nothing to drag.
    await expect(later(page).getByRole("button")).toHaveText(["Gaz", "Woda", "Serwis"]);
    await expect(rowOf(page, "Woda").getByText(/^następna: październik 2027 · 1\s234,56 zł$/)).toBeVisible();
    await expect(rowOf(page, "Serwis").getByText("następna: 10 lutego 2028 · 360,00 zł")).toBeVisible();
    await expect(rowOf(page, "Serwis").getByText("1× w roku, 10. dnia")).toBeVisible();
  });

  test("groups what is due by account or payment method, and remembers it", async ({ page }) => {
    await page.route(listAddress, (route) => route.fulfill({
      json: list([
        bill("Woda", { chargeGrosz: 100, paymentMethod: "manual" }),
        bill("Czynsz", { chargeGrosz: 5000, linkedItemId: "b", linkedItemName: "Bank" }),
        bill("Gaz", { chargeGrosz: 300, linkedItemId: "b", linkedItemName: "Bank", paymentMethod: "manual" }),
        bill("OC", { chargeGrosz: null, linkedItemId: "b", linkedItemName: "Bank" }),
      ], { amountDueGrosz: 5400 }),
    }));
    await page.goto("/?widok=oplaty&miesiac=2027-09");
    const grouping = (name: string) => page.getByRole("group", { name: "Grupuj" }).getByRole("button", { name, exact: true });
    const group = (name: string) => grouping(name).click();
    // Without the month, which is a heading too.
    const headings = page.getByRole("heading", { level: 2 }).filter({ hasNotText: "Wrzesień" });
    const region = (name: string) => page.getByRole("region", { name, exact: true });
    await expect(grouping("Bez grupowania")).toHaveAttribute("aria-pressed", "true");
    await expect(headings).toHaveText(["Opłaty", "Nie w tym miesiącu"]);

    await group("Konto");
    await expect(headings).toHaveText(["Bank", "Bez konta", "Nie w tym miesiącu"]);
    await expect(region("Bank").getByRole("button", { name: /^Edytuj: / })).toHaveText(["Czynsz", "Gaz"]);
    await expect(region("Bank").getByText(/^53,00\s+zł$/)).toBeVisible();
    await page.reload();
    await expect(headings).toHaveText(["Bank", "Bez konta", "Nie w tym miesiącu"]);

    // A row moves within its group, and only the group's opłaty are sent.
    let sent: unknown;
    await page.route("**/api/bill-order", (route) => {
      sent = route.request().postDataJSON();
      return route.fulfill({ status: 204 });
    });
    const announced = page.locator("[id^=DndLiveRegion]").filter({ hasText: "Czynsz" });
    await page.getByRole("button", { name: "Przesuń: Czynsz" }).focus();
    await page.keyboard.press("Space");
    await expect(announced).toHaveText("Podniesiono Czynsz.");
    await expect(async () => {
      await page.keyboard.press("ArrowDown");
      await expect(announced).toHaveText("Czynsz: 2. miejsce z 2.", { timeout: 1000 });
    }).toPass({ timeout: 10_000 });
    await page.keyboard.press("Space");
    await expect.poll(() => sent).toEqual({ itemIds: ["Gaz", "Czynsz"] });

    await group("Sposób płatności");
    await expect(headings).toHaveText(["Przelew ręczny", "Płatność automatyczna", "Nie w tym miesiącu"]);
    await group("Bez grupowania");
    await expect(headings).toHaveText(["Opłaty", "Nie w tym miesiącu"]);
  });

  test("shows an empty plan with no section", async ({ page }) => {
    await page.route(listAddress, (route) => route.fulfill({
      json: list([]),
    }));
    await page.goto("/?widok=oplaty");
    await expect(page.getByRole("region", { name: "Do zapłaty · Wrzesień 2027" })).toContainText("–");
    await expect(page.getByText("Brak opłat. Dodaj pierwszą przyciskiem +")).toBeVisible();
    await expect(bills(page)).toHaveCount(0);
  });

  test("still lists the opłaty when Salda cannot be read, keeping the current link", async ({ page }) => {
    await page.route(listAddress, (route) => route.fulfill({
      json: list([bill("Internet", { linkedItemId: "lipabank", linkedItemName: "LipaBank" })]),
    }));
    await page.route("**/api/months/*/snapshot", (route) => route.fulfill({ status: 500 }));
    await page.goto("/?widok=oplaty");
    const row = rowOf(page, "Internet");
    await expect(row.getByText("LipaBank · 1× w roku")).toBeVisible();

    const konto = (await openPopup(page, "Internet")).getByRole("combobox", { name: "Konto" });
    await expect(konto).toHaveText("LipaBank");
    await konto.click();
    await expect(page.getByRole("option")).toHaveText(["— brak —", "LipaBank"]);
  });

  test("offers the accounts active today, whatever month is shown", async ({ page }) => {
    await page.clock.setFixedTime(new Date("2027-12-10T12:00:00"));
    await page.route(listAddress, (route) => route.fulfill({ json: list([bill("Internet", {})]) }));
    // One account was closed and another opened after the month shown.
    const account = (name: string) => ({ item: { id: name, name, kind: "account" } });
    await page.route("**/api/months/*/snapshot", (route) => route.fulfill({
      json: { entries: [account(route.request().url().includes("/2027-12/") ? "Nowe konto" : "Stare konto")] },
    }));
    await page.goto("/?widok=oplaty&miesiac=2027-09");
    await (await openPopup(page, "Internet")).getByRole("combobox", { name: "Konto" }).click();
    await expect(page.getByRole("option")).toHaveText(["— brak —", "Nowe konto"]);
  });

  test("keeps the link to a closed account when something else changes", async ({ page }) => {
    const linked = bill("Internet", { linkedItemId: "stare", linkedItemName: "Stare konto", linkedItemRetired: true });
    let sent: unknown;
    await page.route(listAddress, (route) => route.fulfill({ json: list([linked]) }));
    await page.route("**/api/bills/Internet", (route) => {
      sent = route.request().postDataJSON();
      return route.fulfill({ status: 204 });
    });
    await page.route("**/api/months/*/snapshot", (route) => route.fulfill({ json: { entries: [{ item: { id: "nowe", name: "Nowe konto", kind: "account" } }, { item: { id: "dom", name: "Dom", kind: "asset" } }] } }));
    await page.goto("/?widok=oplaty");
    await expect(rowOf(page, "Internet").getByText("Stare konto (zamknięte) · 1× w roku")).toBeVisible();

    const popup = await openPopup(page, "Internet");
    const konto = popup.getByRole("combobox", { name: "Konto" });
    await expect(konto).toHaveText("Stare konto (zamknięte)");
    await konto.click();
    // Only accounts and skarbonki can be linked, and the closed one only here.
    await expect(page.getByRole("option")).toHaveText(["— brak —", "Nowe konto", "Stare konto (zamknięte)"]);
    await page.keyboard.press("Escape");
    await popup.getByRole("textbox", { name: "Wrzesień" }).fill("1300");
    await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
    await expect(popup).toBeHidden();
    expect(sent).toEqual({ name: "Internet", paymentMethod: "automatic", charges: [{ month: 9, amountGrosz: 130000 }], linkedItemId: "stare" });
  });

  test("asks for a month, and fills the picked ones only from an amount it can read", async ({ page }) => {
    await page.route(listAddress, (route) => route.fulfill({
      json: list([bill("Woda", { charges: [{ month: 2, amountGrosz: 100 }, { month: 3, amountGrosz: 200 }], chargeGrosz: null })]),
    }));
    await page.goto("/?widok=oplaty");
    const popup = await openPopup(page, "Woda");
    const shared = popup.getByRole("textbox", { name: "Kwota w każdym miesiącu" });
    const february = popup.getByRole("textbox", { name: "Luty" });
    // The months differ, so they have no shared amount yet.
    await expect(shared).toHaveValue("");
    for (const wrong of ["-5", "1,234", "10000000000"]) {
      await shared.fill(wrong);
      await shared.press("Enter");
      await expect(shared).toHaveAccessibleDescription(/Wpisz nieujemną kwotę w PLN/);
      await expect(february).toHaveValue("1,00");
    }
    // Enter fills the months, and doesn't send the form.
    await shared.fill("1 234,5");
    await shared.press("Enter");
    await expect(shared).not.toHaveAccessibleDescription(/Wpisz/);
    await expect(february).toHaveValue(/^1\s234,50$/);
    await expect(popup.getByRole("textbox", { name: "Marzec" })).toHaveValue(/^1\s234,50$/);
    await expect(popup).toBeVisible();

    await popup.getByRole("button", { name: "Wybierz miesiące płatności" }).click();
    for (const month of ["Luty", "Marzec"]) await popup.getByRole("checkbox", { name: month }).uncheck();
    await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
    await expect(popup.getByText("Wybierz co najmniej jeden miesiąc.")).toBeVisible();
    // A month that is picked again starts without its old amount.
    await popup.getByRole("checkbox", { name: "Luty" }).check();
    await expect(february).toHaveValue("");
    await expect(february).toHaveAttribute("aria-invalid", "true");
  });

  test("a save with no month opens the picker, which stays open while months are picked and closes from its button", async ({ page }) => {
    await page.goto("/?widok=oplaty");
    await page.getByRole("button", { name: "Dodaj opłatę" }).click();
    const popup = page.getByRole("dialog", { name: "Dodaj opłatę", exact: true });
    await popup.getByRole("textbox", { name: "Nazwa" }).fill(`Picker ${crypto.randomUUID().slice(0, 6)}`);
    const picker = popup.getByRole("button", { name: "Wybierz miesiące płatności" });
    await picker.click();
    for (const month of monthNames) await popup.getByRole("checkbox", { name: month }).uncheck();
    await picker.click();
    await expect(popup.getByRole("group", { name: "Miesiące płatności" })).toBeHidden();
    await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
    const chips = popup.getByRole("group", { name: "Miesiące płatności" });
    await expect(chips).toBeVisible();
    await popup.getByRole("checkbox", { name: "Luty" }).check();
    await popup.getByRole("checkbox", { name: "Marzec" }).check();
    await expect(chips).toBeVisible();
    await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
    await expect(chips).toBeVisible();
    await picker.click();
    await expect(chips).toBeHidden();
  });

  test("keeps an amount that can't be read when the popup is closed and opened again", async ({ page }) => {
    await page.goto("/?widok=oplaty");
    await page.getByRole("button", { name: "Dodaj opłatę" }).click();
    let popup = page.getByRole("dialog", { name: "Dodaj opłatę", exact: true });
    await popup.getByRole("textbox", { name: "Kwota w każdym miesiącu" }).fill("12,345");
    await popup.getByRole("button", { name: "Anuluj" }).click();
    await page.getByRole("button", { name: "Dodaj opłatę" }).click();
    popup = page.getByRole("dialog", { name: "Dodaj opłatę", exact: true });
    await expect(popup.getByRole("textbox", { name: "Kwota w każdym miesiącu" })).toHaveValue("12,345");
  });

  test("offers another try after a failed load", async ({ page }) => {
    let calls = 0;
    await page.route(listAddress, (route) => calls++ === 0
      ? route.fulfill({ status: 500 })
      : route.fulfill({ json: list([]) }));
    await page.goto("/?widok=oplaty");
    await page.getByRole("button", { name: "Spróbuj ponownie" }).click();
    await expect(page.getByText("Brak opłat. Dodaj pierwszą przyciskiem +")).toBeVisible();
  });
});

test.describe("saving", () => {
  test.use({ serviceWorkers: "block" });

  // The list as Mera would hold it, with one opłata and whatever a test adds.
  async function answer(page: Page, names: string[]) {
    await page.route(listAddress, async (route) => {
      if (route.request().method() !== "GET") return route.fallback();
      await route.fulfill({
        json: {
          month: "2027-09",
          bills: names.map((name) => ({
            id: name, name, charges: [{ month: 9, amountGrosz: 12000 }], chargeGrosz: 12000, nextPayment: { month: "2028-09", date: null, amountGrosz: 12000 },
            paymentDay: null, paymentsInMonth: null, linkedItemId: null, linkedItemName: null, linkedItemRetired: false, paymentMethod: "automatic",
          })),
          amountDueGrosz: 12000 * names.length, manualAmountDueGrosz: 0, monthlyAverageGrosz: 1000 * names.length,
        },
      });
    });
  }

  test("a refused opłata stays in the popup, to be corrected", async ({ page }) => {
    const names = ["Gaz"];
    await answer(page, names);
    let writes = 0;
    await page.route(listAddress, (route) => {
      if (route.request().method() !== "POST") return route.fallback();
      writes++;
      if (writes === 1) return route.fulfill({ status: 409 });
      names.push("Woda");
      return route.fulfill({ status: 204 });
    });
    await page.goto("/?widok=oplaty");
    const add = page.getByRole("button", { name: "Dodaj opłatę" });
    await add.click();
    const popup = page.getByRole("dialog", { name: "Dodaj opłatę" });
    await popup.getByLabel("Nazwa", { exact: true }).fill("Woda");
    await popup.getByRole("textbox", { name: "Kwota w każdym miesiącu" }).fill("120");
    await popup.getByRole("button", { name: "Wpisz we wszystkich wybranych miesiącach" }).click();
    await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
    const refusal = page.getByRole("alert").filter({ hasText: "Nie można dodać opłaty. Taka opłata już jest na liście." });
    await expect(refusal).toBeVisible();
    await page.getByRole("button", { name: "Wróć do edycji" }).click();
    await expect(refusal).toHaveCount(0);

    await add.click();
    await expect(popup.getByLabel("Nazwa", { exact: true })).toHaveValue("Woda");
    await expect(popup.getByRole("textbox", { name: "Styczeń" })).toHaveValue("120,00");
    await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
    await expect(rowOf(page, "Woda")).toBeVisible();
    // Saved, so the next one starts blank.
    await add.click();
    await expect(popup.getByLabel("Nazwa", { exact: true })).toHaveValue("");
  });

  test("a change whose save can't be confirmed is checked, then sent again only when asked", async ({ page }) => {
    await answer(page, ["Gaz"]);
    const saves: string[] = [];
    let checks = 0;
    await page.route("**/api/bills/Gaz", async (route) => {
      saves.push(await route.request().headerValue("Idempotency-Key") ?? "");
      return saves.length === 1 ? route.abort() : route.fulfill({ status: 204 });
    });
    await page.route("**/api/saves/**", (route) => ++checks === 1 ? route.abort() : route.fulfill({ json: { applied: false } }));
    await page.goto("/?widok=oplaty");
    const popup = await openPopup(page, "Gaz");
    await popup.getByRole("textbox", { name: "Wrzesień" }).fill("240");
    await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
    await expect(page.getByRole("alert")).toContainText("Zapis niepotwierdzony. Sprawdź połączenie z Merą.");

    // Nothing else can change until it is settled.
    await expect(page.getByRole("button", { name: "Dodaj opłatę" })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Przesuń: Gaz" })).toBeDisabled();
    await expect(page.getByRole("button", { name: /^Wybierz miesiąc,/ })).toBeDisabled();
    await page.getByRole("button", { name: "Edytuj: Gaz" }).click({ force: true });
    await expect(popup).toBeHidden();
    await expect(page.getByRole("link", { name: "Salda", exact: true })).toBeDisabled();

    await page.getByRole("button", { name: "Sprawdź zapis" }).click();
    await expect(page.getByText("Sprawdzono stan zapisu. Zmiana nadal czeka na zapis.")).toBeVisible();
    expect(saves).toHaveLength(1);
    await page.getByRole("button", { name: "Ponów zapis" }).click();
    await expect(page.getByRole("button", { name: "Ponów zapis" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Dodaj opłatę" })).toBeEnabled();
    // The same save, so that Mera can't apply it twice.
    expect(saves).toHaveLength(2);
    expect(saves[1]).toBe(saves[0]);
  });

  // Enough to move one opłata below the other from its grip.
  async function moveDown(page: Page, name: string) {
    const announced = page.locator("[id^=DndLiveRegion]");
    await page.getByRole("button", { name: `Przesuń: ${name}` }).focus();
    await page.keyboard.press("Space");
    await expect(announced).toHaveText(`Podniesiono ${name}.`);
    await expect(async () => {
      await page.keyboard.press("ArrowDown");
      await expect(announced).toHaveText(`${name}: 2. miejsce z 2.`, { timeout: 1000 });
    }).toPass({ timeout: 10_000 });
    await page.keyboard.press("Space");
  }

  test("a change that didn't reach Mera can be given up once that is known, and Mera's order shows", async ({ page }) => {
    await answer(page, ["Gaz", "Woda"]);
    await page.route("**/api/bill-order", (route) => route.abort());
    let checks = 0;
    await page.route("**/api/saves/**", (route) => ++checks === 1 ? route.abort() : route.fulfill({ json: { applied: false } }));
    await page.goto("/?widok=oplaty");
    const names = bills(page).getByRole("button", { name: /^Edytuj: / });
    const giveUp = page.getByRole("button", { name: "Porzuć zmianę" });
    await moveDown(page, "Gaz");
    await expect(names).toHaveText(["Woda", "Gaz"]);
    await expect(page.getByRole("alert")).toContainText("Zapis niepotwierdzony.");
    await expect(giveUp).toHaveCount(0);
    await page.getByRole("button", { name: "Sprawdź zapis" }).click();
    await giveUp.click();
    await expect(giveUp).toHaveCount(0);
    await expect(names).toHaveText(["Gaz", "Woda"]);
    await expect(page.getByRole("button", { name: "Dodaj opłatę" })).toBeEnabled();
    await expect(page.getByRole("link", { name: "Salda", exact: true })).toBeEnabled();
  });

  test("a new opłata that is given up stays in the popup", async ({ page }) => {
    await answer(page, []);
    await page.route(listAddress, (route) => route.request().method() === "POST" ? route.abort() : route.fallback());
    await page.route("**/api/saves/**", (route) => route.fulfill({ json: { applied: false } }));
    await page.goto("/?widok=oplaty");
    const add = page.getByRole("button", { name: "Dodaj opłatę" });
    const popup = page.getByRole("dialog", { name: "Dodaj opłatę" });
    await add.click();
    await popup.getByLabel("Nazwa", { exact: true }).fill("Woda");
    await popup.getByRole("textbox", { name: "Kwota w każdym miesiącu" }).fill("120");
    await popup.getByRole("button", { name: "Wpisz we wszystkich wybranych miesiącach" }).click();
    await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
    await page.getByRole("button", { name: "Porzuć zmianę" }).click();
    await add.click();
    await expect(popup.getByLabel("Nazwa", { exact: true })).toHaveValue("Woda");
    await expect(popup.getByRole("textbox", { name: "Styczeń" })).toHaveValue("120,00");
  });
});
