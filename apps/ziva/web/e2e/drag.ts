import type { Locator, Page } from "@playwright/test";

// Drags one handle onto another with the mouse at once, without holding first.
export async function dragByHandle(page: Page, handle: Locator, target: Locator) {
  await handle.scrollIntoViewIfNeeded();
  const from = await handle.boundingBox();
  const to = await target.boundingBox();
  if (!from || !to) throw new Error("both drag handles must be visible");
  const x = from.x + from.width / 2;
  const y = from.y + from.height / 2;
  const end = to.y + to.height / 2;
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x, y + Math.sign(end - y) * 10, { steps: 3 });
  await page.mouse.move(x, end + Math.sign(end - y) * 10, { steps: 15 });
  await page.mouse.up();
}

// Lifts a row by its handle and holds it over another, without dropping it.
export async function liftOver(page: Page, handle: Locator, target: Locator) {
  const from = await handle.boundingBox();
  const to = await target.boundingBox();
  if (!from || !to) throw new Error("both drag handles must be visible");
  const x = from.x + from.width / 2;
  await page.mouse.move(x, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(x, to.y + to.height / 2, { steps: 12 });
}

// Moves the row of a focused handle by one place with the keyboard alone.
export async function dragByKeyboard(page: Page, handle: Locator, key: "ArrowUp" | "ArrowDown") {
  // dnd-kit announces each step of a drag, which tells when the next key counts.
  const announced = page.locator('[id^="DndLiveRegion-"]');
  const settled = async (text: RegExp) => {
    await announced.filter({ hasText: text }).first().waitFor({ state: "attached" });
  };
  await handle.focus();
  await page.keyboard.press("Space");
  await settled(/Picked up|was moved over|Lifted/);
  // The sensor starts listening for arrows just after the pick-up.
  await page.evaluate(() => new Promise((resolve) => setTimeout(resolve, 50)));
  const before = (await announced.allTextContents()).join("");
  await page.keyboard.press(key);
  await page.waitForFunction((text) => [...document.querySelectorAll('[id^="DndLiveRegion-"]')].map((region) => region.textContent).join("") !== text, before);
  await page.keyboard.press("Space");
  await settled(/was dropped|Dropped/);
}
