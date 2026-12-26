import { expect, test } from "@playwright/test";
import { clear, openPopup, rowOf, tag } from "./bills-page";
import { choose } from "./budget-page";

// Opłaty is one list that every test shares, so each looks only at the opłata it adds, and deletes it.
// January 2027 has five Saturdays, February four, and 1 September 2027 is a Wednesday.

test("adds a weekly opłata that pauses, and changes it to a monthly one and back", async ({ page }, testInfo) => {
  const name = `Lekcje ${tag(testInfo)}`;
  await page.goto("/?widok=oplaty&miesiac=2027-01");
  await page.getByRole("button", { name: "Dodaj opłatę" }).click();
  const form = page.getByRole("dialog", { name: "Dodaj opłatę" });
  await form.getByRole("textbox", { name: "Nazwa" }).fill(name);
  await expect(form.getByRole("combobox", { name: "Powtarzanie" })).toHaveText("W wybranych miesiącach");
  await expect(form.getByRole("combobox", { name: "Dzień tygodnia" })).toHaveCount(0);
  await choose(page, "Powtarzanie", "Co tydzień");
  // Neither the day nor the amounts of a monthly one.
  await expect(form.getByRole("combobox", { name: "Dzień miesiąca" })).toHaveCount(0);
  await expect(form.getByRole("textbox", { name: "Styczeń" })).toHaveCount(0);
  await choose(page, "Dzień tygodnia", "Sobota");
  await form.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(form.getByRole("textbox", { name: "Kwota tygodniowa" })).toHaveAccessibleDescription(/Wpisz nieujemną kwotę w PLN/);
  await form.getByRole("textbox", { name: "Kwota tygodniowa" }).fill("50");
  await form.getByRole("button", { name: "Wybierz miesiące płatności" }).click();
  for (const month of ["Lipiec", "Sierpień"]) await form.getByRole("checkbox", { name: month }).uncheck();
  await form.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(form).toBeHidden();

  const row = rowOf(page, name);
  await expect(row.getByText("50,00 zł co sobotę · 10 mies. w roku")).toBeVisible();
  await expect(row.getByText("250,00 zł", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: /^Następny miesiąc/ }).click();
  await expect(row.getByText("200,00 zł", { exact: true })).toBeVisible();

  // The popup shows how the month adds up, until the schedule is another one.
  let popup = await openPopup(page, name);
  await expect(popup.getByText("W tym miesiącu: 4 × 50,00 zł = 200,00 zł")).toBeVisible();
  await expect(popup.getByRole("button", { name: "Zapisz", exact: true })).toBeDisabled();
  await choose(page, "Dzień tygodnia", "Środa");
  await expect(popup.getByText(/^W tym miesiącu/)).toHaveCount(0);
  await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(popup).toBeHidden();

  // While it pauses, it waits for its first Wednesday.
  await page.goto("/?widok=oplaty&miesiac=2027-07");
  const later = page.getByRole("region", { name: "Nie w tym miesiącu", exact: true });
  await expect(later.getByRole("listitem").filter({ hasText: name }).getByText("następna: 1 września 2027 · 50,00 zł")).toBeVisible();

  // Its months stay chosen when it becomes monthly.
  popup = await openPopup(page, name);
  await choose(page, "Powtarzanie", "W wybranych miesiącach");
  await expect(popup.getByRole("textbox", { name: "Czerwiec" })).toBeVisible();
  await expect(popup.getByRole("textbox", { name: "Lipiec" })).toHaveCount(0);
  await popup.getByRole("textbox", { name: "Kwota w każdym miesiącu" }).fill("210");
  await popup.getByRole("button", { name: "Wpisz we wszystkich wybranych miesiącach" }).click();
  await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(row.getByText("10× w roku")).toBeVisible();
  await expect(row.getByText("następna: wrzesień 2027 · 210,00 zł")).toBeVisible();

  popup = await openPopup(page, name);
  await choose(page, "Powtarzanie", "Co tydzień");
  await popup.getByRole("textbox", { name: "Kwota tygodniowa" }).fill("60");
  await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(row.getByText("60,00 zł co poniedziałek · 10 mies. w roku")).toBeVisible();
  await clear(page, name);
});

test("keeps the payment day of a monthly opłata, and takes it away", async ({ page }, testInfo) => {
  const name = `Czynsz ${tag(testInfo)}`;
  await page.goto("/?widok=oplaty&miesiac=2027-01");
  await page.getByRole("button", { name: "Dodaj opłatę" }).click();
  const form = page.getByRole("dialog", { name: "Dodaj opłatę" });
  await form.getByRole("textbox", { name: "Nazwa" }).fill(name);
  const day = page.getByRole("dialog").getByRole("combobox", { name: "Dzień miesiąca" });
  await expect(day).toHaveText("— brak —");
  await choose(page, "Dzień miesiąca", "10");
  await expect(day).not.toHaveAccessibleDescription(/ostatni dzień/);
  await choose(page, "Dzień miesiąca", "31");
  await expect(day).toHaveAccessibleDescription("W krótszym miesiącu jest to jego ostatni dzień.");
  // Only in February.
  await form.getByRole("button", { name: "Wybierz miesiące płatności" }).click();
  for (const month of await form.getByRole("checkbox").all()) await month.uncheck();
  await form.getByRole("checkbox", { name: "Luty" }).check();
  await form.getByRole("textbox", { name: "Luty" }).fill("360");
  await form.getByRole("button", { name: "Dodaj", exact: true }).click();
  const row = rowOf(page, name);
  await expect(row.getByText("1× w roku, 31. dnia")).toBeVisible();
  await expect(row.getByText("następna: 28 lutego 2027 · 360,00 zł")).toBeVisible();

  const popup = await openPopup(page, name);
  await expect(day).toHaveText("31");
  await choose(page, "Dzień miesiąca", "— brak —");
  await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(row.getByText("1× w roku", { exact: true })).toBeVisible();
  await expect(row.getByText("następna: luty 2027 · 360,00 zł")).toBeVisible();
  await clear(page, name);
});
