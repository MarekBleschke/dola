import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";
import type { Budget, BudgetEntry } from "../src/budget/api";
import { choose, fieldOf, nameOf, retire, rowOf, section, settled, type, valueOf } from "./budget-page";
import { press } from "./press";

// Budżet on answers of the tests' own, for what is hard to reach in a real Mera: slow, lost
// and refused saves, late answers and imported entries.
test.use({ serviceWorkers: "block" });
// Every answer is a test's own, so the tests can run side by side.
test.describe.configure({ mode: "parallel" });

type Write = { method: string; path: string; body: Record<string, unknown>; saveId: string };
type Respond = (route: Route, write: Write, count: number) => Promise<unknown> | undefined;

const entry = (name: string, recordedAmountGrosz: number | null, more: Partial<BudgetEntry> = {}): BudgetEntry => ({
  id: name, name, direction: "expense", kind: "variable", defaultAmountGrosz: null, plannedOverrideGrosz: null, plannedAmountGrosz: null,
  recordedAmountGrosz, type: more.direction ?? "expense", ...more,
});
// Where an expense goes. Salda's items are called by their IDs here.
const goingTo = (id: string | null): Partial<BudgetEntry> => id === null ? { type: "expense", destination: undefined } : { type: "contribution", destination: { id, name: id } };
const salary = entry("Pensja", 500000, { direction: "income" });
const planned = (name: string, grosz: number) => entry(name, null, { kind: "fixed", defaultAmountGrosz: grosz, plannedAmountGrosz: grosz });

function hold() {
  let release = () => {};
  const released = new Promise<void>((resolve) => { release = resolve; });
  return { released, release: () => release() };
}

// Mera with a salary and two expenses. respond decides what happens to a write before Mera
// has it; without it, Mera saves everything.
async function open(page: Page, respond: Respond = () => undefined, entries: BudgetEntry[] = [salary, entry("Jedzenie", 100000), entry("Paliwo", 20000)]) {
  const state = {
    status: "open", entries, applied: new Set<string>(), reads: 0,
    // What each read waits for or answers instead. It gets what Mera held when it was asked.
    onRead: undefined as ((route: Route, json: Budget, count: number) => Promise<unknown> | undefined) | undefined,
  };
  const writes: Write[] = [];
  const months: string[] = [];
  const budget = (month: string): Budget => ({ month, entries: structuredClone(state.entries) });
  const change = (id: string, part: Partial<BudgetEntry>) => { state.entries = state.entries.map((each) => each.id === id ? { ...each, ...part } : each); };
  // What Mera does with a write, unless it refuses it. Returns the status it answers with.
  function apply({ method, path, body, saveId }: Write) {
    const [, , , , , id = "", action = method] = path.split("/");
    if (path === "/api/budget-entry-order") {
      state.entries = (body.entryIds as string[]).flatMap((each) => state.entries.filter((one) => one.id === each))
        .concat(state.entries.filter((one) => !(body.entryIds as string[]).includes(one.id)));
    } else if (path.endsWith("/name")) change(path.split("/")[3] ?? "", { name: body.name as string });
    else if (path.endsWith("/budget-suggestions")) {
      for (const { entryId, amountGrosz } of body.suggestions as { entryId: string; amountGrosz: number }[]) change(entryId, { recordedAmountGrosz: amountGrosz });
    } else if (action === "recorded-amount") change(id, { recordedAmountGrosz: body.recordedAmountGrosz as number | null });
    else if (action === "rule") change(id, { cadence: undefined, payday: undefined, ...body });
    else if (action === "planned-amount") change(id, { plannedOverrideGrosz: body.plannedAmountGrosz as number | null });
    else if (action === "destination") change(id, goingTo(body.destinationId as string | null));
    else if (action === "DELETE") state.entries = state.entries.filter((each) => each.id !== id);
    else {
      const { destinationId = null, ...fields } = body as Partial<BudgetEntry> & { destinationId?: string | null };
      state.entries = [...state.entries, entry(body.name as string, null, { id, ...fields, ...destinationId !== null && goingTo(destinationId) })];
    }
    state.applied.add(saveId);
    return 204;
  }
  await page.route("**/api/saves/*", (route) => route.fulfill({ json: { applied: state.applied.has(route.request().url().split("/").at(-1) ?? "") } }));
  await page.route("**/api/months/*/status", (route) => {
    if (route.request().method() === "PUT") state.status = (route.request().postDataJSON() as { status: string }).status;
    return route.fulfill({ json: { month: "2045-05", status: state.status } });
  });
  await page.route("**/api/months/*/snapshot", (route) => route.fulfill({ json: {
    month: "2045-05", date: "2045-05-31", netWorthGrosz: 0, complete: true, missingItemIds: [],
    entries: [["Konto", "account"], ["Wakacje", "fund"], ["Kredyt", "liability"], ["Portfel", "cash"]].map(([name, kind]) => ({
      item: { id: name, name, kind, accountId: null, holdingIds: null }, amountGrosz: 0,
    })),
  } }));
  await page.route(/\/api\/(months\/[^/]+\/budget|budget-entr)/, async (route) => {
    const path = decodeURIComponent(new URL(route.request().url()).pathname);
    const method = route.request().method();
    if (method === "GET") {
      months.push(path.split("/")[3] ?? "");
      const json = budget(path.split("/")[3] ?? "");
      const count = ++state.reads;
      return state.onRead?.(route, json, count) ?? route.fulfill({ json });
    }
    const write: Write = {
      method, path, body: (route.request().postDataJSON() ?? {}) as Record<string, unknown>,
      saveId: await route.request().headerValue("Idempotency-Key") ?? "",
    };
    writes.push(write);
    const answered = respond(route, write, writes.length);
    if (answered) return answered;
    return route.fulfill({ status: apply(write) });
  });
  const read = page.waitForResponse(/\/budget$/);
  await page.goto("/?miesiac=2045-05");
  await read;
  return {
    state, writes, apply, change, months,
    sent: () => writes.map(({ path, body }) => {
      const [, , , , , id, action] = path.split("/");
      return action === "recorded-amount" ? `${id}=${body.recordedAmountGrosz}` : path.split("/").slice(path.startsWith("/api/months") ? 4 : 2).join("/");
    }),
  };
}

const trigger = (page: Page) => page.getByRole("button", { name: /^Wybierz miesiąc,/ });
const finish = (page: Page) => page.getByRole("button", { name: "Zamknij miesiąc" });

async function enter(page: Page, name: string, text: string) {
  await type(page, name, text);
  await page.keyboard.press("Enter");
}

test("rows save at the same time, and an answer that comes late takes nothing back", async ({ page }) => {
  const [food, firstRead] = [hold(), hold()];
  const mera = await open(page, (route, write, count) => count === 1 ? food.released.then(() => route.fulfill({ status: mera.apply(write) })) : undefined);
  await enter(page, "Jedzenie", "1100");
  await enter(page, "Paliwo", "250");
  // The second doesn't wait for the first.
  await expect.poll(mera.sent).toEqual(["Jedzenie=110000", "Paliwo=25000"]);
  await expect(valueOf(page, "Jedzenie")).toHaveText(/\s1\s100,00 zł$/);
  await expect(page.getByText(/^-?3\s750,00\s+zł$/)).toBeVisible();
  // A third can be typed meanwhile, and the menu waits for the first.
  await type(page, "Pensja", "6000");
  await expect(page.getByRole("link", { name: "Salda", exact: true })).toBeDisabled();

  // The read after the first is answered only after the one that follows the third.
  mera.state.onRead = (route, json, count) => count === 3 ? firstRead.released.then(() => route.fulfill({ json })) : undefined;
  food.release();
  await expect.poll(() => mera.state.reads).toBe(3);
  await page.keyboard.press("Enter");
  await expect(page.getByText(/^4\s650,00\s+zł$/)).toBeVisible();
  firstRead.release();
  await settled(page);
  await expect(page.getByText(/^4\s650,00\s+zł$/)).toBeVisible();
  await expect(valueOf(page, "Pensja")).toHaveText(/\s6\s000,00 zł$/);
  expect(mera.sent()).toEqual(["Jedzenie=110000", "Paliwo=25000", "Pensja=600000"]);
});

test("the read before a save neither replaces the new figures nor completes the save", async ({ page }) => {
  const [older, newer] = [hold(), hold()];
  const mera = await open(page);
  const food = valueOf(page, "Jedzenie");
  await expect(food).toBeVisible();
  // The read after the first save is asked before the second save, and answered after it.
  let answered: Promise<unknown> | undefined;
  mera.state.onRead = (route, json, count) => {
    const answer = (count === 2 ? older : newer).released.then(() => route.fulfill({ json }));
    if (count === 2) answered = answer;
    return answer;
  };
  await enter(page, "Paliwo", "250");
  await expect.poll(() => mera.state.reads).toBe(2);
  await enter(page, "Jedzenie", "1100");
  await expect.poll(() => mera.state.reads).toBe(3);
  older.release();
  await answered;
  // Long enough for the screen to show an answer it wrongly took.
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  await expect(food).toHaveText(/\s1\s100,00 zł$/);
  await expect(page.getByText("Zapisywanie…")).toBeVisible();
  await expect(page.getByRole("link", { name: "Salda", exact: true })).toBeDisabled();
  newer.release();
  await settled(page);
  await expect(food).toHaveText(/\s1\s100,00 zł$/);
  await expect(page.getByText(/^3\s650,00\s+zł$/)).toBeVisible();
  expect(mera.sent()).toEqual(["Paliwo=25000", "Jedzenie=110000"]);
});

test("a failed read after a save is recovered: Mera is asked about the save, and it isn't sent again", async ({ page }) => {
  const mera = await open(page);
  const asked: string[] = [];
  await page.route("**/api/saves/*", (route) => {
    asked.push(route.request().url().split("/").at(-1) ?? "");
    return route.fallback();
  });
  mera.state.onRead = (route) => route.fulfill({ status: 500 });
  await enter(page, "Jedzenie", "1100");
  const message = rowOf(page, "Jedzenie").getByRole("alert");
  await expect(message).toContainText("Zapis niepotwierdzony.");
  await expect(valueOf(page, "Jedzenie")).toHaveText(/\s1\s100,00 zł$/);
  expect(asked).toEqual([mera.writes[0]?.saveId]);
  // One after the save, and one after Mera said that it has it.
  expect(mera.state.reads).toBe(3);

  mera.state.onRead = undefined;
  await message.getByRole("button", { name: "Sprawdź zapis" }).click();
  await settled(page);
  await expect(message).toHaveCount(0);
  await expect(page.getByText(/^3\s700,00\s+zł$/)).toBeVisible();
  expect(mera.sent()).toEqual(["Jedzenie=110000"]);
});

test("the new figures are on the screen by the time a save is done, not a moment later", async ({ page }) => {
  const { released, release } = hold();
  await page.clock.install();
  const mera = await open(page, (route, write, count) => count === 1 ? released.then(() => route.fulfill({ status: mera.apply(write) })) : undefined);
  await expect(valueOf(page, "Jedzenie")).toBeVisible();
  // Nothing that the page puts off happens any more, so a moment later never comes.
  await page.clock.pauseAt(Date.now() + 60_000);
  // Another row keeps saving: once every change is saved, the whole screen is drawn again anyway.
  await enter(page, "Paliwo", "250");
  await enter(page, "Jedzenie", "1100");
  await expect(page.getByText(/^3\s700,00\s+zł$/)).toBeVisible();
  await expect(valueOf(page, "Jedzenie")).toHaveText(/\s1\s100,00 zł$/);
  release();
  await settled(page);
  await expect(page.getByText(/^3\s650,00\s+zł$/)).toBeVisible();
});

test("a row changed again while it saves sends its newest amount next", async ({ page }) => {
  const { released, release } = hold();
  const mera = await open(page, (route, write, count) => count === 1 ? released.then(() => route.fulfill({ status: mera.apply(write) })) : undefined);
  await enter(page, "Jedzenie", "1100");
  await enter(page, "Jedzenie", "1200");
  // Back to what Mera held, but the first is on its way.
  await enter(page, "Jedzenie", "1000");
  await expect(valueOf(page, "Jedzenie")).toHaveText(/\s1\s000,00 zł$/);
  expect(mera.sent()).toEqual(["Jedzenie=110000"]);
  release();
  await settled(page);
  expect(mera.sent()).toEqual(["Jedzenie=110000", "Jedzenie=100000"]);
  await expect(valueOf(page, "Jedzenie")).toHaveText(/\s1\s000,00 zł$/);
});

test("a refused amount stays in its own row while the others save, to be corrected or given up", async ({ page }) => {
  const mera = await open(page, (route, { body }) => body.recordedAmountGrosz === 110000 ? route.fulfill({ status: 409 }) : undefined);
  await enter(page, "Jedzenie", "1100");
  const refusal = rowOf(page, "Jedzenie").getByRole("alert");
  await expect(refusal).toContainText("Nie można zapisać kwoty. Odśwież stronę i sprawdź aktualny budżet.");
  await expect(valueOf(page, "Jedzenie")).toHaveText(/\s1\s100,00 zł$/);
  await enter(page, "Paliwo", "250");
  await expect.poll(mera.sent).toEqual(["Jedzenie=110000", "Paliwo=25000"]);
  await expect(page.getByRole("alert")).toHaveCount(1);
  await expect(trigger(page)).toBeDisabled();
  await expect(page.getByRole("button", { name: /^Następny miesiąc,/ })).toBeDisabled();
  await expect(finish(page)).toBeDisabled();
  await page.getByRole("button", { name: "Porzuć zmianę" }).click();
  await expect(refusal).toHaveCount(0);
  await expect(valueOf(page, "Jedzenie")).toHaveText(/\s1\s000,00 zł$/);
  await expect(valueOf(page, "Jedzenie")).toBeFocused();
  await expect(trigger(page)).toBeEnabled();

  await enter(page, "Jedzenie", "1100");
  await expect(refusal).toBeVisible();
  await enter(page, "Jedzenie", "1050");
  await settled(page);
  await expect(refusal).toHaveCount(0);
  await expect(valueOf(page, "Jedzenie")).toHaveText(/\s1\s050,00 zł$/);
});

test("rows that lost their connection are each checked and sent again on their own, while another saves", async ({ page }) => {
  let lost = 2;
  const mera = await open(page, (route) => lost-- > 0 ? route.abort() : undefined);
  await enter(page, "Jedzenie", "1100");
  const again = (name: string) => rowOf(page, name).getByRole("button", { name: "Ponów zapis" });
  await expect(again("Jedzenie")).toBeVisible();
  // Its own amount waits for the user, and the others don't. What changes the rows does.
  await expect(valueOf(page, "Jedzenie")).toBeDisabled();
  await enter(page, "Paliwo", "250");
  await expect(again("Paliwo")).toBeVisible();
  await enter(page, "Pensja", "6000");
  await expect(page.getByText("Zapisywanie…")).toHaveCount(0);
  await expect(page.getByText(/^4\s800,00\s+zł$/)).toBeVisible();
  for (const name of ["Nowa pozycja", "Uzupełnij według planu"]) await expect(page.getByRole("button", { name })).toBeDisabled();
  await expect(nameOf(page, "Pensja")).toBeDisabled();

  await again("Paliwo").click();
  await expect(again("Paliwo")).toHaveCount(0);
  await expect(again("Jedzenie")).toBeVisible();
  await again("Jedzenie").click();
  await settled(page);
  expect(mera.sent()).toEqual(["Jedzenie=110000", "Paliwo=25000", "Pensja=600000", "Paliwo=25000", "Jedzenie=110000"]);
  // The same change, not another one.
  expect(mera.writes[3]?.saveId).toBe(mera.writes[1]?.saveId);
  expect(mera.writes[4]?.saveId).toBe(mera.writes[0]?.saveId);
  await expect(valueOf(page, "Jedzenie")).toHaveText(/\s1\s100,00 zł$/);
});

test("without a connection every row waits, and all are checked once it is back", async ({ page, context }) => {
  const mera = await open(page, (route, write) => {
    mera.apply(write);
    return route.abort();
  });
  await context.setOffline(true);
  await enter(page, "Jedzenie", "1100");
  await enter(page, "Paliwo", "250");
  await expect(page.getByRole("button", { name: "Sprawdź zapis" })).toHaveCount(2);
  await context.setOffline(false);
  await settled(page);
  expect(mera.sent()).toEqual(["Jedzenie=110000", "Paliwo=25000"]);
  await expect(page.getByText(/^3\s650,00\s+zł$/)).toBeVisible();
});

test("a change of the rows waits for every amount before it", async ({ page }) => {
  const { released, release } = hold();
  const mera = await open(page, (route, write, count) => count <= 2 ? released.then(() => route.fulfill({ status: mera.apply(write) })) : undefined);
  await enter(page, "Jedzenie", "1100");
  await enter(page, "Paliwo", "250");
  await retire(page, "Paliwo");
  // What will change the rows stops the amounts.
  await expect(valueOf(page, "Pensja")).toBeDisabled();
  await expect.poll(mera.sent).toEqual(["Jedzenie=110000", "Paliwo=25000"]);
  release();
  await expect(rowOf(page, "Paliwo")).toHaveCount(0);
  await settled(page);
  expect(mera.sent()).toEqual(["Jedzenie=110000", "Paliwo=25000", "budget/Paliwo"]);
});

for (const control of ["month", "lock"] as const) {
  test(`a tap on the ${control} saves the open amount for its own month first, and a second tap goes on`, async ({ page }) => {
    const { released, release } = hold();
    const mera = await open(page, (route, write) => released.then(() => route.fulfill({ status: mera.apply(write) })));
    await type(page, "Jedzenie", "1200");
    await (control === "month" ? trigger(page) : finish(page)).click();
    await expect.poll(() => mera.writes.map(({ path }) => path)).toEqual(["/api/months/2045-05/budget/Jedzenie/recorded-amount"]);
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(trigger(page)).toBeDisabled();
    await expect(finish(page)).toBeDisabled();
    release();
    await expect(trigger(page)).toBeEnabled();
    if (control === "month") {
      await trigger(page).click();
      await page.getByRole("dialog", { name: "Wybierz miesiąc" }).getByRole("button", { name: "Czerwiec" }).click();
      await expect.poll(() => mera.months.at(-1)).toBe("2045-06");
    } else {
      await finish(page).click();
      await expect(page.getByRole("button", { name: "Otwórz miesiąc ponownie" })).toBeVisible();
      await expect(page.getByRole("button", { name: /^(Edytuj|Przesuń|Kwota wykonania)/ })).toHaveCount(0);
    }
    expect(mera.writes).toHaveLength(1);
  });
}

test("the month and the suggestions wait while a field holds a wrong text", { tag: "@desktop" }, async ({ page }) => {
  const mera = await open(page);
  await type(page, "Jedzenie", "12x");
  await press(page, trigger(page));
  await expect(fieldOf(page, "Jedzenie")).toHaveAccessibleDescription(/Wpisz kwotę/);
  await expect(trigger(page)).toBeDisabled();
  await expect(finish(page)).toBeDisabled();
  await expect(page.getByRole("button", { name: "Uzupełnij według planu" })).toBeDisabled();
  await fieldOf(page, "Jedzenie").press("Escape");
  await expect(trigger(page)).toBeEnabled();
  await expect(page.getByRole("button", { name: "Uzupełnij według planu" })).toBeEnabled();
  expect(mera.sent()).toEqual([]);
});

for (const edge of ["top", "bottom"] as const) {
  test(`a press at the ${edge} of the row below saves the amount left and does what was pressed`, { tag: "@desktop" }, async ({ page }) => {
    const planned = { kind: "fixed", defaultAmountGrosz: 100000, plannedAmountGrosz: 100000 } as const;
    const mera = await open(page, undefined, [entry("Czynsz", 100000, planned), entry("Prąd", 100000, planned)]);
    // The row grows by a line, as its amount differs from the plan.
    await type(page, "Czynsz", "1100");
    await press(page, valueOf(page, "Prąd"), edge);
    await expect(fieldOf(page, "Prąd")).toBeFocused();
    await page.keyboard.press("Escape");
    await settled(page);
    await type(page, "Czynsz", "1000");
    await press(page, nameOf(page, "Prąd"), edge);
    await expect(page.getByRole("dialog", { name: "Edytuj: Prąd" })).toBeVisible();
    await page.keyboard.press("Escape");
    await settled(page);
    expect(mera.sent()).toEqual(["Czynsz=110000", "Czynsz=100000"]);
  });
}

test("suggestions from the plan are changed, chosen and saved together, and a refusal keeps them", async ({ page }) => {
  const mera = await open(page, (route, _write, count) => count === 1 ? route.fulfill({ status: 409 }) : undefined, [
    salary, planned("Jedzenie", 120000), planned("Paliwo", 30000), planned("Prąd", 5000),
  ]);
  const opener = page.getByRole("button", { name: "Uzupełnij według planu" });
  const popup = page.getByRole("dialog", { name: "Uzupełnij według planu" });
  const confirm = popup.getByRole("button", { name: "Zatwierdź wybrane sugestie" });
  await opener.click();
  for (const name of ["Jedzenie", "Paliwo", "Prąd"]) await popup.getByRole("checkbox", { name }).uncheck();
  await expect(confirm).toBeDisabled();
  await popup.getByRole("checkbox", { name: "Jedzenie" }).check();
  await popup.getByRole("checkbox", { name: "Paliwo" }).check();
  await popup.getByRole("button", { name: "Kwota: Paliwo" }).click();
  const amount = popup.getByRole("textbox", { name: "Kwota: Paliwo" });
  await amount.fill("x");
  await confirm.click();
  // Not without the amount that is wrong.
  await expect(amount).toHaveAccessibleDescription(/Wpisz kwotę/);
  expect(mera.sent()).toEqual([]);
  await amount.fill("310");
  // The button saves what is in the open field too.
  await confirm.click();
  await expect(popup).toHaveCount(0);
  await expect(page.getByRole("alert")).toContainText("Nie można zapisać sugestii.");
  await expect(trigger(page)).toBeDisabled();

  await opener.click();
  await expect(popup.getByRole("checkbox", { name: "Jedzenie" })).toBeChecked();
  await expect(popup.getByRole("checkbox", { name: "Prąd" })).not.toBeChecked();
  await expect(popup.getByRole("button", { name: "Kwota: Paliwo" })).toHaveText(/\s310,00 zł$/);
  await confirm.click();
  await expect(page.getByText("Zapisano zatwierdzone kwoty.")).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(valueOf(page, "Paliwo")).toHaveText(/\s310,00 zł$/);
  await expect(valueOf(page, "Prąd")).toHaveText(/\s–$/);
  expect(mera.writes.map(({ body }) => body)).toEqual(Array(2).fill({ suggestions: [{ entryId: "Jedzenie", amountGrosz: 120000 }, { entryId: "Paliwo", amountGrosz: 31000 }] }));
  // What wasn't chosen is still offered. Cancel gives up what was changed there.
  await opener.click();
  await expect(popup.getByRole("checkbox")).toHaveCount(1);
  await popup.getByRole("checkbox", { name: "Prąd" }).uncheck();
  await popup.getByRole("button", { name: "Anuluj" }).click();
  await opener.click();
  await expect(popup.getByRole("checkbox", { name: "Prąd" })).toBeChecked();
});

test("an amount on its way to Mera isn't suggested from the plan", async ({ page }) => {
  const { released, release } = hold();
  const planned = { kind: "fixed", defaultAmountGrosz: 100000, plannedAmountGrosz: 100000 } as const;
  const mera = await open(page, (route, write, count) => count === 1 ? released.then(() => route.fulfill({ status: mera.apply(write) })) : undefined,
    [entry("Czynsz", null, planned), entry("Prąd", null, planned)]);
  await type(page, "Czynsz", "900");
  await press(page, page.getByRole("button", { name: "Uzupełnij według planu" }));
  const popup = page.getByRole("dialog", { name: "Uzupełnij według planu" });
  await expect(popup.getByRole("checkbox")).toHaveCount(1);
  await popup.getByRole("button", { name: "Zatwierdź wybrane sugestie" }).click();
  release();
  await settled(page);
  expect(mera.writes.map(({ body }) => body)).toEqual([{ recordedAmountGrosz: 90000 }, { suggestions: [{ entryId: "Prąd", amountGrosz: 100000 }] }]);
});

test.describe("contributions to Salda", () => {
  const longName = "Remont kuchni z wymianą instalacji elektrycznej i wszystkich mebli";
  const entries = [
    entry("Na wakacje", 25000, goingTo("Wakacje")), entry("Jedzenie", 100000), salary,
    entry("Na kuchnię", null, {
      kind: "fixed", cadence: "weekly", payday: "saturday", defaultAmountGrosz: 5000, plannedAmountGrosz: 20000, historical: true,
      type: "contribution", destination: { id: "kuchnia", name: longName },
    }),
    entry("Czynsz", 90000, { kind: "fixed", defaultAmountGrosz: 100000, plannedAmountGrosz: 100000 }),
  ];
  const titles = (page: Page) => page.getByRole("region").filter({ has: page.getByRole("list") }).getByRole("heading");
  const row = (page: Page, name: string) => page.getByRole("listitem").filter({ hasText: new RegExp(`^${name}`) });

  test("have a section of their own, where each names its item and can be moved", async ({ page }) => {
    const mera = await open(page, undefined, entries);
    await expect(titles(page)).toHaveText(["Wpływy", "Wydatki", "Wpłaty na salda"]);
    const linked = section(page, "Wpłaty na salda");
    await expect(linked).toContainText(/^Wpłaty na saldaplan 200,00\s+zł\s*250,00\s+zł/);
    await expect(section(page, "Wydatki")).toContainText(/^Wydatkiplan 1\s000,00\s+zł\s*1\s900,00\s+zł/);
    await expect(section(page, "Wydatki").getByRole("button", { name: /^Edytuj: / })).toHaveText(["Jedzenie", "Czynsz"]);
    await expect(nameOf(page, "Pensja")).toHaveAccessibleDescription("Zmienna");
    await expect(nameOf(page, "Czynsz")).toHaveAccessibleDescription("Stała");
    await expect(nameOf(page, "Na wakacje")).toHaveAccessibleDescription("Zmienna · Wakacje");
    await expect(nameOf(page, "Na kuchnię")).toHaveAccessibleDescription(`Stała · 50,00 zł co sobotę · z Excela · ${longName}`);

    const announced = page.locator("[id^=DndLiveRegion]").filter({ hasText: "Na wakacje" });
    await page.getByRole("button", { name: "Przesuń: Na wakacje" }).focus();
    await page.keyboard.press("Space");
    await expect(announced).toHaveText("Podniesiono Na wakacje.");
    await expect(async () => {
      await page.keyboard.press("ArrowDown");
      await expect(announced).toHaveText("Na wakacje: 2. miejsce z 2.", { timeout: 1000 });
    }).toPass({ timeout: 10_000 });
    await page.keyboard.press("Space");
    await settled(page);
    await expect(linked.getByRole("button", { name: /^Edytuj: / })).toHaveText(["Na kuchnię", "Na wakacje"]);
    expect(mera.writes.map(({ body }) => body)).toEqual([{ entryIds: ["Na kuchnię", "Na wakacje"] }]);

    // The item's name is no link, and opens the entry like the rest of the name.
    const mark = row(page, "Na wakacje").getByText("Wakacje", { exact: true });
    await expect(linked.getByRole("link")).toHaveCount(0);
    await mark.scrollIntoViewIfNeeded();
    const box = await mark.boundingBox();
    if (!box) throw new Error("The item's name is not visible");
    await page.mouse.click(box.x + 5, box.y + box.height / 2);
    await expect(page.getByRole("dialog", { name: "Edytuj: Na wakacje" })).toBeVisible();
  });

  test("move between the sections as their type is changed both ways", async ({ page }) => {
    const mera = await open(page, undefined, entries);
    const dialog = page.getByRole("dialog");
    const save = dialog.getByRole("button", { name: "Zapisz", exact: true });
    await nameOf(page, "Jedzenie").click();
    await expect(dialog.getByRole("combobox", { name: "Saldo" })).toHaveCount(0);
    await choose(page, "Typ", "Wpłata na saldo");
    // Not without its Saldo.
    await save.click();
    await expect(dialog.getByRole("combobox", { name: "Saldo" })).toHaveAccessibleDescription(/Wybierz saldo, na które trafia wpłata\.$/);
    expect(mera.writes).toEqual([]);
    await choose(page, "Saldo", "Portfel");
    await save.click();
    await settled(page);
    await expect(section(page, "Wpłaty na salda").getByRole("button", { name: /^Edytuj: / })).toHaveText(["Na wakacje", "Jedzenie", "Na kuchnię"]);
    await expect(nameOf(page, "Jedzenie")).toHaveAccessibleDescription("Zmienna · Portfel");

    await nameOf(page, "Jedzenie").click();
    await choose(page, "Typ", "Wydatek");
    await expect(dialog.getByRole("combobox", { name: "Saldo" })).toHaveCount(0);
    // Back to what it was, there is nothing to save, and the Saldo is still there.
    await choose(page, "Typ", "Wpłata na saldo");
    await expect(dialog.getByRole("combobox", { name: "Saldo" })).toHaveText("Portfel");
    await expect(save).toBeDisabled();
    await choose(page, "Typ", "Wydatek");
    await save.click();
    await settled(page);
    await expect(section(page, "Wydatki").getByRole("button", { name: /^Edytuj: / })).toHaveText(["Jedzenie", "Czynsz"]);
    await expect(nameOf(page, "Jedzenie")).toHaveAccessibleDescription("Zmienna");
    expect(mera.writes.map(({ path, body }) => [path, body])).toEqual(["Portfel", null].map((destinationId) =>
      ["/api/months/2045-05/budget/Jedzenie/destination", { destinationId }]));
  });

  test("are named in a finished month without reading Salda", async ({ page }) => {
    const mera = await open(page, undefined, entries);
    mera.state.status = "finished";
    // The popups' list of balances may be asked for until the month is known to be finished.
    await page.route("**/api/months/*/snapshot", (route) => route.fulfill({ status: 500 }));
    await page.reload();
    await expect(page.getByRole("button", { name: "Otwórz miesiąc ponownie" })).toBeVisible();
    await expect(titles(page)).toHaveText(["Wpływy", "Wydatki", "Wpłaty na salda"]);
    await expect(row(page, "Na wakacje")).toContainText("Zmienna · Wakacje");
    await expect(row(page, "Na kuchnię")).toContainText(`z Excela · ${longName}`);
    await expect(section(page, "Wpłaty na salda").getByRole("button")).toHaveCount(0);
  });
});

test.describe("the edit popup", () => {
  const rent = entry("Czynsz", 100000, { kind: "fixed", defaultAmountGrosz: 100000, plannedAmountGrosz: 100000, ...goingTo("Konto") });
  const popup = (page: Page, name = "Czynsz") => page.getByRole("dialog", { name: `Edytuj: ${name}` });
  const save = (page: Page) => page.getByRole("dialog").getByRole("button", { name: "Zapisz", exact: true });

  test("sends only what changed, and says when each change applies", async ({ page }) => {
    const mera = await open(page, undefined, [rent, entry("Paliwo", null)]);
    await nameOf(page, "Czynsz").click();
    for (const [role, name, hint] of [
      ["textbox", "Nazwa pozycji", "Zmiana nazwy dotyczy wszystkich miesięcy."],
      ["combobox", "Typ", "Typ obowiązuje od tego miesiąca, także dla zapisanej kwoty."],
      ["combobox", "Kwota", "Rodzaj kwoty, powtarzanie i kwota domyślna obowiązują od tego miesiąca."],
      ["textbox", "Plan tylko w tym miesiącu", /Puste pole przywraca kwotę domyślną: 1\s000,00\s+zł\.$/],
      ["combobox", "Saldo", "Saldo obowiązuje od tego miesiąca, także dla zapisanej wpłaty."],
    ] as const) await expect(popup(page).getByRole(role, { name })).toHaveAccessibleDescription(hint);
    // An account is offered only where it is linked already.
    await expect(popup(page).getByRole("combobox", { name: "Saldo" })).toHaveText("Konto");
    await popup(page).getByRole("combobox", { name: "Saldo" }).click();
    await expect(page.getByRole("option")).toHaveText(["Konto", "Wakacje", "Portfel"]);
    await page.getByRole("option", { name: "Wakacje" }).click();
    await popup(page).getByRole("textbox", { name: "Plan tylko w tym miesiącu" }).fill("1100");
    await save(page).click();
    await settled(page);
    expect(mera.writes.map(({ path, body }) => [path, body])).toEqual([
      ["/api/months/2045-05/budget/Czynsz/planned-amount", { plannedAmountGrosz: 110000 }],
      ["/api/months/2045-05/budget/Czynsz/destination", { destinationId: "Wakacje" }],
    ]);

    await nameOf(page, "Paliwo").click();
    await expect(popup(page, "Paliwo").getByRole("combobox", { name: "Typ" })).toHaveAccessibleDescription("Typ obowiązuje od tego miesiąca.");
    await expect(popup(page, "Paliwo").getByRole("combobox", { name: "Kwota" })).toHaveAccessibleDescription("Rodzaj kwoty obowiązuje od tego miesiąca.");
    await popup(page, "Paliwo").getByRole("combobox", { name: "Typ" }).click();
    await expect(page.getByRole("option")).toHaveText(["Wydatek", "Wpłata na saldo"]);
    await page.getByRole("option", { name: "Wpłata na saldo" }).click();
    await expect(popup(page, "Paliwo").getByRole("combobox", { name: "Saldo" })).toHaveAccessibleDescription("Saldo obowiązuje od tego miesiąca.");
    await popup(page, "Paliwo").getByRole("combobox", { name: "Saldo" }).click();
    await expect(page.getByRole("option")).toHaveText(["Wakacje", "Portfel"]);
  });

  test("an imported entry changes only in its month and can't be deleted", async ({ page }) => {
    await open(page, undefined, [entry("Dawny czynsz", 100000, { historical: true, kind: "fixed", defaultAmountGrosz: 100000, plannedAmountGrosz: 100000 })]);
    await expect(rowOf(page, "Dawny czynsz")).toContainText("z Excela");
    await nameOf(page, "Dawny czynsz").click();
    const dialog = popup(page, "Dawny czynsz");
    await expect(dialog.getByRole("combobox", { name: "Typ" })).toHaveAccessibleDescription("Typ zmienia się tylko w tym miesiącu.");
    await expect(dialog.getByRole("combobox", { name: "Kwota" })).toHaveAccessibleDescription("Rodzaj kwoty zmienia się tylko w tym miesiącu.");
    await choose(page, "Typ", "Wpłata na saldo");
    await expect(dialog.getByRole("combobox", { name: "Saldo" })).toHaveAccessibleDescription("Saldo obowiązuje w tym miesiącu.");
    await expect(dialog.getByRole("combobox", { name: "Powtarzanie" })).toHaveCount(0);
    await expect(dialog.getByRole("button", { name: "Usuń" })).toHaveCount(0);
  });

  test("an income stays one", async ({ page }) => {
    await open(page);
    await nameOf(page, "Pensja").click();
    const type = popup(page, "Pensja").getByRole("combobox", { name: "Typ" });
    await expect(type).toHaveText("Wpływ");
    await expect(type).toBeDisabled();
    await expect(type).toHaveAccessibleDescription("Typu wpływu nie można zmienić.");
    await expect(popup(page, "Pensja").getByRole("combobox", { name: "Saldo" })).toHaveCount(0);
  });

  test("a refused type says what to check, and the entry keeps the one it had", async ({ page }) => {
    const finished = { status: 409, json: { status: 409, errors: [{ message: "refused", value: { reason: "month-finished", month: "2045-07" } }] } };
    await open(page, (route, _write, count) => route.fulfill(count === 1 ? finished : { status: 409 }), [rent]);
    for (const message of [/Najpierw otwórz ponownie: lipiec 2045\./i, "Nie można zapisać zmian pozycji. Sprawdź zamknięte miesiące i aktywność sald."]) {
      await nameOf(page, "Czynsz").click();
      await choose(page, "Typ", "Wydatek");
      await save(page).click();
      await expect(page.getByRole("alert")).toContainText(message);
      await expect(section(page, "Wpłaty na salda").getByRole("button", { name: /^Edytuj: / })).toHaveText(["Czynsz"]);
      await page.getByRole("button", { name: "Wróć do edycji" }).click();
    }
  });

  test("a lost answer is checked against the budget, as Mera keeps no receipt of these changes", async ({ page }) => {
    const mera = await open(page, (route, write, count) => {
      if (count === 1) mera.apply(write);
      return count <= 2 ? route.abort() : undefined;
    }, [rent]);
    const rename = async (from: string, to: string) => {
      await nameOf(page, from).click();
      await popup(page, from).getByLabel("Nazwa pozycji").fill(to);
      await save(page).click();
    };
    // Mera had it, so nothing is sent again.
    await rename("Czynsz", "Najem");
    await expect(nameOf(page, "Najem")).toBeVisible();
    await settled(page);
    expect(mera.writes).toHaveLength(1);
    // It didn't have this one.
    await rename("Najem", "Mieszkanie");
    await page.getByRole("button", { name: "Ponów zapis" }).click();
    await expect(nameOf(page, "Mieszkanie")).toBeVisible();
    await settled(page);
    expect(mera.writes).toHaveLength(3);
  });

  test("what another device changes while the popup is open isn't written back", async ({ page }) => {
    const { released, release } = hold();
    const mera = await open(page, (route, write, count) => count === 1 ? released.then(() => route.fulfill({ status: mera.apply(write) })) : undefined,
      [rent, entry("Paliwo", 20000)]);
    await enter(page, "Paliwo", "250");
    await nameOf(page, "Czynsz").click();
    mera.change("Czynsz", { name: "Najem", defaultAmountGrosz: 120000, plannedAmountGrosz: 120000, ...goingTo("Wakacje") });
    release();
    await expect(popup(page, "Najem")).toBeVisible();
    await expect(save(page)).toBeDisabled();
    await popup(page, "Najem").getByRole("textbox", { name: "Plan tylko w tym miesiącu" }).fill("1100");
    await save(page).click();
    await settled(page);
    expect(mera.writes.slice(1).map(({ path, body }) => [path, body])).toEqual([["/api/months/2045-05/budget/Czynsz/planned-amount", { plannedAmountGrosz: 110000 }]]);
  });

  for (const [what, meanwhile] of [["changed", { name: "Dom" }], ["deleted", undefined]] as const) {
    test(`an edit with a lost answer isn't sent over an entry that was ${what} meanwhile`, async ({ page }) => {
      const mera = await open(page, (route, write) => {
        mera.apply(write);
        if (meanwhile) mera.change("Czynsz", meanwhile);
        else mera.state.entries = [];
        return route.abort();
      }, [rent]);
      await nameOf(page, "Czynsz").click();
      await popup(page).getByLabel("Nazwa pozycji").fill("Najem");
      await save(page).click();
      await expect(page.getByRole("alert")).toContainText("Pozycja „Czynsz” zmieniła się w międzyczasie");
      await expect(page.getByRole("button", { name: "Ponów zapis" })).toHaveCount(0);
      await expect(nameOf(page, "Dom")).toHaveCount(meanwhile ? 1 : 0);
      await expect(nameOf(page, "Czynsz")).toHaveCount(0);
      await page.getByRole("button", { name: "Wróć do edycji" }).click();
      await settled(page);
      expect(mera.writes).toHaveLength(1);
    });
  }

  test("an edit that Mera has only in part is sent again when asked", async ({ page }) => {
    const mera = await open(page, (route, _write, count) => count === 2 ? route.abort() : undefined, [rent]);
    await nameOf(page, "Czynsz").click();
    await popup(page).getByLabel("Nazwa pozycji").fill("Najem");
    await popup(page).getByRole("textbox", { name: "Plan tylko w tym miesiącu" }).fill("1100");
    await save(page).click();
    await page.getByRole("button", { name: "Ponów zapis" }).click();
    await settled(page);
    expect(mera.state.entries[0]).toMatchObject({ name: "Najem", plannedOverrideGrosz: 110000 });
  });

  test("offers another try when the balances can't be read", async ({ page }) => {
    await open(page, undefined, [rent]);
    let isDown = true;
    await page.route("**/api/months/*/snapshot", (route) => isDown ? route.fulfill({ status: 500 }) : route.fallback());
    await page.reload();
    await nameOf(page, "Czynsz").click();
    await expect(popup(page).getByRole("alert")).toContainText("Nie udało się odczytać listy sald.");
    await popup(page).getByLabel("Nazwa pozycji").fill("Najem");
    isDown = false;
    await popup(page).getByRole("button", { name: "Ponownie odczytaj listę sald" }).click();
    await expect(popup(page).getByRole("combobox", { name: "Saldo" })).toHaveText("Konto");
    await expect(popup(page).getByLabel("Nazwa pozycji")).toHaveValue("Najem");
  });
});

test("an entry that didn't reach Mera can be given up once that is known, and its draft stays", async ({ page }) => {
  const mera = await open(page, (route) => route.abort());
  mera.state.onRead = (route) => route.fulfill({ status: 500 });
  const add = page.getByRole("button", { name: "Nowa pozycja" });
  const popup = page.getByRole("dialog", { name: "Nowa pozycja budżetowa" });
  const giveUp = page.getByRole("button", { name: "Porzuć zmianę" });
  await add.click();
  await popup.getByLabel("Nazwa pozycji").fill("Prąd");
  await popup.getByRole("textbox", { name: "Domyślna kwota" }).fill("100");
  await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
  // Mera may have it.
  await expect(page.getByRole("alert")).toContainText("Zapis niepotwierdzony.");
  await expect(giveUp).toHaveCount(0);
  mera.state.onRead = undefined;
  await page.getByRole("button", { name: "Sprawdź zapis" }).click();
  await expect(page.getByRole("button", { name: "Ponów zapis" })).toBeVisible();
  await expect(add).toBeDisabled();
  await giveUp.click();
  await settled(page);
  await expect(giveUp).toHaveCount(0);
  await expect(valueOf(page, "Jedzenie")).toBeEnabled();
  expect(mera.writes).toHaveLength(1);
  await add.click();
  await expect(popup.getByLabel("Nazwa pozycji")).toHaveValue("Prąd");
  await expect(popup.getByRole("textbox", { name: "Domyślna kwota" })).toHaveValue("100,00");
});

test("an order that didn't reach Mera can be given up, and Mera's shows", async ({ page }) => {
  await open(page, (route) => route.abort());
  const names = page.getByRole("region", { name: "Wydatki", exact: true }).getByRole("button", { name: /^Edytuj: / });
  const announced = page.locator("[id^=DndLiveRegion]").filter({ hasText: "Jedzenie" });
  await page.getByRole("button", { name: "Przesuń: Jedzenie" }).focus();
  await page.keyboard.press("Space");
  await expect(announced).toHaveText("Podniesiono Jedzenie.");
  await expect(async () => {
    await page.keyboard.press("ArrowDown");
    await expect(announced).toHaveText("Jedzenie: 2. miejsce z 2.", { timeout: 1000 });
  }).toPass({ timeout: 10_000 });
  await page.keyboard.press("Space");
  await expect(page.getByRole("button", { name: "Ponów zapis" })).toBeVisible();
  await expect(names).toHaveText(["Paliwo", "Jedzenie"]);
  await page.getByRole("button", { name: "Porzuć zmianę" }).click();
  await settled(page);
  await expect(names).toHaveText(["Jedzenie", "Paliwo"]);
});

test("an edit says that it waits for another row's unsaved amount", async ({ page }) => {
  const { released, release } = hold();
  const mera = await open(page, (route, _write, count) => count === 1 ? released.then(() => route.abort()) : undefined);
  await enter(page, "Jedzenie", "1100");
  await nameOf(page, "Paliwo").click();
  const popup = page.getByRole("dialog", { name: "Edytuj: Paliwo" });
  await popup.getByLabel("Nazwa pozycji").fill("Benzyna");
  release();
  // The row under the popup says that its amount isn't saved.
  await expect(page.getByText("Sprawdzono stan zapisu.", { exact: false })).toBeVisible();
  await popup.getByRole("button", { name: "Zapisz", exact: true }).click();
  const waiting = page.getByRole("status").filter({ hasText: "Zmiana czeka na niezapisaną kwotę." });
  await expect(waiting).toBeVisible();
  expect(mera.sent()).toEqual(["Jedzenie=110000"]);
  await rowOf(page, "Jedzenie").getByRole("button", { name: "Porzuć zmianę" }).click();
  await expect(nameOf(page, "Benzyna")).toBeVisible();
  await settled(page);
  await expect(waiting).toHaveCount(0);
  expect(mera.sent()).toEqual(["Jedzenie=110000", "budget-entries/Paliwo/name"]);
});

test("suggestions offered again after a refusal keep what the user changed and take the rest from the new plan", async ({ page }) => {
  const mera = await open(page, (route, _write, count) => {
    if (count > 1) return undefined;
    for (const name of ["Czynsz", "Prąd", "Gaz"]) mera.change(name, { plannedAmountGrosz: 120000 });
    return route.fulfill({ status: 409 });
  }, [planned("Czynsz", 100000), planned("Prąd", 5000), planned("Gaz", 7000)]);
  const opener = page.getByRole("button", { name: "Uzupełnij według planu" });
  const popup = page.getByRole("dialog", { name: "Uzupełnij według planu" });
  const amount = (name: string) => popup.getByRole("button", { name: `Kwota: ${name}` });
  await opener.click();
  await amount("Prąd").click();
  await popup.getByRole("textbox", { name: "Kwota: Prąd" }).fill("60");
  await popup.getByRole("checkbox", { name: "Gaz" }).uncheck();
  await popup.getByRole("button", { name: "Zatwierdź wybrane sugestie" }).click();
  await expect(page.getByRole("alert")).toContainText("Nie można zapisać sugestii.");
  await opener.click();
  await expect(amount("Czynsz")).toHaveText(/\s1\s200,00 zł$/);
  await expect(amount("Prąd")).toHaveText(/\s60,00 zł$/);
  await expect(amount("Gaz")).toHaveText(/\s1\s200,00 zł$/);
  await expect(popup.getByRole("checkbox", { name: "Gaz" })).not.toBeChecked();
  await popup.getByRole("button", { name: "Zatwierdź wybrane sugestie" }).click();
  await settled(page);
  expect(mera.writes[1]?.body).toEqual({ suggestions: [{ entryId: "Czynsz", amountGrosz: 120000 }, { entryId: "Prąd", amountGrosz: 6000 }] });
});

test("a refused new entry stays for correction, and the month waits until it is dealt with", async ({ page }) => {
  await open(page, (route) => route.fulfill({ status: 409 }));
  const popup = page.getByRole("dialog", { name: "Nowa pozycja budżetowa" });
  await page.getByRole("button", { name: "Nowa pozycja" }).click();
  await popup.getByLabel("Nazwa pozycji").fill("Poduszka");
  await choose(page, "Kwota", "Zmienna");
  await popup.getByRole("button", { name: "Dodaj", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Nie można dodać pozycji. Sprawdź, czy późniejsze miesiące nie są zamknięte.");
  await expect(trigger(page)).toBeDisabled();
  await page.getByRole("button", { name: "Wróć do edycji" }).click();
  await expect(trigger(page)).toBeEnabled();
  await page.getByRole("button", { name: "Nowa pozycja" }).click();
  await expect(popup.getByLabel("Nazwa pozycji")).toHaveValue("Poduszka");
  await expect(popup.getByRole("combobox", { name: "Kwota" })).toHaveText("Zmienna");
});

test.describe("a new entry's type", () => {
  const popup = (page: Page) => page.getByRole("dialog", { name: "Nowa pozycja budżetowa" });
  const entryType = (page: Page) => popup(page).getByRole("combobox", { name: "Typ" });
  const balance = (page: Page) => popup(page).getByRole("combobox", { name: "Saldo" });
  const add = (page: Page) => popup(page).getByRole("button", { name: "Dodaj", exact: true }).click();
  async function start(page: Page, name: string, type?: string) {
    await page.getByRole("button", { name: "Nowa pozycja" }).click();
    await popup(page).getByLabel("Nazwa pozycji").fill(name);
    if (type) await choose(page, "Typ", type);
    await choose(page, "Kwota", "Zmienna");
  }
  const sent = { direction: "expense", kind: "variable", defaultAmountGrosz: null };

  test("is an expense at first, and is one of three", async ({ page }) => {
    const mera = await open(page);
    await start(page, "Prezenty");
    await expect(entryType(page)).toHaveText("Wydatek");
    await expect(balance(page)).toHaveCount(0);
    await entryType(page).click();
    await expect(page.getByRole("option")).toHaveText(["Wpływ", "Wydatek", "Wpłata na saldo"]);
    await page.getByRole("option", { name: "Wydatek" }).click();
    await add(page);
    await settled(page);
    expect(mera.writes.map(({ body }) => body)).toEqual([{ ...sent, name: "Prezenty" }]);
  });

  test("that is a contribution needs its Saldo, offered as in the edit popup", async ({ page }) => {
    const mera = await open(page);
    await start(page, "Urlop", "Wpłata na saldo");
    await expect(balance(page)).toHaveText("Wybierz saldo");
    await expect(balance(page)).toHaveAccessibleDescription("Saldo obowiązuje od tego miesiąca.");
    await add(page);
    await expect(balance(page)).toHaveAccessibleDescription(/Wybierz saldo, na które trafia wpłata\.$/);
    await expect(balance(page)).toHaveAttribute("aria-invalid", "true");
    expect(mera.writes).toEqual([]);
    await balance(page).click();
    await expect(page.getByRole("option")).toHaveText(["Wakacje", "Portfel"]);
    await page.getByRole("option", { name: "Wakacje" }).click();
    await expect(balance(page)).not.toHaveAttribute("aria-invalid", "true");
    await add(page);
    await settled(page);
    expect(mera.writes.map(({ body }) => body)).toEqual([{ ...sent, name: "Urlop", destinationId: "Wakacje" }]);
    await expect(section(page, "Wpłaty na salda").getByRole("button", { name: /^Edytuj: / })).toHaveText(["Urlop"]);
    // The next one starts over.
    await start(page, "Prezenty");
    await expect(entryType(page)).toHaveText("Wydatek");
  });

  test("keeps the chosen Saldo while it changes, and sends it only for a contribution", async ({ page }) => {
    const mera = await open(page);
    await start(page, "Premia", "Wpłata na saldo");
    await choose(page, "Saldo", "Wakacje");
    for (const other of ["Wydatek", "Wpływ"]) {
      await choose(page, "Typ", other);
      await expect(balance(page)).toHaveCount(0);
      await choose(page, "Typ", "Wpłata na saldo");
      await expect(balance(page)).toHaveText("Wakacje");
    }
    await choose(page, "Typ", "Wpływ");
    await add(page);
    await settled(page);
    expect(mera.writes.map(({ body }) => body)).toEqual([{ ...sent, name: "Premia", direction: "income" }]);
  });

  test("can be an expense but no contribution when the balances can't be read", async ({ page }) => {
    const mera = await open(page);
    await page.route("**/api/months/*/snapshot", (route) => route.fulfill({ status: 500 }));
    await page.reload();
    await start(page, "Urlop", "Wpłata na saldo");
    await expect(popup(page).getByRole("alert")).toContainText("Nie udało się odczytać listy sald.");
    await expect(popup(page).getByRole("button", { name: "Ponownie odczytaj listę sald" })).toBeVisible();
    await add(page);
    await expect(popup(page)).toBeVisible();
    expect(mera.writes).toEqual([]);
    await choose(page, "Typ", "Wydatek");
    await add(page);
    await expect(nameOf(page, "Urlop")).toBeVisible();
    expect(mera.writes).toHaveLength(1);
  });

  test("says what to do when Salda has nothing for a contribution", async ({ page }) => {
    await open(page);
    await page.route("**/api/months/*/snapshot", (route) => route.fulfill({ json: {
      month: "2045-05", date: "2045-05-31", netWorthGrosz: 0, complete: true, missingItemIds: [], entries: [],
    } }));
    await page.reload();
    await start(page, "Urlop", "Wpłata na saldo");
    await expect(popup(page).getByText("Nie ma jeszcze salda, na które można wpłacać. Dodaj je najpierw w Saldach.")).toBeVisible();
    await expect(balance(page)).toHaveCount(0);
  });

  test("with a Saldo that Mera refuses stays in the popup, where the Saldo shows as inactive once Salda no longer has it", async ({ page }) => {
    const mera = await open(page, (route, _write, count) => count === 1 ? route.fulfill({ status: 409 }) : undefined);
    await start(page, "Urlop", "Wpłata na saldo");
    await choose(page, "Saldo", "Wakacje");
    await page.route("**/api/months/*/snapshot", (route) => route.fulfill({ json: {
      month: "2045-05", date: "2045-05-31", netWorthGrosz: 0, complete: true, missingItemIds: [],
      entries: [{ item: { id: "Portfel", name: "Portfel", kind: "cash", accountId: null, holdingIds: null }, amountGrosz: 0 }],
    } }));
    await add(page);
    await expect(page.getByRole("alert")).toContainText("Nie można dodać pozycji. Sprawdź, czy późniejsze miesiące nie są zamknięte i czy wybrane saldo jest nadal aktywne.");
    await page.getByRole("button", { name: "Wróć do edycji" }).click();
    await page.getByRole("button", { name: "Nowa pozycja" }).click();
    await expect(popup(page).getByLabel("Nazwa pozycji")).toHaveValue("Urlop");
    await expect(entryType(page)).toHaveText("Wpłata na saldo");
    await expect(balance(page)).toHaveText("Saldo nieaktywne w tym miesiącu");
    await choose(page, "Saldo", "Portfel");
    await add(page);
    await settled(page);
    expect(mera.writes.at(-1)?.body).toMatchObject({ name: "Urlop", destinationId: "Portfel" });
  });
});

test("an entry that can't be deleted or moved stays, and the screen says why", async ({ page }) => {
  const finished = { status: 409, json: { status: 409, errors: [{ message: "refused", value: { reason: "month-finished", month: "2045-07" } }] } };
  const mera = await open(page, (route, _write, count) => route.fulfill(count === 1 ? finished : { status: 409 }));
  await retire(page, "Paliwo");
  await expect(page.getByRole("alert")).toContainText(/Najpierw otwórz ponownie: lipiec 2045\./i);
  await page.getByRole("button", { name: "Wróć do edycji" }).click();
  await retire(page, "Paliwo");
  await expect(page.getByRole("alert")).toContainText("Nie można usunąć pozycji. Sprawdź, czy późniejsze miesiące nie mają jej kwot.");
  await expect(rowOf(page, "Paliwo")).toBeVisible();

  const announced = page.locator("[id^=DndLiveRegion]").filter({ hasText: "Jedzenie" });
  await page.getByRole("button", { name: "Przesuń: Jedzenie" }).focus();
  await page.keyboard.press("Space");
  await expect(announced).toHaveText("Podniesiono Jedzenie.");
  await expect(async () => {
    await page.keyboard.press("ArrowDown");
    await expect(announced).toHaveText("Jedzenie: 2. miejsce z 2.", { timeout: 1000 });
  }).toPass({ timeout: 10_000 });
  await page.keyboard.press("Space");
  await expect(page.getByRole("alert")).toContainText("Nie można zmienić kolejności.");
  expect(mera.sent()).toEqual(["budget/Paliwo", "budget/Paliwo", "budget-entry-order"]);
  await expect(page.getByRole("region", { name: "Wydatki", exact: true }).getByRole("button", { name: /^Edytuj: / })).toHaveText(["Jedzenie", "Paliwo"]);
});

test("offers another try when the budget can't be read, and says when the month has nothing", async ({ page }) => {
  let calls = 0;
  await open(page, undefined, []);
  await page.route("**/api/months/*/budget", (route) => calls++ === 0 ? route.fulfill({ status: 500 }) : route.fallback());
  await page.reload();
  await expect(page.getByRole("alert")).toContainText("Nie udało się odczytać budżetu. Sprawdź połączenie z Merą.");
  await page.getByRole("button", { name: "Spróbuj ponownie" }).click();
  await expect(page.getByText("Brak pozycji w tym miesiącu.")).toBeVisible();
});
