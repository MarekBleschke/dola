import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";
import { choose, openMonth } from "./budget-page";

// What Back and Forward do. Mera's answers are the tests' own, as the tests refuse, hold and
// lose them. The service worker would send the requests past page.route.
test.use({ serviceWorkers: "block" });
// Every answer is a test's own, so the tests can run side by side.
test.describe.configure({ mode: "parallel" });

const title = (page: Page) => page.getByRole("heading", { level: 1 });
const menuLink = (page: Page, name: string) => page.getByRole("navigation", { name: "Widok" }).getByRole("link", { name, exact: true });
const monthButton = (page: Page) => page.getByRole("button", { name: /^Wybierz miesiąc,/ });

const snapshotTitle = "Salda na koniec miesiąca";

// Salda with one item, Portfel, whose deletion the next month's finished budget prevents.
async function routeSalda(page: Page) {
  const reads: string[] = [];
  await page.route("**/api/months/*/status", (route) => route.fulfill({ json: { month: "2046-05", status: "open" } }));
  await page.route("**/api/months/*/snapshot", (route) => {
    const month = route.request().url().split("/").at(-2) ?? "";
    reads.push(month);
    return route.fulfill({ json: {
      month, date: `${month}-28`, netWorthGrosz: 0, complete: true, missingItemIds: [],
      entries: [{ item: { id: "portfel", name: "Portfel", kind: "cash", activeFrom: "2046-01" }, amountGrosz: 1000 }],
    } });
  });
  return reads;
}

test("Back and Forward go through the screens, in the month each was left in", { tag: "@desktop" }, async ({ page }) => {
  await page.goto("/?miesiac=2046-05");
  await menuLink(page, "Salda").click();
  await expect(title(page)).toHaveText(snapshotTitle);
  // Neither another month nor the current screen's link adds a step.
  await openMonth(page, "Kwiecień");
  await page.getByRole("button", { name: "Następny miesiąc, Maj 2046" }).click();
  await page.getByRole("button", { name: "Następny miesiąc, Czerwiec 2046" }).click();
  await expect(page).toHaveURL("/?miesiac=2046-06&widok=salda");
  await menuLink(page, "Salda").click();
  await menuLink(page, "FWN").click();
  await page.getByRole("button", { name: "Następny rok, 2047" }).click();
  await expect(page).toHaveURL("/?miesiac=2047-06&widok=fwn");

  await page.goBack();
  await expect(title(page)).toHaveText(snapshotTitle);
  await expect(page).toHaveURL("/?miesiac=2046-06&widok=salda");
  await expect(monthButton(page)).toHaveText(/Czerwiec 2046$/);
  await page.goBack();
  await expect(title(page)).toHaveText("Budżet");
  await expect(page).toHaveURL("/?miesiac=2046-05");
  await expect(monthButton(page)).toHaveText(/Maj 2046$/);
  await page.goForward();
  await expect(monthButton(page)).toHaveText(/Czerwiec 2046$/);
  await page.goForward();
  await expect(title(page)).toHaveText("Plan roczny FWN");
  await expect(page.getByRole("heading", { level: 2 })).toHaveText("Rok 2047");
});

test("Back returns from one of Salda's links to another screen or month", async ({ page }) => {
  const reads = await routeSalda(page);
  await page.route("**/api/snapshot-items/portfel/**", (route) => route.fulfill({ status: 409, json: {
    status: 409, errors: [{ kind: "finished-month", month: "2046-07" }, { kind: "transaction", month: "2046-08" }].map((value) => ({ message: "in use", value })),
  } }));
  const address = "/?miesiac=2046-05&widok=salda";
  await page.goto(address);
  for (const { link, to } of [{ link: "Budżet · 2046-07", to: "/?miesiac=2046-07" }, { link: "Salda · 2046-08", to: "/?widok=salda&miesiac=2046-08" }]) {
    await page.getByRole("button", { name: "Edytuj: Portfel" }).click();
    await page.getByRole("button", { name: "Usuń", exact: true }).click();
    await page.getByRole("button", { name: "Tak, usuń: Portfel" }).click();
    await page.getByRole("link", { name: link }).click();
    await expect(page).toHaveURL(to);
    await page.goBack();
    await expect(page).toHaveURL(address);
    await expect(title(page)).toHaveText(snapshotTitle);
    await expect(monthButton(page)).toHaveText(/Maj 2046$/);
    await expect(page.getByRole("button", { name: "Saldo: Portfel" })).toBeVisible();
  }
  expect(reads.at(-1)).toBe("2046-05");
});

test.describe("with an unsaved amount on Budżet, opened from Salda", () => {
  const address = "/?miesiac=2046-05";
  const value = (page: Page) => page.getByRole("button", { name: "Kwota wykonania: Prąd" });
  const field = (page: Page) => page.getByRole("textbox", { name: "Kwota wykonania: Prąd", exact: true });
  const notice = (page: Page) => page.getByText("Zmiana nie jest jeszcze zapisana, więc zostajesz na tym ekranie.");
  const leave = (page: Page) => page.getByText("Możesz już opuścić ekran.");

  // Opens the screen and types, without leaving the field. answer is Mera's to each save.
  async function type(page: Page, text: string, answer: (route: Route) => Promise<unknown>) {
    const saved: unknown[] = [];
    await routeSalda(page);
    await page.route("**/api/months/*/budget", (route) => route.fulfill({ json: { month: "2046-05", entries: [{
      id: "prad", name: "Prąd", direction: "expense", kind: "variable", defaultAmountGrosz: null, plannedOverrideGrosz: null, plannedAmountGrosz: null,
      recordedAmountGrosz: 1000, type: "expense",
    }] } }));
    await page.route("**/api/months/*/budget/prad/recorded-amount", (route) => {
      saved.push(route.request().postDataJSON());
      return answer(route);
    });
    await page.goto("/?miesiac=2046-05&widok=salda");
    await menuLink(page, "Budżet").click();
    await value(page).click();
    await field(page).fill(text);
    return saved;
  }

  async function expectStayed(page: Page) {
    await expect(notice(page)).toBeInViewport();
    await expect(page).toHaveURL(address);
    await expect(title(page)).toHaveText("Budżet");
    await expect(value(page)).toHaveText(/\s15,25 zł$/);
  }

  test("Back saves what an open field holds, and the next press leaves", async ({ page }) => {
    let finish = () => {};
    const held = new Promise<void>((resolve) => { finish = resolve; });
    const saved = await type(page, "15,25", (route) => held.then(() => route.fulfill({ status: 204 })));
    await page.goBack();
    await expectStayed(page);
    expect(saved).toEqual([{ recordedAmountGrosz: 1525 }]);
    // While the save runs, as many times as it is pressed.
    await page.goBack();
    await expectStayed(page);

    finish();
    await expect(leave(page)).toBeVisible();
    await expect(notice(page)).toHaveCount(0);
    await expect(title(page)).toHaveText("Budżet");
    await page.goBack();
    await expect(title(page)).toHaveText(snapshotTitle);
    await expect(page).toHaveURL("/?miesiac=2046-05&widok=salda");
    await expect(leave(page)).toHaveCount(0);
    expect(saved).toHaveLength(1);
  });

  test("Forward is held back too", async ({ page }) => {
    await type(page, "15,25", (route) => route.fulfill({ status: 409 }));
    await page.keyboard.press("Escape");
    await menuLink(page, "Opłaty").click();
    await page.goBack();
    await value(page).click();
    await field(page).fill("15,25");
    await page.goForward();
    await expectStayed(page);
  });

  test("Back stays with a save that isn't confirmed, and with one that waits to be sent again", async ({ page }) => {
    let isOffline = true;
    await page.route("**/api/saves/*", (route) => isOffline ? route.abort() : route.fulfill({ json: { applied: false } }));
    await type(page, "15,25", (route) => route.abort());
    await page.keyboard.press("Enter");
    await expect(page.getByText("Zapis niepotwierdzony.", { exact: false })).toBeVisible();
    await page.goBack();
    await expectStayed(page);

    isOffline = false;
    await page.getByRole("button", { name: "Sprawdź zapis" }).click();
    await expect(page.getByRole("button", { name: "Ponów zapis" })).toBeVisible();
    // The message goes with the next press on the screen.
    await expect(notice(page)).toHaveCount(0);
    await page.goBack();
    await expectStayed(page);
  });

  test("Back stays with a refused amount until it is given up", async ({ page }) => {
    await type(page, "15,25", (route) => route.fulfill({ status: 409 }));
    await page.keyboard.press("Enter");
    const giveUp = page.getByRole("button", { name: "Porzuć zmianę" });
    await expect(giveUp).toBeVisible();
    await page.goBack();
    await expectStayed(page);
    await giveUp.click();
    await expect(menuLink(page, "FWN")).toBeEnabled();
    await page.goBack();
    await expect(title(page)).toHaveText(snapshotTitle);
  });

  test("Back drops a wrong text and leaves", async ({ page }) => {
    const saved = await type(page, "15x", (route) => route.fulfill({ status: 204 }));
    await page.goBack();
    await expect(title(page)).toHaveText(snapshotTitle);
    await page.goForward();
    await expect(value(page)).toHaveText(/\s10,00 zł$/);
    expect(saved).toEqual([]);
  });

  test("closing the tab warns while a change is unsaved, typed but not left included", async ({ page }) => {
    await type(page, "15,25", (route) => route.fulfill({ status: 409 }));
    for (const step of ["an open field", "a refused amount"]) {
      await test.step(step, async () => {
        const asked = page.waitForEvent("dialog");
        await page.close({ runBeforeUnload: true });
        const dialog = await asked;
        expect(dialog.type()).toBe("beforeunload");
        await dialog.dismiss();
        await expect(page.getByRole("button", { name: "Porzuć zmianę" })).toBeVisible();
      });
    }
  });

  for (const [what, text] of [["nothing changed", "10,00"], ["only a wrong text", "15x"]] as const) {
    test(`closing the tab doesn't warn with ${what}`, async ({ page }) => {
      await type(page, text, (route) => route.fulfill({ status: 204 }));
      const dialogs: string[] = [];
      page.on("dialog", (dialog) => {
        dialogs.push(dialog.type());
        void dialog.accept();
      });
      const closed = page.waitForEvent("close");
      await page.close({ runBeforeUnload: true });
      await closed;
      expect(dialogs).toEqual([]);
    });
  }
});

test.describe("with a popup open", () => {
  const address = "/?miesiac=2046-05&widok=salda";
  const add = (page: Page) => page.getByRole("button", { name: "Nowa pozycja", exact: true });
  const popup = (page: Page) => page.getByRole("dialog", { name: "Nowa pozycja zestawienia" });
  // How many popups the current step is for. Mera leaves the step of a closed one in its own time.
  const popupSteps = (page: Page) => page.evaluate(() => (history.state as { usr?: { popups?: number } } | null)?.usr?.popups ?? 0);

  test("Back closes it on the first screen opened, as its own close button does", async ({ page }) => {
    await routeSalda(page);
    await page.goto(address);
    for (const name of ["Portfel 2", "Portfel 3"]) {
      await add(page).click();
      await popup(page).getByLabel("Nazwa konta").fill(name);
      await page.goBack();
      await expect(popup(page)).toHaveCount(0);
      await expect(add(page)).toBeFocused();
      await expect(page).toHaveURL(address);
      // What was typed to add something outlives the popup.
      await add(page).click();
      await expect(popup(page).getByLabel("Nazwa konta")).toHaveValue(name);
      await popup(page).getByRole("button", { name: "Zamknij" }).click();
      await expect(popup(page)).toHaveCount(0);
    }
    // No step is left behind, so the next Back leaves Mera.
    await page.goBack();
    await expect(page).toHaveURL("about:blank");
  });

  test("closing it with its own controls leaves no step behind", async ({ page }) => {
    await routeSalda(page);
    await page.route("**/api/snapshot-items/*", (route) => route.fulfill({ status: 204 }));
    await page.goto("/?miesiac=2046-05");
    await menuLink(page, "Salda").click();
    await add(page).click();
    await popup(page).getByRole("button", { name: "Anuluj" }).click();
    await add(page).click();
    await page.keyboard.press("Escape");
    await add(page).click();
    await popup(page).getByLabel("Nazwa konta").fill("Konto");
    await popup(page).getByRole("button", { name: "Dodaj", exact: true }).click();
    await expect(popup(page)).toHaveCount(0);
    await expect(menuLink(page, "Budżet")).toBeEnabled();
    await page.goBack();
    await expect(title(page)).toHaveText("Budżet");
    // Forward passes over them too.
    await page.goForward();
    await expect(title(page)).toHaveText(snapshotTitle);
    await page.goBack();
    await expect(title(page)).toHaveText("Budżet");
  });

  test("Forward onto the step of a closed popup leaves the user where they were", async ({ page }) => {
    await routeSalda(page);
    await page.goto("/?miesiac=2046-05");
    await menuLink(page, "Salda").click();
    await add(page).click();
    await popup(page).getByRole("button", { name: "Zamknij" }).click();
    await expect(popup(page)).toHaveCount(0);
    await expect.poll(() => popupSteps(page)).toBe(0);
    // As many times as it is pressed.
    for (let press = 0; press < 2; press++) {
      await page.goForward();
      await expect.poll(() => popupSteps(page)).toBe(0);
      await expect(popup(page)).toHaveCount(0);
      await expect(page).toHaveURL(address);
    }
    // A popup can still be opened there, and closed with Back.
    await add(page).click();
    await expect(popup(page)).toBeVisible();
    await page.goBack();
    await expect(popup(page)).toHaveCount(0);
    await page.goBack();
    await expect(title(page)).toHaveText("Budżet");
  });

  test("a popup opened just as Forward lands on the step of a closed one closes with Back", async ({ page }) => {
    await routeSalda(page);
    await page.goto("/?miesiac=2046-05");
    await menuLink(page, "Salda").click();
    await add(page).click();
    await popup(page).getByRole("button", { name: "Zamknij" }).click();
    await expect(popup(page)).toHaveCount(0);
    await expect.poll(() => popupSteps(page)).toBe(0);
    await add(page).evaluate((button: HTMLElement) => {
      addEventListener("popstate", () => button.click(), { once: true });
      history.forward();
    });
    await expect(popup(page)).toBeVisible();
    await expect.poll(() => popupSteps(page)).toBe(1);
    await page.goBack();
    await expect(popup(page)).toHaveCount(0);
    await expect(page).toHaveURL(address);
    await page.goBack();
    await expect(title(page)).toHaveText("Budżet");
  });

  test("Back closes the month picker, and only the top one of two popups", async ({ page }) => {
    await routeSalda(page);
    const picker = page.getByRole("dialog", { name: "Wybierz miesiąc" });
    await page.goto("/?miesiac=2046-05");
    await menuLink(page, "Salda").click();
    await monthButton(page).click();
    await page.goBack();
    await expect(picker).toHaveCount(0);
    await expect(title(page)).toHaveText(snapshotTitle);

    await add(page).click();
    await choose(page, "Rodzaj pozycji", "Skarbonka");
    await popup(page).getByLabel("Nazwa pozycji").fill("Rower");
    await popup(page).getByRole("button", { name: /^Miesiąc docelowy / }).click();
    await expect(picker).toBeVisible();
    await page.goBack();
    await expect(picker).toHaveCount(0);
    await expect(popup(page).getByLabel("Nazwa pozycji")).toHaveValue("Rower");
    await page.goBack();
    await expect(popup(page)).toHaveCount(0);
    await expect(title(page)).toHaveText(snapshotTitle);
    await page.goBack();
    await expect(title(page)).toHaveText("Budżet");
  });

  test("Back by several steps at once closes it and stays", async ({ page }) => {
    await routeSalda(page);
    await page.goto("/?miesiac=2046-05");
    await menuLink(page, "Salda").click();
    await add(page).click();
    await expect(popup(page)).toBeVisible();
    await page.evaluate(() => history.go(-2));
    await expect(popup(page)).toHaveCount(0);
    await expect(page).toHaveURL(address);
    await expect(title(page)).toHaveText(snapshotTitle);
    await page.goBack();
    await expect(title(page)).toHaveText("Budżet");
  });

  test("reloading with it open leaves no step behind", async ({ page }) => {
    await routeSalda(page);
    await page.goto("/?miesiac=2046-05");
    await menuLink(page, "Salda").click();
    await add(page).click();
    await expect(popup(page)).toBeVisible();
    await page.reload();
    await expect(add(page)).toBeVisible();
    await page.goBack();
    await expect(title(page)).toHaveText("Budżet");
  });

  test("Back closes it while an amount saves, and is held back only afterwards", async ({ page }) => {
    await page.route("**/api/months/*/status", (route) => route.fulfill({ json: { month: "2046-05", status: "open" } }));
    await page.route("**/recorded-amount", () => new Promise(() => {}));
    await page.goto("/?miesiac=2046-05&widok=salda");
    await menuLink(page, "Budżet").click();
    const amount = page.getByRole("button", { name: "Kwota wykonania: Kwota miesięczna" });
    await amount.click();
    await page.getByRole("textbox", { name: "Kwota wykonania: Kwota miesięczna", exact: true }).fill("7");
    await page.keyboard.press("Enter");
    await add(page).click();
    const entry = page.getByRole("dialog", { name: "Nowa pozycja budżetowa" });
    await expect(entry).toBeVisible();
    await page.goBack();
    await expect(entry).toHaveCount(0);
    await expect(page.getByText("Zmiana nie jest jeszcze zapisana", { exact: false })).toHaveCount(0);
    await page.goBack();
    await expect(page.getByText("Zmiana nie jest jeszcze zapisana", { exact: false })).toBeVisible();
    await expect(title(page)).toHaveText("Budżet");
    await expect(amount).toHaveText(/\s7,00 zł$/);
  });
});
