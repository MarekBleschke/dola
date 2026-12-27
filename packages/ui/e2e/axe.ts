import type { Page } from "@playwright/test";
import axe, { type RunOptions } from "axe-core";

export const looks = (["ziva", "mera"] as const).flatMap((app) => (["light", "dark"] as const).map((theme) => ({ app, theme })));
export type Look = (typeof looks)[number];

// The accessibility problems of the page in one look, or of the parts the selectors name.
// An app and a theme change only the colours, so every rule runs in the first look, and
// the rules about colours in the others. A screen in a frame is left out.
export async function violations(page: Page, { app, theme }: Look, include: string[] = [], options: RunOptions = {}) {
  const exclude = ["iframe"];
  if (app !== "ziva" || theme !== "light") options = { ...options, runOnly: { type: "rule", values: ["color-contrast", "link-in-text-block"] } };
  // Loaded once: it stays until the page goes to another address.
  if (!await page.evaluate(() => "axe" in window)) await page.evaluate(axe.source);
  return page.evaluate(async ([include, exclude, options]) => {
    const { axe } = window as unknown as { axe: typeof import("axe-core") };
    const context = include.length > 0 ? { include, exclude } : { exclude };
    const { violations } = await axe.run(context, { ...options, resultTypes: ["violations"], iframes: false });
    return violations.map(({ id, help, nodes }) => ({ id, help, nodes: nodes.map(({ target, failureSummary }) => `${target.join(" ")}: ${failureSummary}`) }));
  }, [include, exclude, options] as const);
}
