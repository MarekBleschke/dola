import { expect, type APIRequestContext } from "@playwright/test";
import { dragByHandle, dragByKeyboard } from "./drag";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan, type PlanDocument } from "./plans";

const serverPlan = async (request: APIRequestContext, id: number) => await (await request.get(`/api/plans/${id}`)).json() as PlanDocument;
const dayLabels = async (request: APIRequestContext, id: number) => (await serverPlan(request, id)).days.map((day) => day.label);

test("a plan is created and its days and meals are edited with the mouse", async ({ page, request }) => {
  await request.post("/api/recipes", { data: { name: "Soup", servings: 2 } });
  await page.goto("/plans");
  await page.getByRole("button", { name: "New plan", exact: true }).click();
  await expect(page.getByRole("textbox", { name: "Plan name", exact: true })).toBeFocused();
  await page.keyboard.type("Desk plan");
  await page.getByRole("button", { name: "Create plan", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Desk plan", exact: true })).toBeVisible();
  const id = Number(new URL(page.url()).pathname.split("/").at(-1));

  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByRole("button", { name: "Add day", exact: true }).click();
  await page.getByText("Monday", { exact: true }).click();
  await page.getByRole("button", { name: "Add meal", exact: true }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("button", { name: "Change recipe", exact: true }).click();
  await sheet.getByRole("button", { name: /Soup/ }).click();
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
  const meals = page.getByRole("list", { name: "Meals on Monday" });
  await expect(meals).toContainText("1 serving");

  await meals.getByRole("button", { name: "Edit Soup", exact: true }).click();
  await sheet.getByLabel("Servings").fill("2.5");
  await sheet.getByRole("button", { name: "Save meal", exact: true }).click();
  await expect(meals).toContainText("2.5 servings");

  await meals.getByRole("button", { name: "Edit Soup", exact: true }).click();
  await sheet.getByRole("button", { name: "Remove meal", exact: true }).click();
  await sheet.getByRole("group", { name: "Remove meal?" }).getByRole("button", { name: "Remove", exact: true }).click();
  await expect(meals.getByRole("listitem")).toHaveCount(0);

  await page.getByRole("button", { name: "Add day", exact: true }).click();
  await dragByHandle(page, page.getByRole("button", { name: "Move Tuesday", exact: true }), page.getByRole("button", { name: "Move Monday", exact: true }));
  await expect.poll(() => dayLabels(request, id)).toEqual(["Tuesday", "Monday"]);
  expect((await serverPlan(request, id)).days.flatMap((day) => day.meals)).toEqual([]);
});

test("a plan's days and meals are edited with the keyboard alone", async ({ page, request }) => {
  const plan = await createPlan(request, "Keyboard plan");
  await savePlan(request, { ...plan, days: [
    { label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: null, placeholderName: "Lunch out", servings: 1 }] },
    { label: "Tuesday", meals: [] },
  ] });
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).press("Enter");
  await page.getByRole("button", { name: "Monday", exact: true }).press("Enter");
  const meals = page.getByRole("list", { name: "Meals on Monday" });
  const sheet = page.getByRole("dialog");

  await meals.getByRole("button", { name: "Edit Lunch out", exact: true }).press("Enter");
  // Tab goes into the sheet that just opened, first onto its Close action.
  await expect(sheet).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(sheet.getByRole("button", { name: "Close", exact: true })).toBeFocused();
  await sheet.getByLabel("Servings").press("ControlOrMeta+a");
  await page.keyboard.type("3");
  await page.keyboard.press("Enter");
  await expect(sheet).toBeHidden();
  await expect(meals).toContainText("3 servings");

  await meals.getByRole("button", { name: "Edit Lunch out", exact: true }).press("Enter");
  await sheet.getByRole("button", { name: "Remove meal", exact: true }).press("Enter");
  await sheet.getByRole("group", { name: "Remove meal?" }).getByRole("button", { name: "Remove", exact: true }).press("Enter");
  await expect(meals.getByRole("listitem")).toHaveCount(0);

  await page.getByRole("button", { name: "Monday", exact: true }).press("Enter");
  await dragByKeyboard(page, page.getByRole("button", { name: "Move Monday", exact: true }), "ArrowDown");
  await expect.poll(() => dayLabels(request, plan.id)).toEqual(["Tuesday", "Monday"]);
});

test("the keyboard switches plan views with the arrow keys", async ({ page, request }) => {
  const plan = await createPlan(request, "Keyboard views");
  await page.goto(`/plans/${plan.id}`);
  const guide = page.getByRole("tab", { name: "Guide", exact: true });
  const days = page.getByRole("tab", { name: "Days", exact: true });
  await guide.press("ArrowRight");
  await expect(days).toBeFocused();
  await expect(days).toHaveAttribute("aria-selected", "true");
  await expect(page.getByRole("tabpanel", { name: "Days" })).toContainText("No days in this plan.");
});
