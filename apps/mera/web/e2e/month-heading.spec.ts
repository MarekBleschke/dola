import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";

// The month picker, the lock and the messages above Budżet and Salda. Mera's answers are
// the tests' own, so no month is really finished.
test.use({ serviceWorkers: "block" });
// Every answer is a test's own, so the tests can run side by side.
test.describe.configure({ mode: "parallel" });

const trigger = (page: Page) => page.getByRole("button", { name: /^Wybierz miesiąc,/ });
const calendar = (page: Page) => page.getByRole("dialog", { name: "Wybierz miesiąc" });
const finish = (page: Page) => page.getByRole("button", { name: "Zamknij miesiąc" });
const reopen = (page: Page) => page.getByRole("button", { name: "Otwórz miesiąc ponownie" });
const salda = "/?miesiac=2045-05&widok=salda";

type Status = { status: "open" | "finished"; blockers?: object[]; coverageReview?: object; uncheckedBalances?: object[] };

// Answers for the month's status and its balances. change decides what finishing or reopening does.
async function open(page: Page, address: string, change?: (route: Route, body: { status: Status["status"] }) => Promise<unknown>) {
  const state: Status = { status: "open" };
  await page.route("**/api/months/*/status", (route) => {
    if (route.request().method() === "GET") return route.fulfill({ json: { month: "2045-05", ...state } });
    const body = route.request().postDataJSON() as { status: Status["status"] };
    if (change) return change(route, body);
    state.status = body.status;
    return route.fulfill({ json: { month: "2045-05", ...state } });
  });
  const reads: string[] = [];
  await page.route("**/api/months/*/snapshot", (route) => {
    const month = route.request().url().split("/").at(-2) ?? "";
    reads.push(month);
    return route.fulfill({ json: { month, date: `${month}-28`, entries: [], netWorthGrosz: 0, complete: true, missingItemIds: [] } });
  });
  await page.goto(address);
  return { state, reads };
}

test("the picker opens another month of a typed year, and returns the focus", { tag: "@desktop" }, async ({ page }) => {
  const { reads } = await open(page, salda);
  await expect(trigger(page)).toHaveText(/Maj 2045$/);
  await trigger(page).click();
  const year = calendar(page).getByRole("textbox", { name: "Rok" });
  await expect(year).toHaveValue("2045");
  await expect(calendar(page).getByRole("button", { pressed: true })).toHaveText("Maj");
  await calendar(page).getByRole("button", { name: "Poprzedni rok" }).click();
  await expect(year).toHaveValue("2044");
  // The month on the screen is chosen only in its own year.
  await expect(calendar(page).getByRole("button", { pressed: true })).toHaveCount(0);
  await year.fill("1999");
  await calendar(page).getByRole("button", { name: "Październik" }).click();
  await expect(calendar(page)).toHaveCount(0);
  await expect(trigger(page)).toHaveText(/Październik 1999$/);
  await expect(trigger(page)).toBeFocused();
  expect(new URL(page.url()).searchParams.get("miesiac")).toBe("1999-10");
  await expect.poll(() => reads.at(-1)).toBe("1999-10");

  // Choosing the month that is shown reads it again.
  const before = reads.length;
  await trigger(page).click();
  await calendar(page).getByRole("button", { name: "Październik" }).click();
  await expect.poll(() => reads.length).toBeGreaterThan(before);
});

test("the picker offers no month while the year is wrong, and stops at the first and last year", async ({ page }) => {
  await open(page, salda);
  await trigger(page).click();
  const year = calendar(page).getByRole("textbox", { name: "Rok" });
  for (const wrong of ["0", "20x5", "10000"]) {
    await year.fill(wrong);
    await expect(year).toHaveAccessibleDescription("Wpisz rok od 1 do 9999.");
    await expect(calendar(page).getByRole("button", { name: "Maj" })).toBeDisabled();
    await expect(calendar(page).getByRole("button", { name: "Następny rok" })).toBeDisabled();
  }
  await year.fill("1");
  await expect(calendar(page).getByRole("button", { name: "Poprzedni rok" })).toBeDisabled();
  await expect(calendar(page).getByRole("button", { name: "Maj" })).toBeEnabled();
  await year.fill("9999");
  await expect(calendar(page).getByRole("button", { name: "Następny rok" })).toBeDisabled();
  // A tap outside keeps it open, and Escape closes it without a change.
  await page.mouse.click(5, 5);
  await expect(calendar(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(calendar(page)).toHaveCount(0);
  await expect(trigger(page)).toHaveText(/Maj 2045$/);
});

for (const [screen, address] of [["Budżet", "/?miesiac=2045-05"], ["Salda", salda]] as const) {
  test(`finishing a month on ${screen} names what is missing, asks about a shortfall, and can be undone`, async ({ page }) => {
    const answers: ((route: Route) => Promise<unknown>)[] = [];
    const sent: object[] = [];
    await open(page, address, (route, body) => {
      sent.push(body);
      return answers.shift()?.(route) ?? route.abort();
    });
    answers.push((route) => route.fulfill({
      status: 409, json: {
        month: "2045-05", status: "open", blockers: [
          { kind: "budget-amount", id: "a", name: "Prąd" },
          { kind: "budget-amount", id: "b", name: "Wpłata na wakacje" },
          { kind: "missing-balance", id: "c", name: "Portfel" },
        ],
      },
    }));
    await finish(page).click();
    const missing = page.getByRole("alert").filter({ hasText: "Uzupełnij dane przed zamknięciem miesiąca." });
    await expect(missing.getByRole("listitem")).toHaveText([
      "Brak kwoty wykonania: Prąd", "Brak kwoty wykonania: Wpłata na wakacje", "Brak salda: Portfel",
    ]);
    // They stay on the way to the other screen, where the rest is.
    await page.getByRole("link", { name: screen === "Salda" ? "Budżet" : "Salda", exact: true }).click();
    await expect(missing).toBeVisible();

    answers.push((route) => route.fulfill({
      status: 409, json: { month: "2045-05", status: "open", coverageReview: { token: "f".repeat(64), shortageGrosz: 20000, affectedNames: ["Wakacje", "Auto"] } },
    }));
    await finish(page).click();
    const shortfall = page.getByRole("alert").filter({ hasText: /^Brakuje 200,00\s+zł na skarbonki: Wakacje, Auto\./ });
    await expect(shortfall).toBeVisible();
    await expect(missing).toHaveCount(0);

    answers.push((route) => route.fulfill({ json: { month: "2045-05", status: "finished" } }));
    await shortfall.getByRole("button", { name: "Potwierdź niedobór i zamknij miesiąc" }).click();
    await expect(page.getByRole("status").filter({ hasText: "Miesiąc zamknięty" })).toBeAttached();
    await expect(shortfall).toHaveCount(0);
    answers.push((route) => route.fulfill({ json: { month: "2045-05", status: "open" } }));
    await reopen(page).click();
    await expect(finish(page)).toBeVisible();
    expect(sent).toEqual([
      { status: "finished" }, { status: "finished" }, { status: "finished", coverageReviewToken: "f".repeat(64) }, { status: "open" },
    ]);
  });
}

for (const [asked, more, confirm, review] of [
  ["unchecked balances", {}, "Zamknij mimo to", {}],
  ["unchecked balances and a shortfall together", { coverageReview: { token: "f".repeat(64), shortageGrosz: 20000, affectedNames: ["Wakacje"] } },
    "Potwierdź niedobór i zamknij miesiąc", { coverageReviewToken: "f".repeat(64) }],
] as const) {
  test(`finishing a month asks about ${asked}, and the user can go back`, async ({ page }) => {
    const sent: object[] = [];
    await open(page, salda, (route, body) => {
      sent.push(body);
      return "uncheckedItemIds" in body ? route.fulfill({ json: { month: "2045-05", status: "finished" } })
        : route.fulfill({ status: 409, json: { month: "2045-05", status: "open", uncheckedBalances: [{ id: "a", name: "Konto" }, { id: "b", name: "Kredyt" }], ...more } });
    });
    const question = page.getByRole("alert").filter({ hasText: "Salda niesprawdzone w tym miesiącu:" });
    await finish(page).click();
    await expect(question).toHaveCount(1);
    await expect(page.getByRole("alert")).toHaveCount(1);
    await expect(question.getByRole("listitem")).toHaveText(["Konto", "Kredyt"]);
    await expect(question).toContainText("wybierz „Saldo się zgadza”");
    await expect(question.getByText(/^Brakuje 200,00\s+zł na skarbonki: Wakacje\.$/)).toHaveCount("coverageReview" in more ? 1 : 0);
    // Amber alone, as unchecked balances block nothing.
    await expect(question.locator(".text-ui-caution")).toHaveCount("coverageReview" in more ? 0 : 1);
    await question.getByRole("button", { name: "Wróć" }).click();
    await expect(question).toHaveCount(0);
    await finish(page).click();
    await question.getByRole("button", { name: confirm }).click();
    await expect(reopen(page)).toBeVisible();
    await expect(question).toHaveCount(0);
    expect(sent).toEqual([{ status: "finished" }, { status: "finished" }, { status: "finished", uncheckedItemIds: ["a", "b"], ...review }]);
  });
}

test("a change of the lock that fails is checked, and a lost answer isn't asked for again", async ({ page }) => {
  const { state } = await open(page, salda, (route) => route.fulfill({ status: 500 }));
  await finish(page).click();
  await expect(page.getByRole("alert")).toHaveText("Nie udało się zmienić stanu miesiąca. Spróbuj ponownie.");
  await expect(finish(page)).toBeEnabled();
  // Mera finished it, and only the answer was lost.
  state.status = "finished";
  await finish(page).click();
  await expect(reopen(page)).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("nothing else can be done while the lock changes", async ({ page }) => {
  let release = () => {};
  const released = new Promise<void>((resolve) => { release = resolve; });
  await open(page, salda, (route) => released.then(() => route.fulfill({ json: { month: "2045-05", status: "finished" } })));
  await finish(page).click();
  await expect(trigger(page)).toBeDisabled();
  await expect(page.getByRole("button", { name: "Poprzedni miesiąc, Kwiecień 2045" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Następny miesiąc, Czerwiec 2045" })).toBeDisabled();
  await expect(page.getByRole("link", { name: "Budżet", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Nowa pozycja" }).click({ timeout: 500, trial: true })).rejects.toThrow();
  release();
  await expect(reopen(page)).toBeVisible();
  await expect(trigger(page)).toBeEnabled();
});

test("offers another try when the month's status can't be read", async ({ page }) => {
  let calls = 0;
  await page.route("**/api/months/2045-05/status", (route) => calls++ === 0
    ? route.fulfill({ status: 500 }) : route.fulfill({ json: { month: "2045-05", status: "open" } }));
  await page.goto(salda);
  await expect(page.getByRole("alert")).toContainText("Nie udało się sprawdzić stanu miesiąca.");
  await expect(finish(page)).toHaveCount(0);
  await expect(page.getByRole("region")).toHaveCount(0);
  await page.getByRole("button", { name: "Sprawdź stan miesiąca" }).click();
  await expect(finish(page)).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
});

for (const [screen, address] of [["Budżet", "/?miesiac=2045-12"], ["Salda", "/?miesiac=2045-12&widok=salda"]] as const) {
  test(`the arrows on ${screen} open the month before and after, across years`, async ({ page }) => {
    await open(page, address);
    await page.getByRole("button", { name: "Następny miesiąc, Styczeń 2046" }).click();
    await expect(trigger(page)).toHaveText(/Styczeń 2046$/);
    await expect(page).toHaveURL(address.replace("2045-12", "2046-01"));
    // The heading is the month alone, without the arrows.
    await expect(page.getByRole("heading", { level: 2, name: "Wybierz miesiąc, Styczeń 2046", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "Poprzedni miesiąc, Grudzień 2045" }).click();
    await page.getByRole("button", { name: "Poprzedni miesiąc, Listopad 2045" }).click();
    await expect(trigger(page)).toHaveText(/Listopad 2045$/);
    await expect(finish(page)).toBeEnabled();
  });
}

test("the arrows and the lock share the month's line on a phone, and stay in place", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 });
  await open(page, "/?miesiac=2045-05&widok=salda");
  const places = () => Promise.all([page.getByRole("button", { name: /^Poprzedni miesiąc,/ }), page.getByRole("button", { name: /^Następny miesiąc,/ }), finish(page)]
    .map((button) => button.boundingBox()));
  await expect(finish(page)).toBeVisible();
  const before = await places();
  expect(new Set(before.map((place) => place?.y)).size).toBe(1);
  for (const month of ["Czerwiec", "Lipiec", "Sierpień", "Wrzesień", "Październik"]) {
    await page.getByRole("button", { name: `Następny miesiąc, ${month} 2045` }).click();
    await expect(finish(page)).toBeVisible();
    expect(await places()).toEqual(before);
  }
});
