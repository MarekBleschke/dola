import type { Locator, Page } from "@playwright/test";

// Presses a place on the screen, as a person does, wherever the control is by the end of
// the press: click() waits for the control to stand still, which hides a tap that is lost.
// A finger where the browser has touch, and a mouse held for a moment elsewhere. edge is
// near the control's top or bottom, where a small shift loses the tap. The last few pixels of
// a value are under its second line.
export async function press(page: Page, control: Locator, edge?: "top" | "bottom") {
  await control.scrollIntoViewIfNeeded();
  const box = await control.boundingBox();
  if (!box) throw new Error("The control to press is not visible");
  const x = box.x + box.width / 2;
  const y = edge === "top" ? box.y + 3 : edge === "bottom" ? box.y + box.height - 8 : box.y + box.height / 2;
  if (await page.evaluate(() => navigator.maxTouchPoints > 0)) return page.touchscreen.tap(x, y);
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.waitForTimeout(80);
  await page.mouse.up();
}
