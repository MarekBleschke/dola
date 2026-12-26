import { expect, test } from "@playwright/test";
import { choose, nameOf, openMonth, retire, rowOf } from "./budget-page";

// January of both years has five Saturdays, and February four. No other spec uses these years,
// and the entry is retired from March at the end.
const run = Math.random().toString(36).slice(2, 7);

test("plans a weekly fixed entry as its rate on every payday of the month", async ({ page }, info) => {
  const year = info.project.name === "phone" ? "2094" : "2093";
  const name = `Kieszonkowe ${year} ${run}`;
  await page.goto(`/?miesiac=${year}-01`);

  await page.getByRole("button", { name: "Nowa pozycja", exact: true }).click();
  const form = page.getByRole("dialog", { name: "Nowa pozycja budżetowa" });
  await form.getByLabel("Nazwa pozycji").fill(name);
  await expect(form.getByRole("combobox", { name: "Dzień tygodnia" })).toHaveCount(0);
  await form.getByRole("textbox", { name: "Domyślna kwota" }).fill("200");
  await choose(page, "Powtarzanie", "Co tydzień");
  await expect(form.getByRole("combobox", { name: "Dzień tygodnia" })).toHaveText("Poniedziałek");
  await choose(page, "Dzień tygodnia", "Sobota");
  // A monthly amount is no weekly rate.
  await expect(form.getByRole("textbox", { name: "Kwota tygodniowa" })).toHaveValue("");
  await form.getByRole("textbox", { name: "Kwota tygodniowa" }).fill("50");
  await form.getByRole("button", { name: "Dodaj", exact: true }).click();

  const row = rowOf(page, name);
  await expect(row).toContainText("Stała · 50,00 zł co sobotę");
  await expect(row).toContainText("plan 250,00 zł");

  await openMonth(page, "Luty");
  await expect(row).toContainText("plan 200,00 zł");
  await nameOf(page, name).click();
  const settings = page.getByRole("dialog", { name: `Edytuj: ${name}` });
  await expect(settings.getByRole("combobox", { name: "Powtarzanie" })).toHaveText("Co tydzień");
  await expect(settings.getByRole("combobox", { name: "Dzień tygodnia" })).toHaveText("Sobota");
  await expect(settings.getByRole("textbox", { name: "Kwota tygodniowa" })).toHaveValue("50,00");
  await expect(settings.getByText("W tym miesiącu: 4 × 50,00 zł = 200,00 zł")).toBeVisible();
  const override = settings.getByRole("textbox", { name: "Plan tylko w tym miesiącu" });
  await expect(override).toHaveAccessibleDescription(/Puste pole przywraca kwotę domyślną: 200,00\s+zł\./);
  await override.fill("230");
  await settings.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(settings).toBeHidden();
  await expect(row).toContainText("plan 230,00 zł");

  await openMonth(page, "Marzec");
  await expect(row).toContainText("plan 200,00 zł");
  await nameOf(page, name).click();
  await choose(page, "Powtarzanie", "Miesięcznie");
  await expect(settings.getByRole("combobox", { name: "Dzień tygodnia" })).toHaveCount(0);
  await expect(settings.getByRole("textbox", { name: "Domyślna kwota" })).toHaveValue("");
  await settings.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(settings.getByRole("textbox", { name: "Domyślna kwota" })).toHaveAccessibleDescription(/Wpisz kwotę w PLN/);
  await settings.getByRole("textbox", { name: "Domyślna kwota" }).fill("220");
  await settings.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(row).toContainText("plan 220,00 zł");
  await expect(row).not.toContainText("co sobotę");

  await openMonth(page, "Styczeń");
  await expect(row).toContainText("plan 250,00 zł");
  await openMonth(page, "Marzec");
  await retire(page, name);
  await expect(row).toHaveCount(0);
});
