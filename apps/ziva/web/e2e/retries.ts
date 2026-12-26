import { expect, type Locator, type Page } from "@playwright/test";

// A failed read retries with a backoff of about 7 seconds before it gives up.
// Call before the page loads, then wait with `untilRetriesGiveUp`, which moves the
// page's clock through the backoff instead of waiting it out.
export async function installRetryClock(page: Page) {
  await page.clock.install();
}

export async function untilRetriesGiveUp(page: Page, settled: Locator, text: string) {
  await expect(async () => {
    await page.clock.runFor(1_000);
    await expect(settled).toHaveText(text, { timeout: 100 });
  }).toPass({ intervals: [0] });
}
