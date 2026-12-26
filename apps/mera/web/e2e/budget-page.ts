import { expect } from "@playwright/test";
import type { Page } from "@playwright/test";
import type { Budget } from "../src/budget/api";

// Finding and using what is on Budżet.

export const section = (page: Page, title: string) => page.getByRole("region", { name: title, exact: true });
export const nameOf = (page: Page, name: string) => page.getByRole("button", { name: `Edytuj: ${name}`, exact: true });
// A row of an open month.
export const rowOf = (page: Page, name: string) => page.getByRole("listitem").filter({ has: nameOf(page, name) });
// A recorded amount as text, and as the field it opens.
export const valueOf = (page: Page, name: string) => page.getByRole("button", { name: `Kwota wykonania: ${name}` });
export const fieldOf = (page: Page, name: string) => page.getByRole("textbox", { name: `Kwota wykonania: ${name}`, exact: true });

// What Mera holds for the entry that every new database has.
export async function recordedAmount(page: Page, month: string) {
  const { entries } = await (await page.request.get(`/api/months/${month}/budget`)).json() as Budget;
  const entry = entries.find(({ id }) => id === "monthly-amount");
  if (!entry) throw new Error(`No monthly-amount in ${month}`);
  return entry.recordedAmountGrosz;
}

export async function type(page: Page, name: string, text: string) {
  await valueOf(page, name).click();
  await fieldOf(page, name).fill(text);
}

// Saves an amount, and waits until Mera has it and the screen has read it back.
export async function record(page: Page, name: string, text: string) {
  await type(page, name, text);
  const read = page.waitForResponse((response) => response.request().method() === "GET" && response.url().endsWith("/budget") && response.ok());
  await page.keyboard.press("Enter");
  await read;
  await settled(page);
}

// Every change is saved, as only then the menu bar works.
export const settled = (page: Page) => expect(page.getByRole("link", { name: "Salda", exact: true })).not.toHaveAttribute("aria-disabled");

export async function choose(page: Page, label: string, option: string) {
  await page.getByRole("dialog").getByRole("combobox", { name: label }).click();
  await page.getByRole("option", { name: option, exact: true }).click();
}

export async function openMonth(page: Page, month: string) {
  await page.getByRole("button", { name: /^Wybierz miesiąc,/ }).click();
  await page.getByRole("dialog", { name: "Wybierz miesiąc" }).getByRole("button", { name: month, exact: true }).click();
}

export async function addEntry(page: Page, { name, kind, amount }: { name: string; kind?: string; amount?: string }) {
  await page.getByRole("button", { name: "Nowa pozycja", exact: true }).click();
  const popup = page.getByRole("dialog", { name: "Nowa pozycja budżetowa" });
  await popup.getByLabel("Nazwa pozycji").fill(name);
  if (kind) await choose(page, "Kwota", kind);
  if (amount) await popup.getByRole("textbox", { name: "Domyślna kwota" }).fill(amount);
  await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(rowOf(page, name)).toBeVisible();
}

export async function retire(page: Page, name: string) {
  await nameOf(page, name).click();
  await page.getByRole("button", { name: "Usuń", exact: true }).click();
  await page.getByRole("button", { name: `Tak, usuń: ${name}` }).click();
}
