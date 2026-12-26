import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";
import { openMonth } from "./budget-page";

// When each screen reads its data, and what it shows meanwhile. Mera's answers are the tests'
// own, as the tests count, hold and fail them.
test.use({ serviceWorkers: "block" });
// Every answer is a test's own, so the tests can run side by side.
test.describe.configure({ mode: "parallel" });

const menuLink = (page: Page, name: string) => page.getByRole("navigation", { name: "Widok" }).getByRole("link", { name, exact: true });
const valueOf = (page: Page) => page.getByRole("button", { name: "Saldo: Portfel" });

const answers: [RegExp, (path: string) => object][] = [
  [/\/status$/, () => ({ month: "2045-05", status: "open" })],
  [/\/budget$/, (path) => ({ month: path.split("/")[3], entries: [] })],
  [/\/api\/fwn\//, (path) => ({
    year: Number(path.split("/").at(-1)), recurringExpenses: [], oneOffExpenses: [], annualCostsGrosz: 0, suggestedMonthlyGrosz: 0, recurringInPreviousYear: false,
  })],
  [/\/api\/bills$/, () => ({ month: "2045-05", bills: [], monthlyProvisionGrosz: 0, chargesThisMonthGrosz: 0, manualChargesThisMonthGrosz: 0 })],
];

// Every read that reaches Mera. onRead can answer one differently.
async function open(page: Page, address: string) {
  const state = {
    grosz: 100, reads: [] as string[], onRead: undefined as ((route: Route, path: string) => Promise<unknown> | undefined) | undefined,
    // What the reads of Salda wait for.
    holdSnapshot: undefined as Promise<void> | undefined,
  };
  await page.route("**/api/**", async (route) => {
    const { pathname } = new URL(route.request().url());
    state.reads.push(pathname);
    const answered = state.onRead?.(route, pathname);
    if (answered) return answered;
    if (pathname.endsWith("/snapshot")) {
      await state.holdSnapshot;
      return route.fulfill({ json: {
        month: pathname.split("/")[3], date: "2045-05-31", netWorthGrosz: 0, complete: true, missingItemIds: [],
        entries: [{ item: { id: "portfel", name: "Portfel", kind: "cash" }, amountGrosz: state.grosz }],
      } });
    }
    return route.fulfill({ json: answers.find(([path]) => path.test(pathname))?.[1](pathname) });
  });
  await page.goto(address);
  return state;
}

const screens = [
  { name: "Budżet", address: "/?miesiac=2045-05", path: "/api/months/2045-05/budget", shown: "Brak pozycji w tym miesiącu.", failure: "Nie udało się odczytać budżetu." },
  { name: "Salda", address: "/?miesiac=2045-05&widok=salda", path: "/api/months/2045-05/snapshot", shown: "Gotówka", failure: "Nie udało się odczytać sald." },
  { name: "FWN", address: "/?miesiac=2045-05&widok=fwn", path: "/api/fwn/2045", shown: "Brak kosztów w 2045.", failure: "Nie udało się odczytać planu FWN." },
  { name: "Opłaty", address: "/?widok=oplaty", path: "/api/bills", shown: "Brak opłat.", failure: "Nie udało się odczytać opłat." },
  { name: "the month's status", address: "/?miesiac=2045-05&widok=salda", path: "/api/months/2045-05/status", shown: "Gotówka", failure: "Nie udało się sprawdzić stanu miesiąca." },
];

for (const { name, address, path, shown, failure } of screens) {
  test(`${name}: a failed read is sent once, and neither the focus nor a new connection reads again`, async ({ page, context }) => {
    await page.clock.install();
    let isDown = true;
    const state = await open(page, "about:blank");
    state.onRead = (route, asked) => isDown && asked === path ? route.fulfill({ status: 500 }) : undefined;
    await page.goto(address);
    await expect(page.getByRole("alert")).toContainText(failure);

    const comeBack = async () => {
      for (const visibility of ["hidden", "visible"]) {
        await page.evaluate((value) => {
          Object.defineProperty(document, "visibilityState", { value, configurable: true });
          document.dispatchEvent(new Event("visibilitychange", { bubbles: true }));
        }, visibility);
      }
      await page.evaluate(() => window.dispatchEvent(new Event("focus")));
      await context.setOffline(true);
      await context.setOffline(false);
      // Longer than React Query waits before it tries again.
      await page.clock.runFor(60_000);
    };
    await comeBack();
    expect(state.reads.filter((each) => each === path)).toHaveLength(1);

    isDown = false;
    await page.getByRole("button", { name: /^(Spróbuj ponownie|Sprawdź stan miesiąca)$/ }).click();
    await expect(page.getByText(shown).first()).toBeVisible();
    await expect(page.getByRole("alert")).toHaveCount(0);
    await comeBack();
    expect(state.reads.filter((each) => each === path)).toHaveLength(2);
  });
}

test("a screen or month opened again reads its data again and shows none of the old meanwhile", async ({ page }) => {
  // Budżet reads the same balances, so Mera's older answer is there when Salda opens.
  const state = await open(page, "/?miesiac=2045-05");
  const snapshot = "/api/months/2045-05/snapshot";
  await expect.poll(() => state.reads).toContain(snapshot);
  await expect(page.getByText("Brak pozycji w tym miesiącu.")).toBeVisible();
  const steps: [() => Promise<void>, number][] = [
    [() => menuLink(page, "Salda").click(), 200],
    [() => openMonth(page, "Maj"), 300],
    [async () => {
      await menuLink(page, "Budżet").click();
      await menuLink(page, "Salda").click();
    }, 400],
  ];
  for (const [openAgain, grosz] of steps) {
    let release = () => {};
    const released = new Promise<void>((resolve) => { release = resolve; });
    state.holdSnapshot = released;
    state.grosz = grosz;
    await openAgain();
    await expect(page.getByText("Wczytywanie sald…")).toBeVisible();
    await expect(valueOf(page)).toHaveCount(0);
    release();
    await expect(valueOf(page)).toHaveText(new RegExp(`\\s${grosz / 100},00 zł$`));
  }
});

test("a read that is no longer needed is cancelled", async ({ page }) => {
  const state = await open(page, "/?miesiac=2045-05&widok=salda");
  await expect(valueOf(page)).toBeVisible();
  const cancelled: string[] = [];
  page.on("requestfailed", (request) => cancelled.push(new URL(request.url()).pathname));
  state.holdSnapshot = new Promise(() => undefined);
  await openMonth(page, "Czerwiec");
  await expect.poll(() => state.reads).toContain("/api/months/2045-06/snapshot");
  await openMonth(page, "Lipiec");
  await expect.poll(() => cancelled).toEqual(["/api/months/2045-06/snapshot"]);
  await expect.poll(() => state.reads).toContain("/api/months/2045-07/snapshot");
  await menuLink(page, "Opłaty").click();
  await expect.poll(() => cancelled).toEqual(["/api/months/2045-06/snapshot", "/api/months/2045-07/snapshot"]);
});
