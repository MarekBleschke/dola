import { expect } from "@playwright/test";
import { test } from "./own-server";
import { createPlan } from "./plans";

test("a sheet slides over the whole bottom of a phone, and its field keeps the focus", async ({ page, request }) => {
  const plan = await createPlan(request, "Small screen");
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("button", { name: "Plan actions", exact: true }).click();
  const sheet = page.getByRole("dialog");
  const box = await sheet.boundingBox();
  const screen = page.viewportSize();
  if (!box || !screen) throw new Error("the sheet must be visible");
  expect([box.x, box.width]).toEqual([0, screen.width]);
  expect(Math.abs(box.y + box.height - screen.height)).toBeLessThan(1);

  await sheet.getByRole("button", { name: "Rename", exact: true }).click();
  await expect(sheet.getByLabel("Plan name")).toBeFocused();
});
