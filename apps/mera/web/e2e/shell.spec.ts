import { expect, test } from "@playwright/test";

const screens = [
  { label: "Budżet", query: "", title: "Budżet" },
  { label: "Salda", query: "&widok=salda", title: "Salda na koniec miesiąca" },
  { label: "FWN", query: "&widok=fwn", title: "Plan roczny FWN" },
  { label: "Opłaty", query: "&widok=oplaty", title: "Opłaty miesięczne" },
];

test("the menu opens every screen, and the address opens it again", { tag: "@desktop" }, async ({ page }) => {
  await page.goto("/?miesiac=2051-03&widok=salda");
  const menu = page.getByRole("navigation", { name: "Widok" });
  for (const { label, query, title } of screens) {
    await menu.getByRole("link", { name: label, exact: true }).click();
    await expect(page).toHaveURL(`/?miesiac=2051-03${query}`);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
    await expect(menu.getByRole("link", { name: label, exact: true })).toHaveAttribute("aria-current", "page");
    await page.reload();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
  }
});

test("the address of a screen Mera no longer has opens Budżet, as any unknown one does", async ({ page }) => {
  const menu = page.getByRole("navigation", { name: "Widok" });
  for (const screen of ["fwd", "nie-ma-takiego"]) {
    await page.goto(`/?miesiac=2051-03&widok=${screen}`);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Budżet");
    await expect(page.getByRole("button", { name: /^Wybierz miesiąc,/ })).toHaveText(/Marzec 2051$/);
    await expect(menu.getByRole("link")).toHaveText(screens.map(({ label }) => label));
    await expect(menu.getByRole("link", { name: "Budżet", exact: true })).toHaveAttribute("aria-current", "page");
  }
});

test("an unknown address opens the app, and the installed app leaves /api to Mera", async ({ page }) => {
  await page.goto("/nie/ma/takiej/strony");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Budżet");
  await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true);
  const response = await page.goto("/api/version");
  expect(response?.headers()["content-type"]).toContain("application/json");
  expect(await response?.json()).toHaveProperty("version");
});

test.describe("while a save runs", () => {
  // The service worker would send the request past page.route.
  test.use({ serviceWorkers: "block" });

  test("the menu stays on the screen, and works again once it is saved", async ({ page }) => {
    let finish = () => {};
    const held = new Promise<void>((resolve) => { finish = resolve; });
    await page.route("**/api/fwn/*/expenses/**", async (route) => {
      await held;
      await route.fulfill({ status: 204 });
    });
    const address = "/?miesiac=2051-03&widok=fwn";
    await page.goto(address);
    await page.getByRole("button", { name: "Nowy koszt" }).click();
    const popup = page.getByRole("dialog", { name: "Nowy koszt · 2051" });
    await popup.getByLabel("Nazwa").fill("Skarpetki");
    await popup.getByRole("textbox", { name: "Koszt roczny" }).fill("100");
    await popup.getByRole("button", { name: "Dodaj", exact: true }).click();

    const salda = page.getByRole("link", { name: "Salda", exact: true });
    const title = page.getByRole("heading", { level: 1 });
    await expect(salda).toBeDisabled();
    await salda.click({ force: true });
    await expect(title).toHaveText("Plan roczny FWN");
    await expect(page).toHaveURL(address);

    finish();
    await expect(salda).toBeEnabled();
    await salda.click();
    await expect(title).toHaveText("Salda na koniec miesiąca");
  });
});

for (const { theme, surface } of [{ theme: "light", surface: "rgb(255, 255, 255)" }, { theme: "dark", surface: "rgb(23, 23, 23)" }] as const) {
  test(`the page and the browser bar follow the system's ${theme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: theme });
    await page.goto("/");
    await expect(page.locator("body")).toHaveCSS("background-color", surface);
    const bar = await page.evaluate(() => {
      const metas = [...document.querySelectorAll<HTMLMetaElement>("meta[name=theme-color]")];
      const probe = document.body.appendChild(document.createElement("i"));
      probe.style.color = metas.find(({ media }) => matchMedia(media).matches)?.content ?? "";
      return getComputedStyle(probe).color;
    });
    expect(bar).toBe(surface);
  });
}
