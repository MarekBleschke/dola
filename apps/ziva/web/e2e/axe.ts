import type { Page } from "@playwright/test";
import axe, { type RunOptions } from "axe-core";

// The accessibility problems of the page, or of the part a selector names. Every rule
// runs unless the options say otherwise.
export async function violations(page: Page, part?: string, options: RunOptions = {}) {
  const include = part ? [part] : [];
  const exclude: string[] = [];
  // Loaded once: it stays until the page goes to another address.
  if (!await page.evaluate(() => "axe" in window)) await page.evaluate(axe.source);
  return page.evaluate(async ([include, exclude, options]) => {
    const { axe } = window as unknown as { axe: typeof import("axe-core") };
    const context = include.length > 0 ? { include, exclude } : { exclude };
    const { violations } = await axe.run(context, { ...options, resultTypes: ["violations"], iframes: false });
    return violations.map(({ id, help, nodes }) => ({ id, help, nodes: nodes.map(({ target, failureSummary }) => `${target.join(" ")}: ${failureSummary}`) }));
  }, [include, exclude, options] as const);
}
