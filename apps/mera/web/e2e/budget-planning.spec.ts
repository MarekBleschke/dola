import { expect, test } from "@playwright/test";
import type { Budget } from "../src/budget/api";
import { addEntry, choose, nameOf, openMonth, record, retire, rowOf, settled, valueOf } from "./budget-page";

test.describe(() => {
  // The app's service worker claims the page soon after it loads, and requests it
  // controls can no longer be routed, so this test runs without it.
  test.use({ serviceWorkers: "block" });

  test("sets up a budget and fills blank amounts from the plan without changing history", async ({ page }, testInfo) => {
    const year = testInfo.project.name === "phone" ? "2042" : "2041";
    const run = crypto.randomUUID().slice(0, 6);
    const rentName = `Czynsz ${year} ${run}`;
    const waterName = `Woda ${year} ${run}`;
    // Filling from the plan covers the whole month, which also holds what other tests plan in
    // it, so the budget read here keeps only this test's entries.
    await page.route("**/api/months/*/budget", async (route) => {
      const response = await route.fetch();
      const budget = await response.json() as Budget;
      await route.fulfill({ response, json: { ...budget, entries: budget.entries.filter(({ name }) => name.endsWith(run)) } });
    });
    await page.goto(`/?miesiac=${year}-01`);
    await addEntry(page, { name: rentName, amount: "1000" });
    await addEntry(page, { name: waterName, kind: "Zmienna" });
    const rent = rowOf(page, rentName);
    const edit = nameOf(page, rentName);
    const settings = page.getByRole("dialog", { name: `Edytuj: ${rentName}` });
    const save = settings.getByRole("button", { name: "Zapisz", exact: true });
    await edit.click();
    await expect(settings.getByText(/^Puste pole przywraca kwotę domyślną: 1\s000,00\s+zł\.$/)).toBeVisible();
    await expect(save).toBeDisabled();
    await settings.getByRole("textbox", { name: "Plan tylko w tym miesiącu" }).fill("1150");
    await save.click();
    await expect(settings).toBeHidden();
    await expect(rent).toContainText(/plan 1\s?150,00 zł/);
    await record(page, rentName, "1150");
    await expect(rent).not.toContainText("plan ");
    await record(page, rentName, "1200");
    await expect(rent).toContainText(/plan 1\s?150,00 zł/);
    await expect(valueOf(page, rentName)).toHaveText(/\s1\s?200,00 zł$/);
    await expect(valueOf(page, waterName)).toHaveText(/\s–$/);
    await record(page, waterName, "0");
    await expect(valueOf(page, waterName)).toHaveText(/\s0,00 zł$/);

    await openMonth(page, "Luty");
    await expect(rent).toContainText(/plan 1\s?000,00 zł/);
    await edit.click();
    await expect(settings.getByText("Rodzaj kwoty, powtarzanie i kwota domyślna obowiązują od tego miesiąca.")).toBeVisible();
    await settings.getByRole("textbox", { name: "Domyślna kwota" }).fill("1250");
    await save.click();
    await expect(rent).toContainText(/plan 1\s?250,00 zł/);
    const fill = page.getByRole("button", { name: "Uzupełnij według planu" });
    await fill.click();
    const suggestions = page.getByRole("dialog", { name: "Uzupełnij według planu" });
    await expect(suggestions.getByText("Kwoty planowane.", { exact: false })).toBeVisible();
    const suggested = suggestions.getByRole("button", { name: `Kwota: ${rentName}` });
    await expect(suggested).toHaveText(/\s1\s250,00 zł$/);
    // Only rent: water has no plan.
    await expect(suggestions.getByRole("checkbox")).toHaveCount(1);
    await suggested.click();
    await suggestions.getByRole("textbox", { name: `Kwota: ${rentName}` }).fill("1215");
    await suggestions.getByRole("button", { name: "Zatwierdź wybrane sugestie" }).click();
    await expect(suggestions).toBeHidden();
    await expect(page.getByText("Zapisano zatwierdzone kwoty.")).toBeVisible();
    await expect(valueOf(page, rentName)).toHaveText(/\s1\s?215,00 zł$/);
    await expect(valueOf(page, waterName)).toHaveText(/\s–$/);
    await page.reload();
    await expect(valueOf(page, rentName)).toHaveText(/\s1\s?215,00 zł$/);
    await fill.click();
    await expect(page.getByText("Brak pustych pozycji z kwotą planowaną.")).toBeVisible();
    await expect(suggestions).toBeHidden();

    await openMonth(page, "Marzec");
    await fill.click();
    await expect(suggested).toHaveText(/\s1\s250,00 zł$/);
    await suggestions.getByRole("button", { name: "Zamknij" }).click();
    await expect(suggestions).toBeHidden();
    await fill.click();
    await suggestions.getByRole("checkbox", { name: rentName }).uncheck();
    await suggestions.getByRole("button", { name: "Anuluj" }).click();
    await expect(suggestions).toBeHidden();
    await expect(valueOf(page, rentName)).toHaveText(/\s–$/);
    await expect(valueOf(page, waterName)).toHaveText(/\s–$/);
    await edit.click();
    await choose(page, "Kwota", "Zmienna");
    await expect(settings.getByRole("textbox", { name: "Plan tylko w tym miesiącu" })).toHaveCount(0);
    await save.click();
    await expect(rent).not.toContainText("plan ");
    await expect(valueOf(page, rentName)).toHaveText(/\s–$/);
    await openMonth(page, "Styczeń");
    await expect(rent).toContainText(/plan 1\s?150,00 zł/);
    await expect(valueOf(page, rentName)).toHaveText(/\s1\s?200,00 zł$/);
    await openMonth(page, "Luty");
    await expect(rent).toContainText(/plan 1\s?250,00 zł/);

    // Later months of other runs, and of the other project, don't get these entries.
    await openMonth(page, "Marzec");
    for (const name of [rentName, waterName]) {
      await retire(page, name);
      await expect(rowOf(page, name)).toHaveCount(0);
    }
    await settled(page);
  });
});
