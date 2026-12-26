import { expect } from "@playwright/test";
import { test } from "./own-server";

test.describe("on a device", () => {
  test("a dropped grocery row stays at its destination and flashes while its order saves", async ({ page, request }) => {
    const created = await request.post("/api/grocery-lists", { data: { name: "Device drag release" } });
    const { id } = await created.json() as { id: number };
    await request.post(`/api/grocery-lists/${id}/items`, { data: { text: "Apples\nBread\nCarrots" } });
    await page.goto(`/groceries/${id}`);
    await page.getByRole("tab", { name: "Custom" }).click();
    const list = page.getByRole("list", { name: "Grocery items", exact: true });
    const dragged = list.getByRole("listitem").filter({ has: page.getByRole("checkbox", { name: "Carrots in the cart", exact: true }) });
    const handle = page.getByRole("button", { name: "Reorder Carrots", exact: true });
    const from = await handle.boundingBox();
    const target = await list.getByRole("listitem").first().boundingBox();
    if (!from || !target) throw new Error("missing drag rows");
    await page.route(`**/api/grocery-lists/${id}/moves`, async route => {
      await new Promise(resolve => setTimeout(resolve, 700));
      await route.continue();
    });
    await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
    await page.mouse.down();
    await expect(dragged).toHaveAttribute("data-dragging", "true");
    await page.mouse.move(from.x + from.width / 2, target.y + target.height / 2, { steps: 12 });
    // Record every rendered frame, including the first frame after release.
    // Also record the animations on the row's visible box, which covers the row itself.
    const frames = dragged.evaluate(row => new Promise<{ ys: number[]; flashes: string[] }>(resolve => {
      const ys: number[] = [];
      const flashes = new Set<string>();
      const start = performance.now();
      function sample() {
        ys.push(row.getBoundingClientRect().y);
        for (const animation of row.getAnimations({ subtree: true })) flashes.add((animation as CSSAnimation).animationName);
        if (performance.now() - start < 1000) requestAnimationFrame(sample);
        else resolve({ ys, flashes: [...flashes] });
      }
      sample();
    }));
    await page.mouse.up();
    const { ys, flashes } = await frames;
    expect(Math.max(...ys) - Math.min(...ys)).toBeLessThan(12);
    expect(flashes).toContain("ui-landed");
    const names = () => list.getByRole("checkbox").evaluateAll(nodes => nodes.map(node => node.getAttribute("aria-label")?.replace(/ in the cart$/, "")));
    await expect.poll(names).toEqual(["Carrots", "Apples", "Bread"]);
    await page.reload();
    await expect.poll(names).toEqual(["Carrots", "Apples", "Bread"]);
  });
});
