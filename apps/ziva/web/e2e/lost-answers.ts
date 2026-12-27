import type { Page } from "@playwright/test";

// Loses the answer to the next POST to url, after ziva has carried it out.
export async function loseNextAnswer(page: Page, url: string) {
  let lost = false;
  await page.route(url, async (route) => {
    if (lost || route.request().method() !== "POST") return route.fallback();
    lost = true;
    await route.fetch();
    await route.abort();
  });
}
