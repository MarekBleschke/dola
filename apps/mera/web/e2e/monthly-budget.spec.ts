import { expect, test } from "@playwright/test";
import { fieldOf, rowOf, valueOf } from "./budget-page";

test("records a PLN amount and keeps it through reload and month changes", { tag: "@desktop" }, async ({ page }, testInfo) => {
  const year = testInfo.project.name === "phone" ? "2032" : "2031";
  await page.goto("/");
  const trigger = page.getByRole("button", { name: /^Wybierz miesiąc,/ });
  const calendar = page.getByRole("dialog", { name: "Wybierz miesiąc" });
  const openMonth = async (name: string) => {
    await trigger.click();
    await calendar.getByRole("button", { name, exact: true }).click();
    await expect(calendar).toBeHidden();
  };
  await trigger.click();
  await calendar.getByRole("textbox", { name: "Rok" }).fill(year);
  await calendar.getByRole("button", { name: "Luty", exact: true }).click();
  await expect(calendar).toBeHidden();
  await expect(page).toHaveURL(new RegExp(`miesiac=${year}-02`));

  const row = rowOf(page, "Kwota miesięczna");
  const shown = valueOf(page, "Kwota miesięczna");
  const amount = fieldOf(page, "Kwota miesięczna");
  const saved = () => page.waitForResponse((response) =>
    response.url().endsWith("/budget/monthly-amount/recorded-amount") && response.ok());
  await expect(shown).toHaveText(/\s–$/);

  await shown.click();
  let write = saved();
  await amount.fill("0");
  await amount.press("Enter");
  await write;
  await expect(shown).toHaveText(/\s0,00 zł$/);
  write = saved();
  await shown.click();
  await amount.fill("-65,40");
  await amount.press("Enter");
  await write;

  await shown.click();
  await amount.fill("12,345");
  await amount.press("Enter");
  await expect(row.getByRole("alert")).toHaveText(/^Wpisz kwotę, np\. 1\s250,50\.$/);
  await expect(amount).toHaveAttribute("aria-invalid", "true");

  await page.reload();
  await expect(shown).toHaveText(/\s-65,40 zł$/);
  await trigger.click();
  await expect(calendar.getByRole("button", { name: "Luty", pressed: true })).toBeVisible();
  await calendar.getByRole("button", { name: "Następny rok" }).click();
  await expect(calendar.getByRole("textbox", { name: "Rok" })).toHaveValue(String(Number(year) + 1));
  await page.keyboard.press("Escape");
  await expect(calendar).toBeHidden();
  await expect(trigger).toBeFocused();
  await expect(page).toHaveURL(new RegExp(`miesiac=${year}-02`));
  await openMonth("Marzec");
  await expect(shown).toHaveText(/\s–$/);
  await openMonth("Luty");
  await expect(shown).toHaveText(/\s-65,40 zł$/);

  const updated = await page.request.put(`/api/months/${year}-02/budget/monthly-amount/recorded-amount`, {
    data: { recordedAmountGrosz: 1525 },
  });
  expect(updated.ok()).toBe(true);
  await openMonth("Luty");
  await expect(shown).toHaveText(/\s15,25 zł$/);

  await shown.click();
  write = saved();
  await amount.clear();
  await amount.press("Enter");
  await write;
  await page.reload();
  await expect(shown).toHaveText(/\s–$/);
});
