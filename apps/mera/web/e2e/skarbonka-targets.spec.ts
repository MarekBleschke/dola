import { expect, test } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";
import { choose, nameOf, rowOf, settled } from "./budget-page";

const amount = "Kwota docelowa (opcjonalnie)";
const note = "Notatka (opcjonalnie)";
const monthField = (popup: Locator) => popup.getByRole("button", { name: /^Miesiąc docelowy \(opcjonalnie\) / });

async function pickMonth(page: Page, popup: Locator, year: string, month: string) {
  await monthField(popup).click();
  const picker = page.getByRole("dialog", { name: "Wybierz miesiąc" });
  await picker.getByRole("textbox", { name: "Rok" }).fill(year);
  await picker.getByRole("button", { name: month, exact: true }).click();
}

test("a skarbonka is added with a target, which shows in its row and is changed and cleared part by part", async ({ page }, testInfo) => {
  const run = `${testInfo.project.name}-${crypto.randomUUID().slice(0, 8)}`;
  const [name, bank] = [`Dach ${run}`, `Konto ${run}`];
  const put = async (path: string, data: object) => expect((await page.request.put(path, { data })).ok()).toBe(true);
  await put(`/api/snapshot-items/${run}`, { name: bank, kind: "account", activeFrom: "2091-03" });

  await page.goto("/?miesiac=2091-03&widok=salda");
  await page.getByRole("button", { name: "Nowa pozycja", exact: true }).click();
  const adding = page.getByRole("dialog", { name: "Nowa pozycja zestawienia" });
  // Only a skarbonka is saved for something.
  await expect(adding.getByLabel("Nazwa konta")).toBeVisible();
  await expect(adding.getByRole("textbox", { name: amount })).toHaveCount(0);
  await expect(adding.getByLabel(note)).toHaveCount(0);
  await choose(page, "Rodzaj pozycji", "Skarbonka");
  await adding.getByLabel("Nazwa pozycji").fill(name);
  await adding.getByRole("checkbox", { name: bank }).check();
  await expect(adding.getByRole("textbox", { name: amount })).toHaveAccessibleDescription(/obowiązują we wszystkich miesiącach/);
  await adding.getByRole("textbox", { name: amount }).fill("0");
  await adding.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(adding.getByRole("textbox", { name: amount })).toHaveAccessibleDescription(/Wpisz kwotę większą od zera/);
  await adding.getByRole("textbox", { name: amount }).fill("6000");
  await pickMonth(page, adding, "2027", "Maj");
  await adding.getByLabel(note).fill("Blacha na rąbek");
  await adding.getByRole("button", { name: "Dodaj", exact: true }).click();
  const row = rowOf(page, name);
  await expect(row).toContainText(`${bank} · cel 6 000 zł · do 2027-05`);
  await expect(row).toContainText("Blacha na rąbek");

  // The same in every month.
  await settled(page);
  await page.goto("/?miesiac=2091-04&widok=salda");
  await expect(row).toContainText(`${bank} · cel 6 000 zł · do 2027-05`);

  const editing = page.getByRole("dialog", { name: `Edytuj: ${name}` });
  const save = async () => {
    await editing.getByRole("button", { name: "Zapisz", exact: true }).click();
    await expect(editing).toBeHidden();
    await settled(page);
  };
  await nameOf(page, name).click();
  await expect(editing.getByRole("textbox", { name: amount })).toHaveValue(/^6\s000(,00)?$/);
  await expect(monthField(editing)).toHaveText("Maj 2027");
  await expect(editing.getByLabel(note)).toHaveValue("Blacha na rąbek");
  await expect(editing.getByRole("button", { name: "Zapisz", exact: true })).toBeDisabled();
  await editing.getByRole("textbox", { name: amount }).fill("");
  await save();
  await expect(row).toContainText(`${bank} · do 2027-05`);
  await expect(row).not.toContainText("cel");

  await nameOf(page, name).click();
  await editing.getByRole("textbox", { name: amount }).fill("7500,50");
  await editing.getByRole("button", { name: "Wyczyść miesiąc docelowy" }).click();
  await expect(monthField(editing)).toBeFocused();
  await expect(monthField(editing)).toHaveText("Wybierz miesiąc");
  await save();
  await expect(row).toContainText(`${bank} · cel 7 500,50 zł`);
  await expect(row).not.toContainText("2027-05");

  await nameOf(page, name).click();
  await editing.getByRole("textbox", { name: amount }).fill("");
  await editing.getByLabel(note).fill("");
  await save();
  await expect(row).toContainText(bank);
  await expect(row).not.toContainText("cel");
  await expect(row).not.toContainText("Blacha");

  // An account has none of these fields.
  await nameOf(page, bank).click();
  const account = page.getByRole("dialog", { name: `Edytuj: ${bank}` });
  await expect(account.getByLabel("Nazwa pozycji")).toBeVisible();
  await expect(account.getByRole("textbox", { name: amount })).toHaveCount(0);
  await expect(monthField(account)).toHaveCount(0);
  await expect(account.getByLabel(note)).toHaveCount(0);
  await account.getByRole("button", { name: "Anuluj" }).click();

  // Nothing of this is left in later months.
  const { entries } = await (await page.request.get("/api/months/2091-04/snapshot")).json() as { entries: { item: { id: string; name: string } }[] };
  const id = entries.find(({ item }) => item.name === name)?.item.id;
  await put(`/api/snapshot-items/${id}/retirement`, { retiredFrom: "2091-05" });
  await put(`/api/snapshot-items/${run}/retirement`, { retiredFrom: "2091-05" });
});

test("the target month is picked over the form, and the focus returns to its field", { tag: "@desktop" }, async ({ page }) => {
  await page.goto("/?miesiac=2091-03&widok=salda");
  await page.getByRole("button", { name: "Nowa pozycja", exact: true }).click();
  const form = page.getByRole("dialog", { name: "Nowa pozycja zestawienia" });
  await choose(page, "Rodzaj pozycji", "Skarbonka");
  const trigger = monthField(form);
  await expect(trigger).toHaveText("Wybierz miesiąc");
  await expect(form.getByRole("textbox", { name: /^Miesiąc docelowy/ })).toHaveCount(0);
  const width = (field: Locator) => field.evaluate((element) => element.getBoundingClientRect().width);
  expect(Math.abs(await width(trigger) - await width(form.getByLabel("Nazwa pozycji")))).toBeLessThan(1);
  await trigger.click();
  const picker = page.getByRole("dialog", { name: "Wybierz miesiąc" });
  const year = new Date().getFullYear();
  await expect(picker.getByRole("textbox", { name: "Rok" })).toHaveValue(String(year));
  await picker.getByRole("button", { name: "Następny rok" }).click();
  await expect(picker.getByRole("textbox", { name: "Rok" })).toHaveValue(String(year + 1));
  await page.keyboard.press("Escape");
  await expect(picker).toBeHidden();
  await expect(trigger).toBeFocused();
  await expect(trigger).toHaveText("Wybierz miesiąc");
  await trigger.click();
  await picker.getByRole("button", { name: "Następny rok" }).click();
  await picker.getByRole("button", { name: "Listopad", exact: true }).click();
  await expect(trigger).toHaveText(`Listopad ${year + 1}`);
  await expect(picker).toBeHidden();
  await expect(form).toBeVisible();
  await expect(trigger).toBeFocused();
});

test.describe("with only its own skarbonka on the screen", () => {
  test.use({ serviceWorkers: "block" });

  test("a skarbonka's suggested contribution follows the balance it starts from and the month", async ({ page }, testInfo) => {
    const run = `${testInfo.project.name}-${crypto.randomUUID().slice(0, 8)}`;
    const name = `Kuchnia ${run}`;
    const put = async (path: string, data: object) => expect((await page.request.put(path, { data })).ok()).toBe(true);
    await put(`/api/snapshot-items/${run}`, { name, kind: "fund", activeFrom: "2093-12", balanceGrosz: 300000, targetGrosz: 600000, targetMonth: "2094-05" });
    // The section's total adds up every skarbonka, those of other tests and runs included.
    await page.route("**/api/months/*/snapshot", async (route) => {
      const response = await route.fetch();
      const snapshot = await response.json() as { entries: { item: { id: string } }[] };
      await route.fulfill({ response, json: { ...snapshot, entries: snapshot.entries.filter(({ item }) => item.id === run) } });
    });
    await page.goto("/?miesiac=2093-12&widok=salda");
    const row = rowOf(page, name);
    await expect(row).toContainText("cel 6 000 zł · do 2094-05");

    const popup = page.getByRole("dialog", { name: `Saldo: ${name}` });
    const form = page.getByRole("dialog", { name: `Nowa transakcja: ${name}` });
    const add = async (amount: string) => {
      await row.getByRole("button", { name: `Saldo: ${name}` }).click();
      await popup.getByRole("button", { name: "Dodaj transakcję" }).click();
      await form.getByRole("textbox", { name: "Kwota", exact: true }).fill(amount);
      await form.getByRole("button", { name: "Zapisz", exact: true }).click();
      await expect(form).toBeHidden();
      await popup.getByRole("button", { name: "Zamknij" }).last().click();
      await settled(page);
    };
    // 3 000 zł over December–May.
    await expect(row).toContainText("+500 zł/mies.");
    await expect(page.getByRole("region", { name: "Skarbonki" })).toContainText("Sugerowane wpłaty: 500 zł");
    // The same all month, whatever is put in.
    await add("600");
    await expect(row.getByRole("button", { name: `Saldo: ${name}` })).toHaveText(/3\s600,00 zł$/);
    await expect(row).toContainText("+500 zł/mies.");

    await page.goto("/?miesiac=2094-06&widok=salda");
    await expect(row).toContainText("do 2094-05 · Po terminie");
    await expect(row).toContainText("+2 400 zł/mies.");
    await add("2400");
    await expect(row).toContainText("Cel osiągnięty");
    await expect(row).not.toContainText(/Po terminie|mies\./);

  });
});
