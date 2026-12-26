import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";

// Chromium's fake camera gives a real video stream; the decoder is replaced by
// one that reads whatever code the test sets, and every stream is remembered so
// that tests can see when the camera is released.
test.use({ catalog: true, permissions: ["camera"], launchOptions: { args: ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"] } });

declare global {
  interface Window {
    __code: string | null;
    __streams: MediaStream[];
  }
}

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    window.__code = null;
    window.__streams = [];
    window.__zivaDecoder = { detect: async () => window.__code };
    const open = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices);
    navigator.mediaDevices.getUserMedia = async (constraints) => {
      const stream = await open(constraints);
      window.__streams.push(stream);
      return stream;
    };
  });
});

const liveTracks = (page: Page) => page.evaluate(() => window.__streams.flatMap((stream) => stream.getTracks()).filter((track) => track.readyState === "live").length);

async function scan(page: Page, code: string) {
  await page.getByRole("button", { name: "Scan barcode" }).click();
  const sheet = page.getByRole("dialog", { name: "Scan barcode" });
  await expect(sheet).toBeVisible();
  await page.evaluate((value) => { window.__code = value; }, code);
  await expect(sheet).toBeHidden();
  await page.evaluate(() => { window.__code = null; });
}

test("in the Food library a scanned barcode opens its Food, else starts a new food with it filled in", async ({ page, request }) => {
  await request.post("/api/foods", { data: { name: "Płatki owsiane", basis: "g", barcode: "5900259000002", macros: { calories: 372, protein: 13.5, carbs: 58.7, fat: 7 } } });
  await page.goto("/food-library");

  // The Food, found by its EAN-13 as scanned.
  await scan(page, "5900259000002");
  const edit = page.getByRole("dialog", { name: "Edit food" });
  await expect(edit.getByLabel("Food name")).toHaveValue("Płatki owsiane");
  await edit.getByRole("button", { name: "Cancel" }).first().click();

  // A Catalog product is not copied: a new food starts with its name and barcode.
  const fresh = page.getByRole("dialog", { name: "New food" });
  await scan(page, "5901234123457");
  await expect(fresh.getByLabel("Barcode (optional)")).toHaveValue("05901234123457");
  await expect(fresh.getByLabel("Food name")).toHaveValue("Ser żółty Gouda (Mlekovita)");
  await expect(fresh.getByLabel("Calories")).toHaveValue("");
  await expect(fresh.getByText("None of your foods has the barcode 05901234123457. Enter the food from the package.")).toBeVisible();
  await fresh.getByRole("button", { name: "Cancel" }).first().click();
  await expect(page.getByRole("list", { name: "Foods" }).getByRole("button")).toHaveText([/^Płatki owsiane/]);
  expect(((await (await request.get("/api/foods")).json()) as unknown[]).length).toBe(1);

  // Nobody knows this one: a new food with the barcode filled in.
  await scan(page, "5900000000091");
  await expect(fresh.getByLabel("Barcode (optional)")).toHaveValue("05900000000091");
  await expect(fresh.getByLabel("Food name")).toHaveValue("");
  await expect(fresh.getByText("None of your foods has the barcode 05900000000091. Enter the food from the package.")).toBeVisible();
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
  await fresh.getByLabel("Food name").fill("Chleb");
  await fresh.getByLabel("Calories").fill("250");
  await fresh.getByLabel("Protein").fill("8");
  await fresh.getByLabel("Carbs").fill("49");
  await fresh.getByLabel("Fat").fill("1.5");
  await fresh.getByRole("button", { name: "Create food" }).click();
  await expect(fresh).toBeHidden();
  const saved = await (await request.get("/api/food-barcodes/5900000000091")).json() as { source: string };
  expect(saved.source).toBe("food");
});

test("the camera is released when the scanner is closed or the app goes to the background", async ({ page }) => {
  await page.goto("/food-library");
  await page.getByRole("button", { name: "Scan barcode" }).click();
  const sheet = page.getByRole("dialog", { name: "Scan barcode" });
  await expect(sheet).toBeVisible();
  await expect.poll(() => liveTracks(page)).toBeGreaterThan(0);
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);

  // Backgrounded: the camera goes off, and comes back on return.
  const hide = (hidden: boolean) => page.evaluate((value) => {
    Object.defineProperty(document, "hidden", { configurable: true, get: () => value });
    document.dispatchEvent(new Event("visibilitychange"));
  }, hidden);
  await hide(true);
  await expect.poll(() => liveTracks(page)).toBe(0);
  await hide(false);
  await expect.poll(() => liveTracks(page)).toBeGreaterThan(0);

  // Closed: off for good.
  await sheet.getByRole("button", { name: "Cancel" }).click();
  await expect(sheet).toBeHidden();
  await expect.poll(() => liveTracks(page)).toBe(0);
  await hide(true);
  await hide(false);
  expect(await liveTracks(page)).toBe(0);
});

test("a refused camera says so and can be tried again", async ({ page }) => {
  await page.addInitScript(() => {
    navigator.mediaDevices.getUserMedia = () => Promise.reject(new DOMException("Permission denied", "NotAllowedError"));
  });
  await page.goto("/food-library");

  await page.getByRole("button", { name: "Scan barcode" }).click();

  const sheet = page.getByRole("dialog", { name: "Scan barcode" });
  await expect(sheet.getByRole("alert")).toContainText("Camera access was refused. Allow the camera for this site");
  await expect(sheet.getByRole("button", { name: "Try again" })).toBeVisible();
  expect((await new AxeBuilder({ page }).include("[role=dialog]").analyze()).violations).toEqual([]);
});

test("the service worker precaches the scanner's decoder, and lookups need the server", async ({ page, request }) => {
  const worker = await (await request.get("/sw.js")).text();
  expect(worker).toMatch(/zxing_reader-[\w-]+\.wasm/);

  await page.goto("/food-library");
  await page.context().setOffline(true);
  await expect(page.getByRole("button", { name: "Scan barcode" })).toBeDisabled();
});
