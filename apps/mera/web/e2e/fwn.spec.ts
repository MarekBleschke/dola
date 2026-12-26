import { expect, test } from "@playwright/test";
import type { Page, Route, TestInfo } from "@playwright/test";
import { press } from "./press";

// An FWN plan belongs to one year, so each test uses years no other test touches.
// The desktop and phone projects share the database, so they use different years.
function yearFor(testInfo: TestInfo, base: number) {
  return base + (testInfo.project.name === "phone" ? 100 : 0);
}

async function addExpense(page: Page, year: number, kind: "recurring" | "one-off", name: string, amountGrosz: number) {
  const id = crypto.randomUUID();
  const response = await page.request.put(`/api/fwn/${year}/expenses/${id}`, { data: { kind, name, amountGrosz } });
  expect(response.ok()).toBe(true);
  return id;
}

// The browser-test database keeps data between runs, so each test deletes the expenses it leaves.
async function clearYear(page: Page, year: number) {
  const plan = await (await page.request.get(`/api/fwn/${year}`)).json() as {
    recurringExpenses: { id: string }[];
    oneOffExpenses: { id: string }[];
  };
  for (const { id } of [...plan.recurringExpenses, ...plan.oneOffExpenses]) {
    expect((await page.request.delete(`/api/fwn/${year}/expenses/${id}`)).ok()).toBe(true);
  }
}

const section = (page: Page, title: string) => page.getByRole("region", { name: title, exact: true });
const recurring = (page: Page) => section(page, "Koszty cykliczne");
const oneOff = (page: Page) => section(page, "Koszty jednorazowe");
const rowOf = (page: Page, name: string) => page.getByRole("listitem").filter({ has: page.getByRole("button", { name: `Edytuj: ${name}`, exact: true }) });
// An amount as text, and as the field it opens.
const valueOf = (page: Page, label: string, name: string) => page.getByRole("button", { name: `${label}: ${name}` });
const fieldOf = (page: Page, label: string, name: string) => page.getByRole("textbox", { name: `${label}: ${name}`, exact: true });
const summary = (page: Page, year: number) => page.getByRole("region", { name: `Sugestia miesięczna · ${year}` });
const previous = (page: Page, year: number) => page.getByRole("button", { name: `Poprzedni rok, ${year - 1}` });
const next = (page: Page, year: number) => page.getByRole("button", { name: `Następny rok, ${year + 1}` });

// The menu works only once every change is saved.
const salda = (page: Page) => page.getByRole("link", { name: "Salda", exact: true });

async function order(page: Page, title: string) {
  return (await section(page, title).getByRole("button", { name: /^Edytuj: / }).allTextContents());
}

async function choose(page: Page, label: string, option: string) {
  await page.getByRole("dialog").getByRole("combobox", { name: label }).click();
  await page.getByRole("option", { name: option, exact: true }).click();
}

test("adds, edits, renames and deletes the year's expenses", { tag: "@desktop" }, async ({ page }, testInfo) => {
  const year = yearFor(testInfo, 2061);
  await page.goto(`/?miesiac=${year}-03&widok=fwn`);
  await expect(page.getByRole("heading", { name: `Rok ${year}` })).toBeVisible();
  await expect(page.getByText(`Brak kosztów w ${year}. Dodaj pierwszy przyciskiem +`)).toBeVisible();
  await expect(summary(page, year).getByText("–")).toBeVisible();
  // Another recurring expense, to take its name.
  await addExpense(page, year, "recurring", "Zerowy", 0);
  await page.reload();

  // Add a recurring expense, then a one-off one.
  await page.getByRole("button", { name: "Nowy koszt" }).click();
  let dialog = page.getByRole("dialog", { name: `Nowy koszt · ${year}` });
  await expect(dialog.getByRole("combobox", { name: "Rodzaj kosztu" })).toHaveText("Cykliczny");
  await dialog.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(dialog.getByText("Podaj nazwę kosztu.")).toBeVisible();
  await expect(dialog.getByRole("textbox", { name: "Koszt roczny" })).toHaveAccessibleDescription(/Wpisz nieujemną kwotę w PLN/);
  await dialog.getByLabel("Nazwa", { exact: true }).fill("Ubezpieczenie");
  await dialog.getByRole("textbox", { name: "Koszt roczny" }).fill("1200");
  await dialog.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(dialog).toBeHidden();
  const insurance = rowOf(page, "Ubezpieczenie");
  await expect(valueOf(page, "Koszt roczny", "Ubezpieczenie")).toHaveText(/\s1\s200,00\s+zł$/);

  await page.getByRole("button", { name: "Nowy koszt" }).click();
  dialog = page.getByRole("dialog", { name: `Nowy koszt · ${year}` });
  await choose(page, "Rodzaj kosztu", "Jednorazowy");
  await dialog.getByLabel("Nazwa", { exact: true }).fill("Naprawa");
  await dialog.getByRole("textbox", { name: "Koszt", exact: true }).fill("600");
  await dialog.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(valueOf(page, "Koszt", "Naprawa")).toHaveText(/\s600,00\s+zł$/);
  await expect(summary(page, year).getByText(/^150,00\s+zł$/)).toBeVisible();
  await expect(summary(page, year).getByText(/^Koszty roczne: 1\s800,00\s+zł$/)).toBeVisible();
  await expect(recurring(page).getByText(/^1\s200,00\s+zł$/)).toBeVisible();
  await expect(oneOff(page).getByText(/^600,00\s+zł$/)).toHaveCount(1);

  // A second recurring expense with the same name, ignoring case, is refused.
  await page.getByRole("button", { name: "Nowy koszt" }).click();
  dialog = page.getByRole("dialog", { name: `Nowy koszt · ${year}` });
  await dialog.getByLabel("Nazwa", { exact: true }).fill("ubezpieczenie");
  await expect(dialog.getByText(`Taki koszt już jest w ${year}.`)).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Dodaj", exact: true })).toBeDisabled();
  await dialog.getByRole("button", { name: "Anuluj" }).click();

  // Values save on Enter.
  await valueOf(page, "Koszt roczny", "Ubezpieczenie").click();
  await fieldOf(page, "Koszt roczny", "Ubezpieczenie").fill("2400");
  await page.keyboard.press("Enter");
  await expect(valueOf(page, "Koszt roczny", "Ubezpieczenie")).toHaveText(/\s2\s400,00\s+zł$/);
  await expect(summary(page, year).getByText(/^250,00\s+zł$/)).toBeVisible();

  // The name opens the popup that renames the expense, for this year only.
  await insurance.getByRole("button", { name: "Edytuj: Ubezpieczenie" }).click();
  const edit = page.getByRole("dialog", { name: "Edytuj: Ubezpieczenie" });
  await expect(edit.getByText(`Zmiana nazwy dotyczy tylko roku ${year}.`)).toBeVisible();
  await expect(edit.getByRole("button", { name: "Zapisz", exact: true })).toBeDisabled();
  await edit.getByLabel("Nazwa", { exact: true }).fill("zerowy");
  await expect(edit.getByText(`Taki koszt już jest w ${year}.`)).toBeVisible();
  await edit.getByLabel("Nazwa", { exact: true }).fill(" ");
  await edit.getByLabel("Nazwa", { exact: true }).press("Enter");
  await expect(edit.getByText("Podaj nazwę kosztu.")).toBeVisible();
  await edit.getByLabel("Nazwa", { exact: true }).fill("Ubezpieczenie OC");
  await edit.getByRole("button", { name: "Zapisz", exact: true }).click();
  await expect(edit).toBeHidden();
  await expect(rowOf(page, "Ubezpieczenie OC")).toBeVisible();

  await page.reload();
  await expect(valueOf(page, "Koszt roczny", "Ubezpieczenie OC")).toHaveText(/\s2\s400,00\s+zł$/);

  // Deleting asks in the popup, and nothing goes until it is confirmed.
  await page.getByRole("button", { name: "Edytuj: Naprawa" }).click();
  const remove = page.getByRole("dialog", { name: "Edytuj: Naprawa" });
  await remove.getByRole("button", { name: "Usuń", exact: true }).click();
  await remove.getByRole("button", { name: "Nie usuwaj: Naprawa" }).click();
  await expect(remove.getByRole("button", { name: "Usuń", exact: true })).toBeVisible();
  await remove.getByRole("button", { name: "Usuń", exact: true }).click();
  await remove.getByRole("button", { name: "Tak, usuń: Naprawa" }).click();
  await expect(remove).toBeHidden();
  await expect(rowOf(page, "Naprawa")).toHaveCount(0);
  await expect(oneOff(page)).toHaveCount(0);
  await expect(summary(page, year).getByText(/^200,00\s+zł$/)).toBeVisible();
  await clearYear(page, year);
});

test("copies the previous year's recurring expenses into an empty year", async ({ page }, testInfo) => {
  const year = yearFor(testInfo, 2071);
  await addExpense(page, year - 1, "recurring", "Abonament", 12000);
  await addExpense(page, year - 1, "recurring", "Serwis", 24000);
  await addExpense(page, year - 1, "one-off", "Remont", 100000);
  await page.goto(`/?miesiac=${year - 1}-05&widok=fwn`);
  await expect(page.getByRole("heading", { name: `Rok ${year - 1}` })).toBeVisible();
  await expect(page.getByRole("button", { name: /Skopiuj koszty cykliczne/ })).toHaveCount(0);

  // Stepping the year keeps the month.
  await next(page, year - 1).click();
  await expect(page.getByRole("heading", { name: `Rok ${year}` })).toBeVisible();
  expect(new URL(page.url()).searchParams.get("miesiac")).toBe(`${year}-05`);

  await page.getByRole("button", { name: `Skopiuj koszty cykliczne z ${year - 1}` }).click();
  await expect.poll(() => order(page, "Koszty cykliczne")).toEqual(["Abonament", "Serwis"]);
  await expect(oneOff(page)).toHaveCount(0);
  await expect(page.getByRole("button", { name: /Skopiuj koszty cykliczne/ })).toHaveCount(0);

  // The copies are the new year's own.
  await valueOf(page, "Koszt roczny", "Serwis").click();
  await fieldOf(page, "Koszt roczny", "Serwis").fill("300");
  await page.keyboard.press("Enter");
  await expect(summary(page, year).getByText(/^35,00\s+zł$/)).toBeVisible();
  await previous(page, year).click();
  await expect(valueOf(page, "Koszt roczny", "Serwis")).toHaveText(/\s240,00\s+zł$/);
  await clearYear(page, year - 1);
  await clearYear(page, year);
});

test("moves an expense within its section from its grip", { tag: "@desktop-only" }, async ({ page }, testInfo) => {
  const year = yearFor(testInfo, 2081);
  const names = ["A", "B", "C"];
  for (const name of names) await addExpense(page, year, "one-off", name, 10000);
  await addExpense(page, year, "recurring", "Stały", 10000);
  await page.goto(`/?miesiac=${year}-01&widok=fwn`);
  await expect.poll(() => order(page, "Koszty jednorazowe")).toEqual(names);

  const announced = page.locator("[id^=DndLiveRegion]").filter({ hasText: /\S/ });
  await page.getByRole("button", { name: "Przesuń: A" }).focus();
  await page.keyboard.press("Space");
  await expect(rowOf(page, "A")).toHaveAttribute("data-dragging", "true");
  await expect(async () => {
    await page.keyboard.press("ArrowDown");
    await expect(announced).toHaveText("A: 2. miejsce z 3.", { timeout: 1000 });
  }).toPass({ timeout: 10_000 });
  const saved = page.waitForResponse((response) => response.url().endsWith(`/api/fwn/${year}/expense-order`) && response.ok());
  await page.keyboard.press("Space");
  await expect.poll(() => order(page, "Koszty jednorazowe")).toEqual(["B", "A", "C"]);
  await saved;

  await page.reload();
  await expect.poll(() => order(page, "Koszty jednorazowe")).toEqual(["B", "A", "C"]);
  await expect.poll(() => order(page, "Koszty cykliczne")).toEqual(["Stały"]);
  await clearYear(page, year);
});

// A fake Mera with plans for any year, to answer slowly, refuse or lose a write.
test.describe("with a Mera that answers for the test", () => {
  test.use({ serviceWorkers: "block" });
  // Every answer is a test's own, so the tests can run side by side.
  test.describe.configure({ mode: "parallel" });

  type Expense = { id: string; name: string; amountGrosz: number };
  type Plan = { recurring: Expense[]; oneOff: Expense[] };
  type Write = { kind: string; year: number; item: string; grosz: number; saveId: string };

  const plans = (): Record<number, Plan> => ({
    2027: {
      recurring: [{ id: "Czynsz", name: "Czynsz", amountGrosz: 120000 }, { id: "Prąd", name: "Prąd", amountGrosz: 60000 }],
      oneOff: [{ id: "Remont", name: "Remont", amountGrosz: 300000 }, { id: "Wakacje", name: "Wakacje", amountGrosz: 400000 }],
    },
    2028: { recurring: [{ id: "Gaz", name: "Gaz", amountGrosz: 24000 }], oneOff: [] },
    2029: { recurring: [], oneOff: [] },
  });

  // The year and the expense that a request's address names.
  function expenseIn(route: Route) {
    const [, , , year = "", , id = ""] = decodeURIComponent(new URL(route.request().url()).pathname).split("/");
    return { year: Number(year), id };
  }

  async function open(page: Page, respond: (route: Route, write: Write, count: number) => Promise<unknown> | undefined = () => undefined, start = 2027) {
    const years = plans();
    const writes: Write[] = [];
    const reads: number[] = [];
    // What a read of a year waits for. It still answers with what Mera held when it was asked.
    const waiting = new Map<number, Promise<void>>();
    const planOf = (year: number) => years[year] ??= { recurring: [], oneOff: [] };
    const sum = (list: Expense[]) => list.reduce((total, { amountGrosz }) => total + amountGrosz, 0);
    const body = (year: number) => {
      const { recurring: r, oneOff: o } = planOf(year);
      const annual = sum(r) + sum(o);
      return {
        year, recurringExpenses: r, oneOffExpenses: o, annualCostsGrosz: annual, suggestedMonthlyGrosz: Math.floor(annual / 12),
        recurringInPreviousYear: planOf(year - 1).recurring.length > 0,
      };
    };
    await page.route(/\/api\/fwn\/\d+$/, async (route) => {
      const year = Number(new URL(route.request().url()).pathname.split("/").pop());
      reads.push(year);
      const json = body(year);
      const wait = waiting.get(year);
      waiting.delete(year);
      await wait;
      await route.fulfill({ json });
    });
    await page.route(/\/api\/fwn\/\d+\/expenses\/[^/]+$/, async (route) => {
      const { year, id } = expenseIn(route);
      const request = route.request();
      const write: Write = { kind: request.method(), year, item: id, grosz: 0, saveId: await request.headerValue("Idempotency-Key") ?? "" };
      writes.push(write);
      const answered = respond(route, write, writes.length);
      if (answered) return answered;
      const plan = planOf(write.year);
      if (request.method() === "DELETE") {
        plan.recurring = plan.recurring.filter((each) => each.id !== id);
        plan.oneOff = plan.oneOff.filter((each) => each.id !== id);
      } else {
        const data = request.postDataJSON() as { kind: "recurring" | "one-off"; name: string; amountGrosz: number };
        (data.kind === "recurring" ? plan.recurring : plan.oneOff).push({ id, name: data.name, amountGrosz: data.amountGrosz });
      }
      await route.fulfill({ status: 204 });
    });
    await page.route(/\/api\/fwn\/\d+\/expenses\/[^/]+\/amount$/, async (route) => {
      const { year, id } = expenseIn(route);
      const write: Write = {
        kind: "amount", year, item: id, grosz: (route.request().postDataJSON() as { amountGrosz: number }).amountGrosz,
        saveId: await route.request().headerValue("Idempotency-Key") ?? "",
      };
      writes.push(write);
      const answered = respond(route, write, writes.length);
      if (answered) return answered;
      const plan = planOf(write.year);
      for (const each of [...plan.recurring, ...plan.oneOff]) if (each.id === id) each.amountGrosz = write.grosz;
      await route.fulfill({ status: 204 });
    });
    await page.route(/\/api\/fwn\/\d+\/expense-order$/, async (route) => {
      const year = Number(new URL(route.request().url()).pathname.split("/")[3]);
      const write: Write = { kind: "order", year, item: "", grosz: 0, saveId: "" };
      writes.push(write);
      const answered = respond(route, write, writes.length);
      if (answered) return answered;
      const ids = (route.request().postDataJSON() as { expenseIds: string[] }).expenseIds;
      const plan = planOf(year);
      for (const key of ["recurring", "oneOff"] as const) {
        plan[key] = ids.flatMap((id) => plan[key].filter((each) => each.id === id)).length === 0 ? plan[key]
          : ids.flatMap((id) => plan[key].filter((each) => each.id === id));
      }
      await route.fulfill({ status: 204 });
    });
    await page.goto(`/?miesiac=${String(start).padStart(4, "0")}-03&widok=fwn`);
    return {
      writes, reads,
      sent: () => writes.filter(({ kind }) => kind === "amount").map(({ year, item, grosz }) => `${year} ${item}=${grosz}`),
      holdRead: (year: number, released: Promise<void>) => { waiting.set(year, released); },
      plan: planOf,
      // Another write, or another device, changes an amount.
      change: (year: number, item: string, grosz: number) => {
        for (const each of [...planOf(year).recurring, ...planOf(year).oneOff]) if (each.id === item) each.amountGrosz = grosz;
      },
    };
  }

  // A write that waits until the test lets Mera answer it.
  function hold() {
    let release: () => void = () => undefined;
    const released = new Promise<void>((resolve) => { release = resolve; });
    return { released, release };
  }

  async function type(page: Page, name: string, text: string, label = "Koszt roczny") {
    await valueOf(page, label, name).click();
    await fieldOf(page, label, name).fill(text);
  }

  // Each section announces in a live region of its own.
  async function lift(page: Page, name: string, to: string, section: number) {
    const announced = page.locator("[id^=DndLiveRegion]").nth(section);
    await page.getByRole("button", { name: `Przesuń: ${name}` }).focus();
    await page.keyboard.press("Space");
    await expect(announced).toHaveText(`Podniesiono ${name}.`);
    await expect(async () => {
      await page.keyboard.press("ArrowDown");
      await expect(announced).toHaveText(to, { timeout: 1000 });
    }).toPass({ timeout: 10_000 });
    await page.keyboard.press("Space");
  }

  test("shows each section with its total, and the figures of the year", async ({ page }) => {
    await open(page);
    await expect(page.getByRole("heading", { name: "Rok 2027" })).toBeVisible();
    await expect(summary(page, 2027).getByText(/^733,33\s+zł$/)).toBeVisible();
    await expect(summary(page, 2027).getByText(/^Koszty roczne: 8\s800,00\s+zł$/)).toBeVisible();
    await expect(recurring(page).getByText(/^1\s800,00\s+zł$/)).toBeVisible();
    await expect(oneOff(page).getByText(/^7\s000,00\s+zł$/)).toBeVisible();
    await expect.poll(() => order(page, "Koszty cykliczne")).toEqual(["Czynsz", "Prąd"]);
    await expect(rowOf(page, "Czynsz").getByRole("button", { name: /Edytuj|Usuń/ })).toHaveCount(1);
    // Copying is for a year without recurring expenses after a year that has some.
    await expect(page.getByRole("button", { name: /Skopiuj koszty cykliczne/ })).toHaveCount(0);
  });

  test("offers copying only for a year without recurring expenses after one that has some", async ({ page }) => {
    const mera = await open(page, undefined, 2029);
    await expect(page.getByRole("button", { name: /Skopiuj koszty cykliczne/ })).toHaveCount(1);
    await expect(page.getByText("Brak kosztów w 2029. Dodaj pierwszy przyciskiem +")).toBeVisible();
    await previous(page, 2029).click();
    await previous(page, 2028).click();
    await expect(page.getByRole("heading", { name: "Rok 2027" })).toBeVisible();
    await page.getByRole("button", { name: "Poprzedni rok, 2026" }).click();
    await expect(page.getByRole("heading", { name: "Rok 2026" })).toBeVisible();
    await expect(page.getByText("Brak kosztów w 2026.", { exact: false })).toBeVisible();
    await expect(page.getByRole("button", { name: /Skopiuj koszty cykliczne/ })).toHaveCount(0);
    expect(mera.plan(2026).recurring).toEqual([]);
  });

  test("a refused copy says so on the screen", async ({ page }) => {
    await open(page, (route) => route.fulfill({ status: 409 }), 2029);
    await page.route(/\/api\/fwn\/2029\/copy-recurring\/2028$/, (route) => route.fulfill({ status: 409 }));
    await page.getByRole("button", { name: "Skopiuj koszty cykliczne z 2028" }).click();
    await expect(page.getByRole("alert")).toContainText("Nie można skopiować kosztów cyklicznych z 2028. Odśwież stronę i sprawdź koszty w 2029.");
  });

  test("the first and last years can't be stepped past", async ({ page }) => {
    await open(page, undefined, 1);
    await expect(page.getByRole("heading", { name: "Rok 1" })).toBeVisible();
    await expect(page.getByRole("button", { name: /^Poprzedni rok/ })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Następny rok, 2" })).toBeEnabled();
    await page.goto("/?miesiac=9999-03&widok=fwn");
    await expect(page.getByRole("button", { name: /^Następny rok/ })).toBeDisabled();
  });

  test("offers another try after a failed load, and the year can still be changed", async ({ page }) => {
    let calls = 0;
    await open(page);
    // Its first read would take the failure that is meant for the reload.
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toBeVisible();
    await page.route(/\/api\/fwn\/2027$/, (route) => calls++ === 0 ? route.fulfill({ status: 500 }) : route.fallback());
    await page.reload();
    await expect(page.getByText("Nie udało się odczytać planu FWN. Sprawdź połączenie z Merą.")).toBeVisible();
    await next(page, 2027).click();
    await expect(page.getByRole("heading", { name: "Rok 2028" })).toBeVisible();
    await expect(valueOf(page, "Koszt roczny", "Gaz")).toBeVisible();
    await previous(page, 2028).click();
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toBeVisible();
  });

  test("Enter saves once, Escape and an unchanged amount send nothing", async ({ page }) => {
    const { sent } = await open(page);
    await type(page, "Czynsz", "1300,5");
    await page.keyboard.press("Enter");
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s300,50\s+zł$/);
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toBeFocused();
    await expect(salda(page)).not.toHaveAttribute("aria-disabled");
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toBeFocused();
    await type(page, "Prąd", "1");
    // Nothing is sent while typing.
    await page.waitForTimeout(700);
    await page.keyboard.press("Escape");
    await expect(valueOf(page, "Koszt roczny", "Prąd")).toHaveText(/\s600,00\s+zł$/);
    await expect(valueOf(page, "Koszt roczny", "Prąd")).toBeFocused();
    await valueOf(page, "Koszt roczny", "Prąd").click();
    await page.keyboard.press("Enter");
    await valueOf(page, "Koszt", "Remont").click();
    await fieldOf(page, "Koszt", "Remont").fill("3000");
    await page.keyboard.press("Enter");
    await page.waitForTimeout(700);
    expect(sent()).toEqual(["2027 Czynsz=130050"]);
  });

  test("a wrong amount stays open with its error, and is saved once it is right", async ({ page }) => {
    const { sent } = await open(page);
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toBeVisible();
    for (const wrong of ["", "-5", "1,234", "10000000000", "abc"]) {
      if (await valueOf(page, "Koszt roczny", "Czynsz").isVisible()) await valueOf(page, "Koszt roczny", "Czynsz").click();
      await fieldOf(page, "Koszt roczny", "Czynsz").fill(wrong);
      await page.getByRole("heading", { level: 1 }).click();
      await expect(fieldOf(page, "Koszt roczny", "Czynsz")).toHaveValue(wrong);
      await expect(fieldOf(page, "Koszt roczny", "Czynsz")).toHaveAccessibleDescription(/Wpisz nieujemną kwotę/);
    }
    // Another row can be edited meanwhile, and the wrong one stays.
    await type(page, "Prąd", "5");
    await page.keyboard.press("Enter");
    await expect(fieldOf(page, "Koszt roczny", "Czynsz")).toHaveValue("abc");
    await fieldOf(page, "Koszt roczny", "Czynsz").fill("0");
    await page.keyboard.press("Enter");
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s0,00\s+zł$/);
    await expect.poll(sent).toEqual(["2027 Prąd=500", "2027 Czynsz=0"]);
  });

  test("a press on the row below goes through, whether the amount left is saved or wrong", { tag: "@desktop" }, async ({ page }) => {
    const { plan } = await open(page, undefined, 2029);
    plan(2029).recurring = [{ id: "a", name: "Ubezpieczenie mieszkania i samochodu z assistance", amountGrosz: 10000 }, { id: "b", name: "Gaz", amountGrosz: 20000 }];
    await page.reload();
    const [above, below] = ["Ubezpieczenie mieszkania i samochodu z assistance", "Gaz"];
    for (const text of ["110", "12x"]) {
      for (const edge of ["top", "bottom"] as const) {
        await type(page, above, text);
        await press(page, valueOf(page, "Koszt roczny", below), edge);
        await expect(fieldOf(page, "Koszt roczny", below)).toBeFocused();
        await page.keyboard.press("Escape");
        if (text === "12x") await fieldOf(page, "Koszt roczny", above).press("Escape");
      }
    }
  });

  test("the year stays while a field holds a text that isn't an amount", { tag: "@desktop" }, async ({ page }) => {
    const { sent } = await open(page);
    await type(page, "Czynsz", "12x");
    await press(page, next(page, 2027));
    await expect(fieldOf(page, "Koszt roczny", "Czynsz")).toHaveAccessibleDescription(/Wpisz nieujemną kwotę/);
    await expect(page.getByRole("heading", { name: "Rok 2027" })).toBeVisible();
    await expect(next(page, 2027)).toBeDisabled();
    await expect(previous(page, 2027)).toBeDisabled();
    await fieldOf(page, "Koszt roczny", "Czynsz").press("Escape");
    await expect(next(page, 2027)).toBeEnabled();
    await type(page, "Czynsz", "12x");
    await page.keyboard.press("Enter");
    await expect(next(page, 2027)).toBeDisabled();
    await fieldOf(page, "Koszt roczny", "Czynsz").fill("12");
    await page.keyboard.press("Enter");
    await expect.poll(sent).toEqual(["2027 Czynsz=1200"]);
    await next(page, 2027).click();
    await expect(page.getByRole("heading", { name: "Rok 2028" })).toBeVisible();
  });

  test("changing the year saves the open amount for its own year first, and a second tap changes it", async ({ page }) => {
    const { released, release } = hold();
    const mera = await open(page, (route, { year, item, grosz }) => released.then(() => {
      mera.change(year, item, grosz);
      return route.fulfill({ status: 204 });
    }));
    await type(page, "Czynsz", "1300");
    await next(page, 2027).click();
    await expect.poll(mera.sent).toEqual(["2027 Czynsz=130000"]);
    // Nothing moves on while it saves, and the row keeps what was typed.
    await expect(page.getByRole("heading", { name: "Rok 2027" })).toBeVisible();
    await expect(next(page, 2027)).toBeDisabled();
    await expect(previous(page, 2027)).toBeDisabled();
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s300,00\s+zł$/);
    release();
    await expect(next(page, 2027)).toBeEnabled();
    await next(page, 2027).click();
    await expect(page.getByRole("heading", { name: "Rok 2028" })).toBeVisible();
    expect(new URL(page.url()).searchParams.get("miesiac")).toBe("2028-03");
    await expect(valueOf(page, "Koszt roczny", "Gaz")).toHaveText(/\s240,00\s+zł$/);
    await expect(page.getByText("Czynsz")).toHaveCount(0);
    await previous(page, 2028).click();
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s300,00\s+zł$/);
    expect(mera.sent()).toEqual(["2027 Czynsz=130000"]);
  });

  test("the year stays while an amount is refused, and the refusal is never shown under another year", async ({ page }) => {
    const { sent } = await open(page, (route) => route.fulfill({ status: 422 }));
    await type(page, "Czynsz", "900");
    await page.keyboard.press("Enter");
    const refusal = rowOf(page, "Czynsz").getByRole("alert");
    await expect(refusal).toContainText("Nie można zapisać kwoty.");
    await expect(next(page, 2027)).toBeDisabled();
    await expect(previous(page, 2027)).toBeDisabled();
    await next(page, 2027).click({ force: true });
    await expect(page.getByRole("heading", { name: "Rok 2027" })).toBeVisible();
    await expect(refusal).toBeVisible();
    await rowOf(page, "Czynsz").getByRole("button", { name: "Porzuć zmianę" }).click();
    await expect(refusal).toHaveCount(0);
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s200,00\s+zł$/);
    await next(page, 2027).click();
    await expect(page.getByRole("heading", { name: "Rok 2028" })).toBeVisible();
    await expect(page.getByRole("alert")).toHaveCount(0);
    expect(sent()).toEqual(["2027 Czynsz=90000"]);
  });

  test("an unconfirmed amount keeps the year, and is sent again only when asked", async ({ page }) => {
    let checks = 0;
    const { writes } = await open(page, (route, _, count) => count === 1 ? route.abort() : undefined);
    await page.route("**/api/saves/**", (route) => ++checks === 1 ? route.abort() : route.fulfill({ json: { applied: false } }));
    await type(page, "Czynsz", "1100");
    await page.keyboard.press("Enter");
    const row = rowOf(page, "Czynsz");
    await expect(row.getByRole("alert")).toContainText("Zapis niepotwierdzony. Sprawdź połączenie z Merą.");
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s100,00\s+zł$/);
    await expect(next(page, 2027)).toBeDisabled();
    // Nothing else can change until it is settled, and the screen can't be left.
    await expect(page.getByRole("button", { name: "Nowy koszt" })).toBeDisabled();
    await expect(salda(page)).toBeDisabled();
    await valueOf(page, "Koszt roczny", "Prąd").click({ force: true });
    await expect(fieldOf(page, "Koszt roczny", "Prąd")).toHaveCount(0);
    await row.getByRole("button", { name: "Sprawdź zapis" }).click();
    await expect(row.getByText("Sprawdzono stan zapisu. Zmiana nadal czeka na zapis.")).toBeVisible();
    expect(writes).toHaveLength(1);
    await row.getByRole("button", { name: "Ponów zapis" }).click();
    await expect(row.getByRole("button", { name: "Ponów zapis" })).toHaveCount(0);
    await expect(next(page, 2027)).toBeEnabled();
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toBeFocused();
    expect(writes).toHaveLength(2);
    expect(writes[1]).toEqual(writes[0]);
  });

  test("tapping something else saves the open amount and does what was tapped", { tag: "@desktop" }, async ({ page }) => {
    const { released, release } = hold();
    const { sent } = await open(page, (route, _, count) => count === 1 ? released.then(() => route.fulfill({ status: 204 })) : undefined);
    await type(page, "Czynsz", "1100");
    // Another value opens while the first one saves, and waits for its turn.
    await press(page, valueOf(page, "Koszt roczny", "Prąd"));
    await expect(fieldOf(page, "Koszt roczny", "Prąd")).toBeFocused();
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s100,00\s+zł$/);
    await fieldOf(page, "Koszt roczny", "Prąd").fill("210");
    // So does a popup.
    await press(page, page.getByRole("button", { name: "Edytuj: Remont" }));
    await expect(page.getByRole("dialog", { name: "Edytuj: Remont" })).toBeVisible();
    await page.keyboard.press("Escape");
    expect(sent()).toEqual(["2027 Czynsz=110000"]);
    await expect(valueOf(page, "Koszt roczny", "Prąd")).toHaveText(/\s210,00\s+zł$/);
    release();
    await expect.poll(sent).toEqual(["2027 Czynsz=110000", "2027 Prąd=21000"]);
    await expect(salda(page)).not.toHaveAttribute("aria-disabled");
  });

  test("leaving the screen with a changed amount saves it first, and a second tap leaves", async ({ page }) => {
    const { released, release } = hold();
    const mera = await open(page, (route, { year, item, grosz }) => released.then(() => {
      mera.change(year, item, grosz);
      return route.fulfill({ status: 204 });
    }));
    await type(page, "Czynsz", "1100");
    await salda(page).click();
    await expect.poll(mera.sent).toEqual(["2027 Czynsz=110000"]);
    await expect(salda(page)).toHaveAttribute("aria-disabled", "true");
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s100,00\s+zł$/);
    release();
    await expect(salda(page)).not.toHaveAttribute("aria-disabled");
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s100,00\s+zł$/);
    await salda(page).click();
    await expect(page.getByRole("heading", { name: "Salda na koniec miesiąca", level: 1 })).toBeVisible();
    await page.getByRole("link", { name: "FWN", exact: true }).click();
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s100,00\s+zł$/);
    expect(mera.sent()).toEqual(["2027 Czynsz=110000"]);
  });

  test("a field nobody typed in doesn't undo a change from another device", async ({ page }) => {
    const { released, release } = hold();
    const mera = await open(page, (route) => released.then(() => route.fulfill({ status: 204 })));
    await type(page, "Czynsz", "1100");
    await page.keyboard.press("Enter");
    await valueOf(page, "Koszt roczny", "Prąd").click();
    mera.change(2027, "Prąd", 70000);
    release();
    await expect(salda(page)).not.toHaveAttribute("aria-disabled");
    await page.getByRole("heading", { level: 1 }).click();
    await expect(valueOf(page, "Koszt roczny", "Prąd")).toHaveText(/\s700,00\s+zł$/);
    await page.waitForTimeout(300);
    expect(mera.sent()).toEqual(["2027 Czynsz=110000"]);
  });

  test("a read that answers late doesn't replace newer data", async ({ page }) => {
    const { released, release } = hold();
    const mera = await open(page, (route, { item }) => item === "Czynsz" ? route.fulfill({ status: 422 }) : undefined);
    await type(page, "Czynsz", "900");
    await page.keyboard.press("Enter");
    const giveUp = rowOf(page, "Czynsz").getByRole("button", { name: "Porzuć zmianę" });
    await expect(giveUp).toBeVisible();
    mera.holdRead(2027, released);
    const lateRead = page.waitForRequest("**/api/fwn/2027");
    await giveUp.click();
    const late = (await lateRead).response();
    await type(page, "Prąd", "210");
    await page.keyboard.press("Enter");
    await expect.poll(mera.sent).toEqual(["2027 Czynsz=90000", "2027 Prąd=21000"]);
    await expect(salda(page)).not.toHaveAttribute("aria-disabled");
    release();
    await (await late)?.finished();
    await page.waitForTimeout(300);
    await expect(valueOf(page, "Koszt roczny", "Prąd")).toHaveText(/\s210,00\s+zł$/);
  });

  test("an amount changed again while it saves is sent again, after the first", async ({ page }) => {
    const { released, release } = hold();
    const { sent } = await open(page, (route, _, count) => count === 1 ? released.then(() => route.fulfill({ status: 204 })) : undefined);
    await type(page, "Czynsz", "1100");
    await page.keyboard.press("Enter");
    await page.keyboard.press("Enter");
    await fieldOf(page, "Koszt roczny", "Czynsz").fill("1300");
    release();
    // The first save ends while the field is open, and leaves what is typed.
    await expect(salda(page)).not.toHaveAttribute("aria-disabled");
    await expect(fieldOf(page, "Koszt roczny", "Czynsz")).toHaveValue("1300");
    await expect(fieldOf(page, "Koszt roczny", "Czynsz")).toBeFocused();
    await page.keyboard.press("Enter");
    await expect.poll(sent).toEqual(["2027 Czynsz=110000", "2027 Czynsz=130000"]);
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s300,00\s+zł$/);
  });

  test("an amount that Mera saved without an answer isn't sent again", async ({ page }) => {
    const { sent } = await open(page, (route) => route.abort());
    await page.route("**/api/saves/**", (route) => route.fulfill({ json: { applied: true } }));
    await type(page, "Czynsz", "1100");
    await page.keyboard.press("Enter");
    await expect.poll(sent).toEqual(["2027 Czynsz=110000"]);
    await expect(salda(page)).not.toHaveAttribute("aria-disabled");
    await expect(page.getByRole("button", { name: "Ponów zapis" })).toHaveCount(0);
    expect(sent()).toEqual(["2027 Czynsz=110000"]);
  });

  test("an amount that didn't reach Mera can be given up, and one that waits behind it is sent", async ({ page }) => {
    const { released, release } = hold();
    const { sent } = await open(page, (route, _, count) => count === 1 ? released.then(() => route.abort()) : undefined);
    await page.route("**/api/saves/**", (route) => route.fulfill({ json: { applied: false } }));
    await type(page, "Czynsz", "1100");
    await page.keyboard.press("Enter");
    await type(page, "Prąd", "210");
    release();
    const row = rowOf(page, "Czynsz");
    await expect(row.getByRole("button", { name: "Ponów zapis" })).toBeVisible();
    // The field that was open when it failed is still open, and what it holds waits.
    await expect(fieldOf(page, "Koszt roczny", "Prąd")).toHaveValue("210");
    await fieldOf(page, "Koszt roczny", "Prąd").press("Enter");
    await expect(valueOf(page, "Koszt roczny", "Prąd")).toHaveText(/\s210,00\s+zł$/);
    expect(sent()).toEqual(["2027 Czynsz=110000"]);
    await row.getByRole("button", { name: "Porzuć zmianę" }).click();
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s200,00\s+zł$/);
    await expect.poll(sent).toEqual(["2027 Czynsz=110000", "2027 Prąd=21000"]);
    await expect(valueOf(page, "Koszt roczny", "Prąd")).toHaveText(/\s210,00\s+zł$/);
  });

  test("a refused amount stays in its row while others save, to be corrected or given up", async ({ page }) => {
    const { sent } = await open(page, (route, { item, grosz }) => item === "Czynsz" && grosz > 130000 ? route.fulfill({ status: 422 }) : undefined);
    await type(page, "Czynsz", "9000");
    await page.keyboard.press("Enter");
    const refusal = rowOf(page, "Czynsz").getByRole("alert");
    await expect(refusal).toContainText("Nie można zapisać kwoty.");
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s9\s000,00\s+zł$/);
    await type(page, "Prąd", "210");
    await page.keyboard.press("Enter");
    await expect.poll(sent).toEqual(["2027 Czynsz=900000", "2027 Prąd=21000"]);
    await expect(refusal).toBeVisible();

    // Leaving the screen would lose it.
    await expect(salda(page)).toHaveAttribute("aria-disabled", "true");
    await salda(page).click({ force: true });
    await expect(refusal).toBeVisible();

    await rowOf(page, "Czynsz").getByRole("button", { name: "Porzuć zmianę" }).click();
    await expect(refusal).toHaveCount(0);
    await expect(salda(page)).not.toHaveAttribute("aria-disabled");
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s200,00\s+zł$/);
    await type(page, "Czynsz", "8000");
    await page.keyboard.press("Enter");
    await expect(refusal).toBeVisible();
    await type(page, "Czynsz", "1050");
    await page.keyboard.press("Enter");
    await expect(refusal).toHaveCount(0);
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toHaveText(/\s1\s050,00\s+zł$/);
    await expect(salda(page)).not.toHaveAttribute("aria-disabled");
    await expect.poll(sent).toEqual(["2027 Czynsz=900000", "2027 Prąd=21000", "2027 Czynsz=800000", "2027 Czynsz=105000"]);
  });

  test("an amount refused because its expense is gone says so on the screen", async ({ page }) => {
    const mera = await open(page, (route) => {
      mera.plan(2027).recurring = mera.plan(2027).recurring.filter(({ id }) => id !== "Czynsz");
      return route.fulfill({ status: 409 });
    });
    await type(page, "Czynsz", "1100");
    await page.keyboard.press("Enter");
    await expect(page.getByRole("alert")).toContainText("Nie można zapisać kwoty.");
    await expect(rowOf(page, "Czynsz")).toHaveCount(0);
    await page.getByRole("button", { name: "Porzuć zmianę" }).click();
    await expect(page.getByRole("alert")).toHaveCount(0);
  });

  test("an answer for the year before doesn't show under the new year", async ({ page }) => {
    const { released, release } = hold();
    const mera = await open(page);
    mera.holdRead(2028, released);
    await next(page, 2027).click();
    await expect(page.getByRole("heading", { name: "Rok 2028" })).toBeVisible();
    await expect(page.getByText("Wczytywanie planu FWN…")).toBeVisible();
    // Back to the year that is shown, and on again, while the first answer for 2028 is late.
    await previous(page, 2028).click();
    await expect(valueOf(page, "Koszt roczny", "Czynsz")).toBeVisible();
    await next(page, 2027).click();
    await next(page, 2028).click();
    await expect(page.getByRole("heading", { name: "Rok 2029" })).toBeVisible();
    release();
    await expect(page.getByText("Brak kosztów w 2029.", { exact: false })).toBeVisible();
    await page.waitForTimeout(300);
    await expect(page.getByText("Gaz")).toHaveCount(0);
    await expect(summary(page, 2029)).toBeVisible();
  });

  test("an order changed while an amount saves is kept and sent after it, and moves only its section", async ({ page }) => {
    const { released, release } = hold();
    const mera = await open(page, (route, { kind }) => kind === "amount" ? released.then(() => route.fulfill({ status: 204 })) : undefined);
    await type(page, "Remont", "3500", "Koszt");
    await page.keyboard.press("Enter");
    await lift(page, "Czynsz", "Czynsz: 2. miejsce z 2.", 0);
    await expect.poll(() => order(page, "Koszty cykliczne")).toEqual(["Prąd", "Czynsz"]);
    await expect.poll(() => order(page, "Koszty jednorazowe")).toEqual(["Remont", "Wakacje"]);
    expect(mera.writes.map(({ kind }) => kind)).toEqual(["amount"]);
    release();
    await expect(next(page, 2027)).toBeEnabled();
    expect(mera.writes.map(({ kind }) => kind)).toEqual(["amount", "order"]);
    await expect.poll(() => order(page, "Koszty cykliczne")).toEqual(["Prąd", "Czynsz"]);
    await expect.poll(() => order(page, "Koszty jednorazowe")).toEqual(["Remont", "Wakacje"]);
  });

  test("a name that another device changes while the popup is open isn't written back", async ({ page }) => {
    const { released, release } = hold();
    const mera = await open(page, (route) => released.then(() => route.fulfill({ status: 204 })));
    await type(page, "Prąd", "700");
    await page.keyboard.press("Enter");
    await page.getByRole("button", { name: "Edytuj: Czynsz" }).click();
    for (const each of mera.plan(2027).recurring) if (each.id === "Czynsz") each.name = "Najem";
    release();
    const popup = page.getByRole("dialog", { name: "Edytuj: Najem" });
    await expect(popup).toBeVisible();
    await expect(popup.getByRole("button", { name: "Zapisz", exact: true })).toBeDisabled();
  });

  test("a refused new expense stays for correction, and the year stays until it is dealt with", async ({ page }) => {
    await open(page);
    await page.route(/\/api\/fwn\/2027\/expenses\/[^/]+$/, (route) => route.fulfill({ status: 409 }));
    await page.getByRole("button", { name: "Nowy koszt" }).click();
    const popup = page.getByRole("dialog", { name: "Nowy koszt · 2027" });
    await choose(page, "Rodzaj kosztu", "Jednorazowy");
    await popup.getByLabel("Nazwa", { exact: true }).fill("Lodówka");
    await popup.getByRole("textbox", { name: "Koszt", exact: true }).fill("2500");
    await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
    const refusal = page.getByRole("alert").filter({ hasText: "Taki koszt już jest w 2027." });
    await expect(refusal).toBeVisible();
    await expect(next(page, 2027)).toBeDisabled();
    await page.getByRole("button", { name: "Wróć do edycji" }).click();
    await expect(refusal).toHaveCount(0);
    await expect(next(page, 2027)).toBeEnabled();
    await page.getByRole("button", { name: "Nowy koszt" }).click();
    await expect(popup.getByRole("combobox", { name: "Rodzaj kosztu" })).toHaveText("Jednorazowy");
    await expect(popup.getByLabel("Nazwa", { exact: true })).toHaveValue("Lodówka");
    await expect(popup.getByRole("textbox", { name: "Koszt", exact: true })).toHaveValue(/^2\s500,00$/);
  });

  test("a refused rename says that the expense was changed meanwhile", async ({ page }) => {
    await open(page);
    await page.route(/\/api\/fwn\/2027\/expenses\/Czynsz\/name$/, (route) => route.fulfill({ status: 409 }));
    await page.getByRole("button", { name: "Edytuj: Czynsz" }).click();
    const popup = page.getByRole("dialog", { name: "Edytuj: Czynsz" });
    await popup.getByLabel("Nazwa", { exact: true }).fill("Czynsz nowy");
    await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
    await expect(page.getByRole("alert")).toContainText("Nie można zmienić nazwy. Taki koszt już jest w 2027 albo został usunięty.");
  });

  test("deleting an expense takes its refused amount with it", async ({ page }) => {
    await open(page, (route, { kind }) => kind === "amount" ? route.fulfill({ status: 422 }) : undefined);
    await type(page, "Czynsz", "1100");
    await page.keyboard.press("Enter");
    await expect(rowOf(page, "Czynsz").getByRole("alert")).toBeVisible();
    await page.getByRole("button", { name: "Edytuj: Czynsz" }).click();
    await page.getByRole("button", { name: "Usuń", exact: true }).click();
    await page.getByRole("button", { name: "Tak, usuń: Czynsz" }).click();
    await expect(rowOf(page, "Czynsz")).toHaveCount(0);
    await expect(next(page, 2027)).toBeEnabled();
    await expect(page.getByRole("alert")).toHaveCount(0);
  });
});
