import { expect, test } from "@playwright/test";
import type { APIRequestContext, TestInfo } from "@playwright/test";
import type { Budget } from "../src/budget/api";
import { choose, fieldOf, nameOf, retire, rowOf, section, settled, valueOf } from "./budget-page";

// Each test uses its own month per project and names its entries uniquely for this run, as the
// database keeps data between runs. Entries created through the API exist only in that month
// (retired from the next one) and the tests look only at their own entries. A new entry shows
// in every later month for a moment, so these months come after the other specs' months
// whose figures span the whole month.
const run = Math.random().toString(36).slice(2, 7);
const pick = (info: TestInfo, desktop: string, phone: string) => info.project.name === "phone" ? phone : desktop;

function following(month: string) {
  const [year, number] = month.split("-").map(Number) as [number, number];
  return number === 12 ? `${year + 1}-01` : `${year}-${String(number + 1).padStart(2, "0")}`;
}

type Entry = {
  name: string;
  direction?: "income" | "expense";
  kind: "fixed" | "variable";
  defaultAmountGrosz?: number;
  recordedAmountGrosz?: number;
};

async function createEntry(request: APIRequestContext, month: string, id: string, entry: Entry, onlyThisMonth = true) {
  const { recordedAmountGrosz, defaultAmountGrosz = null, ...rule } = entry;
  expect((await request.put(`/api/months/${month}/budget/${id}`, {
    data: { direction: "expense", ...rule, defaultAmountGrosz },
  })).ok()).toBe(true);
  if (recordedAmountGrosz !== undefined) {
    expect((await request.put(`/api/months/${month}/budget/${id}/recorded-amount`, {
      data: { recordedAmountGrosz },
    })).ok()).toBe(true);
  }
  if (onlyThisMonth) expect((await request.delete(`/api/months/${following(month)}/budget/${id}`)).ok()).toBe(true);
}

test("shows recorded amounts as text in their sections", async ({ page, request }, info) => {
  const month = pick(info, "2070-01", "2070-02");
  const rent = `Czynsz widok ${month} ${run}`;
  const food = `Jedzenie widok ${month} ${run}`;
  await createEntry(request, month, `view-rent-${month}-${run}`, {
    name: rent, kind: "fixed", defaultAmountGrosz: 1_200_000, recordedAmountGrosz: 1_234_567,
  });
  await createEntry(request, month, `view-food-${month}-${run}`, { name: food, kind: "variable" });

  await page.goto(`/?miesiac=${month}`);
  const expenses = section(page, "Wydatki");
  await expect(expenses.getByRole("listitem").filter({ has: nameOf(page, rent) })).toContainText(/plan 12\s000,00 zł/);
  await expect(valueOf(page, rent)).toHaveText(/\s12\s345,67 zł$/);
  const foodRow = expenses.getByRole("listitem").filter({ has: nameOf(page, food) });
  await expect(foodRow.getByRole("button", { name: `Kwota wykonania: ${food}` })).toHaveText(/\s–$/);
  await expect(foodRow.getByText("Zmienna", { exact: true })).toBeVisible();
  await expect(fieldOf(page, rent)).toHaveCount(0);
  // The name opens the popup that edits and deletes, so a row has no buttons for that.
  await expect(foodRow.getByRole("button")).toHaveCount(3);
});

test("names the item that a contribution went to, in an open and a finished month", async ({ page, request }, info) => {
  const month = pick(info, "2072-03", "2072-04");
  const id = `linked-${month}-${run}`;
  const name = `Odkładanie ${month} ${run}`;
  const first = `Rower ${month} ${run}`;
  const second = `Remont łazienki i kuchni z wymianą wszystkich mebli ${month} ${run}`;
  const put = async (path: string, data: object) => expect((await request.put(path, { data })).ok()).toBe(true);
  for (const [item, itemName] of [["first", first], ["second", second]]) {
    await put(`/api/snapshot-items/${item}-${id}`, { name: itemName, kind: "fund", activeFrom: month });
  }
  await createEntry(request, month, id, { name, kind: "variable" });

  await page.goto(`/?miesiac=${month}`);
  await expect(section(page, "Wydatki").getByRole("listitem").filter({ has: nameOf(page, name) })).toBeVisible();
  await put(`/api/months/${month}/budget/${id}/destination`, { destinationId: `first-${id}` });
  await put(`/api/months/${month}/budget/${id}/recorded-amount`, { recordedAmountGrosz: 0 });
  await page.reload();
  const row = section(page, "Wpłaty na salda").getByRole("listitem").filter({ has: nameOf(page, name) });
  await expect(row).toContainText(`Zmienna · ${first}`);
  await put(`/api/months/${month}/budget/${id}/destination`, { destinationId: `second-${id}` });
  await page.reload();
  await expect(row).toContainText(`Zmienna · ${second}`);
  // The long name is cut to one line, beside its icon.
  const mark = row.getByText(second);
  expect(await mark.evaluate((text) => text.getClientRects().length)).toBe(1);
  expect((await mark.boundingBox())?.height).toBeLessThan(24);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);

  // Finishing a real month would keep other tests from changing the months before it.
  await page.route(`**/api/months/${month}/status`, (route) => route.request().method() === "GET"
    ? route.fulfill({ json: { month, status: "finished" } })
    : route.continue());
  await page.reload();
  await expect(page.getByRole("button", { name: "Otwórz miesiąc ponownie" })).toBeVisible();
  await expect(section(page, "Wpłaty na salda").getByRole("listitem").filter({ hasText: name })).toContainText(`Zmienna · ${second}`);

  for (const item of ["first", "second"]) await put(`/api/snapshot-items/${item}-${id}/retirement`, { retiredFrom: following(month) });
});

test("edits a value in place, saves it on Enter and shows it regrouped", { tag: "@desktop" }, async ({ page, request }, info) => {
  const month = pick(info, "2070-03", "2070-04");
  const name = `Paliwo edycja ${month} ${run}`;
  const id = `edit-fuel-${month}-${run}`;
  await createEntry(request, month, id, { name, kind: "variable" });

  await page.goto(`/?miesiac=${month}`);
  const shown = valueOf(page, name);
  const input = fieldOf(page, name);
  await shown.click();
  await expect(input).toBeFocused();
  await input.fill("1234,5");
  await input.press("Enter");
  await expect(input).toHaveCount(0);
  await expect(shown).toBeFocused();
  await expect(shown).toHaveText(/\s1\s234,50 zł$/);
  await settled(page);
  await expect(section(page, "Wydatki")).toContainText(/1\s234,50\s+zł/);

  await page.reload();
  await expect(shown).toHaveText(/\s1\s234,50 zł$/);
  // Escape undoes the edit.
  await shown.click();
  await input.fill("5");
  await page.keyboard.press("Escape");
  await expect(shown).toHaveText(/\s1\s234,50 zł$/);
  await shown.click();
  await input.clear();
  await page.keyboard.press("Enter");
  await expect(shown).toHaveText(/\s–$/);
  await settled(page);
  await page.reload();
  await expect(shown).toHaveText(/\s–$/);
});

test("keeps an invalid draft open with the error and saves nothing", async ({ page, request }, info) => {
  const month = pick(info, "2070-05", "2070-06");
  const name = `Prąd błąd ${month} ${run}`;
  const id = `invalid-power-${month}-${run}`;
  await createEntry(request, month, id, { name, kind: "variable", recordedAmountGrosz: 6540 });
  let writes = 0;
  await page.route(`**/budget/${id}/recorded-amount`, (route) => {
    writes++;
    return route.continue();
  });

  await page.goto(`/?miesiac=${month}`);
  const row = rowOf(page, name);
  const shown = valueOf(page, name);
  const input = fieldOf(page, name);
  await expect(shown).toHaveText(/\s65,40 zł$/);
  await shown.click();
  await input.fill("12,345");
  await input.press("Enter");
  await expect(input).toBeVisible();
  await expect(input).toHaveAttribute("aria-invalid", "true");
  await expect(row.getByRole("alert")).toHaveText(/^Wpisz kwotę, np\. 1\s250,50\.$/);
  expect(writes).toBe(0);

  await input.fill("65,4");
  await input.press("Enter");
  await expect(shown).toHaveText(/\s65,40 zł$/);
  await expect(row.getByRole("alert")).toHaveCount(0);
  expect(writes).toBe(0);
});

test("retires an entry after asking in its popup", async ({ page, request }, info) => {
  const month = pick(info, "2070-07", "2070-08");
  const name = `Siłownia usuwanie ${month} ${run}`;
  await createEntry(request, month, `retire-gym-${month}-${run}`, { name, kind: "fixed", defaultAmountGrosz: 9900 }, false);

  await page.goto(`/?miesiac=${month}`);
  await nameOf(page, name).click();
  const popup = page.getByRole("dialog", { name: `Edytuj: ${name}` });
  await popup.getByRole("button", { name: "Usuń", exact: true }).click();
  await expect(popup.getByText("Usunąć od tego miesiąca?")).toBeVisible();
  await popup.getByRole("button", { name: `Nie usuwaj: ${name}` }).click();
  await expect(popup.getByText("Usunąć od tego miesiąca?")).toHaveCount(0);
  await popup.getByRole("button", { name: "Anuluj" }).click();
  await retire(page, name);
  await expect(rowOf(page, name)).toHaveCount(0);
  await settled(page);
  await page.reload();
  await expect(section(page, "Wydatki")).toBeVisible();
  await expect(rowOf(page, name)).toHaveCount(0);
});

test("adds an entry from the dialog into its section", async ({ page }, info) => {
  const month = pick(info, "2070-09", "2070-10");
  const name = `Premia dodawanie ${month} ${run}`;
  await page.goto(`/?miesiac=${month}`);
  const add = page.getByRole("button", { name: "Nowa pozycja", exact: true });
  const dialog = page.getByRole("dialog", { name: "Nowa pozycja budżetowa" });

  // Closing it keeps what was typed, and a tap outside doesn't close it.
  await add.click();
  await dialog.getByLabel("Nazwa pozycji").fill(name);
  await page.mouse.click(5, 5);
  await expect(dialog).toBeVisible();
  await dialog.getByRole("button", { name: "Zamknij" }).click();
  await expect(dialog).toBeHidden();
  await add.click();
  await expect(dialog.getByLabel("Nazwa pozycji")).toHaveValue(name);
  await dialog.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(dialog.getByRole("textbox", { name: "Domyślna kwota" })).toHaveAccessibleDescription(/Wpisz kwotę w PLN/);
  await choose(page, "Typ", "Wpływ");
  await dialog.getByRole("combobox", { name: "Kwota" }).click();
  await expect(page.getByRole("option")).toHaveText(["Stała", "Zmienna"]);
  await page.getByRole("option", { name: "Stała" }).click();
  await dialog.getByRole("textbox", { name: "Domyślna kwota" }).fill("2500");
  await dialog.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(dialog).toBeHidden();
  const row = section(page, "Wpływy").getByRole("listitem").filter({ has: nameOf(page, name) });
  await expect(row).toContainText(/plan 2\s500,00 zł/);
  await expect(row.getByText("Stała", { exact: true })).toBeVisible();
  await expect(valueOf(page, name)).toHaveText(/\s–$/);
  // The next one starts blank.
  await add.click();
  await expect(dialog.getByLabel("Nazwa pozycji")).toHaveValue("");
  await dialog.getByRole("button", { name: "Anuluj" }).click();

  await retire(page, name);
  await expect(row).toHaveCount(0);
});

test("sums what remains and says which amounts are missing", async ({ page, request }, info) => {
  // The figure covers the whole month, which also holds entries other tests leave active, so
  // the budget read here keeps only this test's entries. No test uses a later month.
  const month = pick(info, "9997-05", "9997-06");
  const ids = [`sum-salary-${run}`, `sum-rent-${run}`, `sum-food-${run}`];
  await page.route(`**/api/months/${month}/budget`, async (route) => {
    const response = await route.fetch();
    const budget = await response.json() as Budget;
    await route.fulfill({ response, json: { ...budget,
      entries: budget.entries.filter(({ id }) => ids.includes(id)) } });
  });
  await createEntry(request, month, `sum-salary-${run}`, {
    name: `Pensja suma ${run}`, direction: "income", kind: "fixed", defaultAmountGrosz: 500_000, recordedAmountGrosz: 500_000,
  }, false);
  await createEntry(request, month, `sum-rent-${run}`, {
    name: `Czynsz suma ${run}`, kind: "fixed", defaultAmountGrosz: 120_000, recordedAmountGrosz: 125_050,
  }, false);
  const food = `Jedzenie suma ${run}`;
  await createEntry(request, month, `sum-food-${run}`, { name: food, kind: "variable" }, false);

  await page.goto(`/?miesiac=${month}`);
  const summary = page.getByRole("region", { name: /^Budżet · (Maj|Czerwiec) 9997 · pozostaje$/ });
  await expect(summary.getByText(/^3\s749,50\s+zł$/)).toBeVisible();
  await expect(summary.getByText("Brakuje: 1 kwoty")).toBeVisible();
  await expect(section(page, "Wydatki")).toContainText(/^Wydatkiplan 1\s200,00\s+zł\s*1\s250,50\s+zł/);

  await valueOf(page, food).click();
  await fieldOf(page, food).fill("4000");
  await page.keyboard.press("Enter");
  const overspent = summary.getByText(/^-250,50\s+zł$/);
  // In red.
  const red = await page.evaluate(() => {
    const probe = document.body.appendChild(document.createElement("i"));
    probe.style.color = "var(--color-ui-danger)";
    return getComputedStyle(probe).color;
  });
  await expect(overspent).toHaveCSS("color", red);
  await expect(summary.getByText("Kompletne", { exact: true })).toBeVisible();
  await settled(page);
  for (const id of ids) expect((await request.delete(`/api/months/${month}/budget/${id}`)).ok()).toBe(true);
});

test("a finished month shows values as text without editing controls", async ({ page, request }, info) => {
  const month = pick(info, "2070-11", "2070-12");
  const name = `Internet zamknięty ${month} ${run}`;
  await createEntry(request, month, `locked-net-${month}-${run}`, {
    name, kind: "fixed", defaultAmountGrosz: 6000, recordedAmountGrosz: 5999,
  });
  // Finishing a real month would block retiring entries in every earlier month for parallel tests.
  await page.route(`**/api/months/${month}/status`, (route) => route.request().method() === "GET"
    ? route.fulfill({ json: { month, status: "finished" } })
    : route.continue());

  await page.goto(`/?miesiac=${month}`);
  const row = page.getByRole("listitem").filter({ hasText: name });
  await expect(page.getByRole("button", { name: "Otwórz miesiąc ponownie" })).toBeVisible();
  await expect(row).toHaveText(/59,99 złplan 60,00 zł$/);
  await expect(row.getByRole("button")).toHaveCount(0);
  for (const gone of ["Nowa pozycja", "Uzupełnij według planu"]) {
    await expect(page.getByRole("button", { name: gone })).toHaveCount(0);
  }
});

test("renames an entry and changes its plan from the edit popup", async ({ page, request }, info) => {
  const month = pick(info, "2072-01", "2072-02");
  const before = `Prąd ${month} ${run}`;
  const after = `Energia ${month} ${run}`;
  await createEntry(request, month, `rename-${month}-${run}`, { name: before, kind: "fixed", defaultAmountGrosz: 20_000 });

  await page.goto(`/?miesiac=${month}`);
  await nameOf(page, before).click();
  const dialog = page.getByRole("dialog", { name: `Edytuj: ${before}` });
  await expect(dialog.getByLabel("Nazwa pozycji")).toHaveValue(before);
  await expect(dialog.getByLabel("Nazwa pozycji")).toHaveAccessibleDescription("Zmiana nazwy dotyczy wszystkich miesięcy.");
  await dialog.getByLabel("Nazwa pozycji").fill(after);
  await dialog.getByRole("textbox", { name: "Domyślna kwota" }).fill("250");
  await dialog.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(dialog).toBeHidden();
  const renamed = rowOf(page, after);
  await expect(renamed).toContainText("plan 250,00 zł");
  await settled(page);
  await page.reload();
  await expect(renamed).toContainText("plan 250,00 zł");
  await expect(rowOf(page, before)).toHaveCount(0);

  await nameOf(page, after).click();
  const again = page.getByRole("dialog", { name: `Edytuj: ${after}` });
  await again.getByLabel("Nazwa pozycji").fill(" ");
  await again.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(again.getByText("Podaj nazwę pozycji.")).toBeVisible();
  await again.getByLabel("Nazwa pozycji").fill("Inna nazwa");
  await again.getByRole("button", { name: "Anuluj" }).click();
  await expect(again).toBeHidden();
  await expect(renamed).toBeVisible();
});
