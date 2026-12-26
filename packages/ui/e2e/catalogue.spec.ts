import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// The approved values.
const shared = {
  light: {
    surface: "#ffffff", panel: "#ffffff", tint: "#f4f4f4", selected: "#e6e6e6", content: "#1a1a1a", muted: "#5c5c5c",
    line: "#dedede", "line-strong": "#8f8f8f", danger: "#b3261e", caution: "#8a4b00", "caution-tint": "#fff1d6", overlay: "#00000059",
  },
  dark: {
    surface: "#171717", panel: "#202020", tint: "#262626", selected: "#333333", content: "#eeeeee", muted: "#a3a3a3",
    line: "#3b3b3b", "line-strong": "#737373", danger: "#ff6467", caution: "#ffb900", "caution-tint": "#3d2a08", overlay: "#0000008c",
  },
};
const main = {
  ziva: {
    light: { main: "#973e16", "main-hover": "#7f2c00", "main-tint": "#ffece4", "on-main": "#ffffff" },
    dark: { main: "#fe9e79", "main-hover": "#ffbca2", "main-tint": "#31221d", "on-main": "#20120d" },
  },
  mera: {
    light: { main: "#0d6f44", "main-hover": "#005a34", "main-tint": "#e3f6e9", "on-main": "#ffffff" },
    dark: { main: "#7fcf9f", "main-hover": "#9de0b7", "main-tint": "#1c2a22", "on-main": "#0c1911" },
  },
};

// Every colour the catalogue shows, by name, as hex.
function shownColours(page: Page) {
  return page.locator("[data-colour]").evaluateAll((swatches) => Object.fromEntries(swatches.map((swatch) => {
    const [red, green, blue, opacity] = (getComputedStyle(swatch).backgroundColor.match(/[\d.]+/g) ?? []).map(Number);
    const channels = [red, green, blue, ...(opacity === undefined ? [] : [Math.round(opacity * 255)])];
    return [swatch.getAttribute("data-colour"), `#${channels.map((channel) => Number(channel).toString(16).padStart(2, "0")).join("")}`];
  })));
}

// The whole screens that the catalogue shows in frames.
async function screenAddresses(page: Page) {
  const addresses = await page.locator("iframe").evaluateAll((frames) => frames.map((frame) => (frame as HTMLIFrameElement).src));
  expect(addresses).toHaveLength(3);
  return addresses;
}

for (const app of ["ziva", "mera"] as const) {
  for (const theme of ["light", "dark"] as const) {
    test(`${app} in ${theme} has the approved colours and is accessible`, async ({ page }) => {
      // The system asks for the opposite, so the switch has to win.
      await page.emulateMedia({ colorScheme: theme === "light" ? "dark" : "light" });
      await page.goto(`/?app=${app}&theme=${theme}`);
      expect(await shownColours(page)).toEqual({ ...shared[theme], ...main[app][theme] });
      // A screen in a frame is a page of its own, so it is checked as one.
      expect((await new AxeBuilder({ page }).exclude("iframe").analyze()).violations).toEqual([]);
      for (const address of await screenAddresses(page)) {
        await page.goto(address);
        await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
        await expect(page.getByRole("main")).toBeVisible();
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
      }
    });
  }
}

test("the system theme follows the device", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/");
  await expect(page.locator("body")).toHaveCSS("background-color", "rgb(255, 255, 255)");
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(page.locator("body")).toHaveCSS("background-color", "rgb(23, 23, 23)");
});

test("the switches change the theme and the main colour, and keep them on reload", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("radio", { name: "Dark" }).check();
  await page.getByRole("radio", { name: "Mera" }).check();
  await expect(page.locator("[data-colour=main]")).toHaveCSS("background-color", "rgb(127, 207, 159)");
  await page.reload();
  await expect(page.getByRole("radio", { name: "Dark" })).toBeChecked();
  await expect(page.locator("[data-colour=main]")).toHaveCSS("background-color", "rgb(127, 207, 159)");
});

test("buttons have the approved sizes", async ({ page }) => {
  await page.goto("/");
  const button = await page.getByRole("button", { name: "Save", exact: true }).first().boundingBox();
  expect(button?.height).toBe(40);
  const iconButton = await page.getByRole("button", { name: "Edit: Rent" }).first().boundingBox();
  expect([iconButton?.width, iconButton?.height]).toEqual([38, 38]);
});

for (const width of [320, 412]) {
  test(`nothing scrolls sideways on a phone ${width} pixels wide`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 });
    const tooWide = () => page.evaluate(() => [document.documentElement, ...document.querySelectorAll("main, li, section")].filter((element) => element.scrollWidth > element.clientWidth + 1).map((element) => element.outerHTML.slice(0, 200)));
    await page.goto("/");
    const addresses = await screenAddresses(page);
    expect(await tooWide()).toEqual([]);
    for (const address of addresses) {
      await page.goto(address);
      await expect(page.getByRole("main")).toBeVisible();
      expect(await tooWide()).toEqual([]);
    }
  });
}

test("rows, grips and the menu bar have the approved sizes", async ({ page }) => {
  await page.goto("/");
  const row = await page.getByRole("listitem").filter({ hasText: /^Salt$/ }).boundingBox();
  expect(row?.height).toBe(48);
  const grip = await page.getByRole("button", { name: "Move: Bread" }).first().boundingBox();
  expect(grip?.width).toBe(30);
  const bar = page.getByRole("navigation").first();
  await expect(bar.getByRole("link", { name: "Plans" })).toHaveAttribute("aria-current", "page");
  const tops = await bar.getByRole("link").evaluateAll((links) => links.map((link) => link.getBoundingClientRect().top));
  expect(new Set(tops).size).toBe(1);
  await bar.getByRole("link", { name: "Foods" }).click();
  await expect(bar.getByRole("link", { name: "Foods" })).toHaveAttribute("aria-current", "page");
  await expect(bar.getByRole("link", { name: "Foods" })).toHaveCSS("background-color", "rgb(151, 62, 22)");
});

for (const width of [320, 412, 1280]) {
  test(`a mark in a row's detail keeps to one line beside its icon, ${width} pixels wide`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 });
    await page.goto("/");
    const rows = page.getByRole("listitem").filter({ hasText: /^(Holiday|New kitchen|Car)/ }).filter({ has: page.locator("[data-detail-mark]") });
    await expect(rows).toHaveCount(3);
    for (const row of await rows.all()) {
      const mark = row.locator("[data-detail-mark]");
      const [icon, text] = [await mark.locator("svg").boundingBox(), await mark.locator("span").boundingBox()];
      if (!icon || !text) throw new Error("The mark is not visible");
      expect(text.height).toBeLessThan(24);
      expect(Math.abs(icon.y + icon.height / 2 - (text.y + text.height / 2))).toBeLessThanOrEqual(1);
      expect(text.x - (icon.x + icon.width)).toBeLessThanOrEqual(6);
      expect(text.width).toBeGreaterThan(40);
    }
    const isCut = (name: string) => rows.filter({ hasText: name }).locator("[data-detail-mark] span").evaluate((text) => text.scrollWidth > text.clientWidth);
    expect(await isCut("Holiday")).toBe(false);
    if (width < 1280) expect(await isCut("New kitchen")).toBe(true);
  });
}

test("the month picker's arrows stay in place whatever the month is called", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await page.goto("/");
  const month = page.getByRole("heading", { name: /^Choose a month, .* 202[67]$/ }).first();
  const previous = page.getByRole("button", { name: /^Previous month, / }).first();
  const next = page.getByRole("button", { name: /^Next month, / }).first();
  await expect(month).toHaveText(/May 2026$/);
  await month.scrollIntoViewIfNeeded();
  const [left, right] = [await previous.boundingBox(), await next.boundingBox()];
  expect(left?.y).toBe(right?.y);
  for (const name of ["June 2026", "July 2026", "August 2026", "September 2026", "October 2026", "November 2026", "December 2026", "January 2027"]) {
    await next.click();
    await expect(month).toHaveText(new RegExp(`${name}$`));
    expect([await previous.boundingBox(), await next.boundingBox()]).toEqual([left, right]);
  }
});
