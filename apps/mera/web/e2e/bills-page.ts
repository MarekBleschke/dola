import { expect } from "@playwright/test";
import type { Page, TestInfo } from "@playwright/test";

// What the tests of Opłaty share.

// Makes a test's opłaty its own in the one list that every test and both projects share.
export function tag(testInfo: TestInfo) {
  return `${testInfo.project.name}-${crypto.randomUUID().slice(0, 6)}`;
}

export const rowOf = (page: Page, name: string) => page.getByRole("listitem").filter({ has: page.getByRole("button", { name: `Edytuj: ${name}`, exact: true }) });

// Tapping a row's name opens its popup.
export async function openPopup(page: Page, name: string) {
  await page.getByRole("button", { name: `Edytuj: ${name}`, exact: true }).click();
  return page.getByRole("dialog", { name: `Edytuj: ${name}`, exact: true });
}

// Deletes the opłaty of one test.
export async function clear(page: Page, tag: string) {
  const plan = await (await page.request.get("/api/bills")).json() as { bills: { id: string; name: string }[] };
  for (const { id, name } of plan.bills) {
    if (name.includes(tag)) expect((await page.request.delete(`/api/bills/${id}`)).ok()).toBe(true);
  }
}
