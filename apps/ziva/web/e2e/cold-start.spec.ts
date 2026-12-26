import { expect } from "@playwright/test";
import { test } from "./own-server";
import { createPlan } from "./plans";

test("a new launch opens Intake and keeps the last plans and grocery lists available offline", async ({ page, context, request }) => {
  await createPlan(request, "Cooking plan");
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Saturday shop" } })).json();
  await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "milk" } });
  await page.goto("/");
  await expect(page).toHaveURL(/\/intake$/);
  await expect(page.getByRole("heading", { name: "Intake", exact: true })).toBeVisible();
  // The list's document is read by the app shell and saved with the other offline data.
  await expect.poll(() => page.evaluate(() => localStorage.getItem("ziva-query-cache-v1") ?? "")).toMatch(/Cooking plan.*milk|milk.*Cooking plan/s);

  // An unreachable server stands in for one that has not answered yet.
  await context.setOffline(true);
  await page.reload();
  await expect(page.getByRole("heading", { name: "Intake", exact: true })).toBeVisible();
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Plans" }).click();
  await expect(page.getByRole("list", { name: "Plans", exact: true }).getByRole("listitem")).toHaveText([/Cooking plan/]);
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" }).click();
  await expect(page.getByRole("link", { name: /Saturday shop/ })).toBeVisible();
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("checkbox", { name: "milk in the cart" })).toBeVisible();

  // Once the server answers, what it holds now replaces the saved reads.
  await createPlan(request, "Next plan");
  await context.setOffline(false);
  await page.goto("/");
  await expect(page).toHaveURL(/\/intake$/);
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Plans" }).click();
  await expect(page.getByRole("list", { name: "Plans", exact: true }).getByRole("listitem")).toHaveText([/Next plan/, /Cooking plan/]);
});
