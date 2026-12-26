import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { dragByKeyboard, liftOver } from "./drag";
import { addMeals, test } from "./own-server";
import { createPlan, savePlan } from "./plans";
import { installRetryClock, untilRetriesGiveUp } from "./retries";

test("opens meal types from Plans and a plan, and adds and renames in a sheet", async ({ page, request }) => {
  const plan = await createPlan(request, "Device meal types");
  await page.goto("/plans");
  await page.getByRole("link", { name: "Meal types", exact: true }).click();
  await expect(page).toHaveURL(/\/meal-types$/);
  await page.getByRole("button", { name: "New meal type" }).click();
  await page.getByRole("textbox", { name: "Meal type name" }).fill("Brunch");
  await page.getByRole("button", { name: "Add meal type", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("button", { name: "Edit Brunch", exact: true }).click();
  await page.getByRole("textbox", { name: "Meal type name" }).fill("Late brunch");
  await page.getByRole("button", { name: "Save meal type", exact: true }).click();
  await expect(page.getByRole("button", { name: "Edit Late brunch", exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("button", { name: "Edit Late brunch", exact: true })).toBeVisible();
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("button", { name: "Plan actions" }).click();
  await page.getByRole("link", { name: "Meal types", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Meal types", exact: true })).toBeVisible();
});

test("deleting an in-use type requires reassignment and protects the last type", async ({ page, request }) => {
  const types: { id: number; name: string }[] = await (await request.get("/api/meal-types")).json();
  const lunch = types.find(type => type.name === "Lunch");
  const dinner = types.find(type => type.name === "Dinner");
  if (!lunch || !dinner) throw new Error("Seeded meal types must exist");
  const plan = await createPlan(request, "Reassignment");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: lunch.id, recipeId: null, placeholderName: "Soup", servings: 1 }] }] });
  await page.goto("/meal-types");
  await page.getByRole("button", { name: "Edit Lunch", exact: true }).click();
  await page.getByRole("button", { name: "Delete Lunch", exact: true }).click();
  const confirm = page.getByRole("button", { name: "Delete meal type", exact: true });
  await expect(confirm).toBeDisabled();
  await page.getByRole("combobox", { name: "Move its 1 meal to" }).click();
  await page.getByRole("option", { name: "Dinner", exact: true }).click();
  await confirm.click();
  await expect(page.getByRole("button", { name: "Edit Lunch", exact: true })).toHaveCount(0);
  await page.goto(`/plans/${plan.id}`);
  await page.getByRole("tab", { name: "Days", exact: true }).click();
  await page.getByRole("button", { name: "Monday", exact: true }).click();
  await expect(page.getByRole("main")).toContainText("Dinner");
  for (const type of types.filter(type => type.id !== lunch.id && type.id !== dinner.id)) await request.delete(`/api/meal-types/${type.id}`);
  await page.goto("/meal-types");
  await page.getByRole("button", { name: "Edit Dinner", exact: true }).click();
  await expect(page.getByRole("button", { name: "Delete Dinner", exact: true })).toBeDisabled();
  await expect(page.getByText("This is the last meal type, so it can't be deleted. Add another one first.")).toBeVisible();
  const bounds = await page.getByRole("dialog").boundingBox();
  if (!bounds) throw new Error("Sheet must be visible");
  expect(bounds.width).toBeLessThanOrEqual(page.viewportSize()?.width ?? 0);
});

test("handle dragging persists the shared meal type order", async ({ page }) => {
  await page.goto("/meal-types");
  const source = page.getByRole("button", { name: "Move Snack", exact: true });
  const target = page.getByRole("button", { name: "Move Breakfast", exact: true });
  await expect(source).toBeVisible();
  const from = (await source.boundingBox());
  const to = (await target.boundingBox());
  if (!from || !to) throw new Error("Drag targets must be visible");
  const saved = page.waitForResponse(response => response.url().endsWith("/api/meal-types/order") && response.request().method() === "PUT");
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(from.x + from.width / 2, to.y + to.height / 2, { steps: 12 });
  await page.mouse.up();
  expect((await saved).ok()).toBeTruthy();
  await page.reload();
  await expect(page.getByRole("list", { name: "Meal types", exact: true }).getByRole("listitem").first()).toContainText("Snack");
});

test.describe("touch meal types", () => {
  test.use({ hasTouch: true });
  test("touch reordering starts at the handle and authoring is disabled offline", async ({ page, context }) => {
    await page.goto("/meal-types");
    const rows = page.getByRole("list", { name: "Meal types", exact: true }).getByRole("listitem");
    await expect(rows).toHaveCount(4);
    const session = await context.newCDPSession(page);
    async function touchDrag(source: import("@playwright/test").Locator, target: import("@playwright/test").Locator) {
      const from = (await source.boundingBox());
      const to = (await target.boundingBox());
      if (!from || !to) throw new Error("Touch targets must be visible");
      const x = from.x + from.width / 2;
      await session.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y: from.y + from.height / 2 }] });
      await session.send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: [{ x, y: to.y + to.height / 2 }] });
      await session.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
    }
    await touchDrag(page.getByRole("button", { name: "Edit Snack", exact: true }), rows.first());
    await expect(rows.first()).toContainText("Breakfast");
    const handle = page.getByRole("button", { name: "Move Snack", exact: true });
    await expect(handle).toHaveCSS("touch-action", "none");
    const saved = page.waitForResponse(response => response.url().endsWith("/api/meal-types/order") && response.request().method() === "PUT");
    await touchDrag(handle, page.getByRole("button", { name: "Move Breakfast", exact: true }));
    expect((await saved).ok()).toBeTruthy();
    await expect(rows.first()).toContainText("Snack");
    await page.reload();
    await expect(rows.first()).toContainText("Snack");
    await page.getByRole("button", { name: "Edit Snack", exact: true }).click();
    await context.setOffline(true);
    await expect(page.getByRole("button", { name: "Save meal type", exact: true })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Delete Snack", exact: true })).toBeDisabled();
    await expect(page.getByRole("dialog").getByText("Editing needs the server.", { exact: true })).toBeVisible();
    await page.getByRole("button", { name: "Cancel", exact: true }).click();
    await expect(handle).toBeDisabled();
    await expect(page.getByRole("button", { name: "New meal type", exact: true })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Edit Snack", exact: true })).toBeDisabled();
  });
});

test.describe("the list and its sheets", () => {
  const seeded = ["Breakfast0 meals", "Lunch0 meals", "Dinner0 meals", "Snack0 meals"];
  const rows = (page: Page) => page.getByRole("list", { name: "Meal types", exact: true }).getByRole("listitem");
  const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });
  const nameField = (page: Page) => page.getByRole("textbox", { name: "Meal type name" });
  const sheet = (page: Page) => page.getByRole("dialog");

  async function typeIds(request: APIRequestContext) {
    const list: { id: number; name: string }[] = await (await request.get("/api/meal-types")).json();
    return (name: string) => {
      const type = list.find((candidate) => candidate.name === name);
      if (!type) throw new Error(`no meal type is called ${name}`);
      return type.id;
    };
  }

  async function planOf(request: APIRequestContext, ...meals: [type: string, name: string][]) {
    const typeId = await typeIds(request);
    return savePlan(request, { ...(await createPlan(request, "Week")), days: [{ label: "Monday", meals: meals.map(([type, placeholderName]) => ({ mealTypeId: typeId(type), recipeId: null, placeholderName, servings: 1 })) }] });
  }

  async function askToDelete(page: Page, name: string) {
    await button(page, `Edit ${name}`).click();
    await button(page, `Delete ${name}`).click();
  }

  const dragOver = (page: Page, name: string, target: string) => liftOver(page, button(page, `Move ${name}`), button(page, `Move ${target}`));

  test("a renamed type keeps its place and meals, and a new one goes last with none", async ({ page, database }) => {
    addMeals(database, "Lunch", 2);
    addMeals(database, "Snack", 1);
    await page.goto("/meal-types");
    await expect(rows(page)).toHaveText(["Breakfast0 meals", "Lunch2 meals", "Dinner0 meals", "Snack1 meal"]);
    for (const [from, to] of [["Lunch", "LUNCH"], ["LUNCH", "Midday meal"]] as const) {
      await button(page, `Edit ${from}`).click();
      await nameField(page).fill(to);
      await nameField(page).press("Enter");
      await expect(sheet(page)).toHaveCount(0);
    }
    await button(page, "New meal type").click();
    await nameField(page).fill("Post-workout shake");
    await nameField(page).press("Enter");
    const changed = ["Breakfast0 meals", "Midday meal2 meals", "Dinner0 meals", "Snack1 meal", "Post-workout shake0 meals"];
    await expect(rows(page)).toHaveText(changed);
    await page.reload();
    await expect(rows(page)).toHaveText(changed);
  });

  test("a name already on the list is refused whatever its case, and a blank one can't be saved", async ({ page }) => {
    await page.goto("/meal-types");
    for (const [open, save] of [["New meal type", "Add meal type"], ["Edit Lunch", "Save meal type"]] as const) {
      await button(page, open).click();
      await nameField(page).fill("   ");
      await expect(button(page, save)).toBeDisabled();
      await nameField(page).fill("dINNER");
      await button(page, save).click();
      await expect(sheet(page).getByRole("alert")).toHaveText("there is already a meal type with that name");
      await expect(nameField(page)).toHaveValue("dINNER");
      await button(page, "Cancel").click();
      await expect(sheet(page)).toHaveCount(0);
    }
    await expect(rows(page)).toHaveText(seeded);
  });

  test("deleting an unused type asks first and stops at the last one, until there is another", async ({ page }) => {
    await page.goto("/meal-types");
    await askToDelete(page, "Lunch");
    await expect(sheet(page)).toContainText("Delete “Lunch”? This cannot be undone.");
    await expect(sheet(page).getByRole("combobox")).toHaveCount(0);
    await button(page, "Cancel").click();
    await expect(rows(page)).toHaveText(seeded);
    for (const name of ["Breakfast", "Lunch", "Dinner"]) {
      await askToDelete(page, name);
      await button(page, "Delete meal type").click();
      await expect(sheet(page)).toHaveCount(0);
      await expect(button(page, `Edit ${name}`)).toHaveCount(0);
    }
    await page.reload();
    await expect(rows(page)).toHaveText(["Snack0 meals"]);
    await button(page, "Edit Snack").click();
    await expect(button(page, "Delete Snack")).toBeDisabled();
    await button(page, "Cancel").click();
    await button(page, "New meal type").click();
    await nameField(page).fill("Brunch");
    await nameField(page).press("Enter");
    await expect(rows(page)).toHaveCount(2);
    await button(page, "Edit Snack").click();
    await expect(button(page, "Delete Snack")).toBeEnabled();
  });

  test("a plan opened earlier follows moved meals, a renamed type and a new type order, and still saves", async ({ page, request }) => {
    const plan = await planOf(request, ["Breakfast", "Eggs"], ["Dinner", "Stew"], ["Snack", "Nuts"]);
    await page.goto(`/plans/${plan.id}`);
    const meals = page.getByRole("list", { name: "Meals on Monday" }).getByRole("listitem");
    async function openMonday() {
      await page.getByRole("tab", { name: "Days", exact: true }).click();
      await page.getByText("Monday", { exact: true }).click();
    }
    await openMonday();
    await expect(meals).toHaveText([/^EggsBreakfast/, /^StewDinner/, /^NutsSnack/]);
    await button(page, "Plan actions").click();
    await page.getByRole("link", { name: "Meal types", exact: true }).click();
    await askToDelete(page, "Snack");
    const target = page.getByRole("combobox", { name: "Move its 1 meal to" });
    await expect(target).toHaveText("Choose a type");
    await target.click();
    await expect(page.getByRole("option")).toHaveText(["Breakfast", "Lunch", "Dinner"]);
    await page.getByRole("option", { name: "Breakfast", exact: true }).click();
    await button(page, "Delete meal type").click();
    await expect(rows(page)).toHaveText(["Breakfast2 meals", "Lunch0 meals", "Dinner1 meal"]);
    await button(page, "Edit Dinner").click();
    await nameField(page).fill("Supper");
    await button(page, "Save meal type").click();
    await expect(sheet(page)).toHaveCount(0);
    await dragOver(page, "Supper", "Breakfast");
    await page.mouse.up();
    await expect(rows(page)).toHaveText(["Supper1 meal", "Breakfast2 meals", "Lunch0 meals"]);
    await expect(page.locator("[data-landed]")).toHaveCount(1);
    await expect(page.locator("[data-landed]")).toHaveCount(0);

    await page.getByRole("link", { name: "Plans", exact: true }).click();
    await page.getByRole("link", { name: /^Week/ }).click();
    await openMonday();
    await expect(meals).toHaveText([/^StewSupper/, /^EggsBreakfast/, /^NutsBreakfast/]);
    await button(page, "Edit Nuts").click();
    await page.getByLabel("Servings").fill("2");
    await button(page, "Save meal").click();
    await expect(sheet(page)).toHaveCount(0);
    await expect(meals.last()).toContainText("2 servings");
    await expect(page.getByRole("alert")).toHaveCount(0);
  });

  test("a delete follows what another device has just changed", async ({ page, request }) => {
    const typeId = await typeIds(request);
    await page.goto("/meal-types");
    await askToDelete(page, "Lunch");
    await planOf(request, ["Lunch", "Toast"], ["Lunch", "Soup"]);
    await button(page, "Delete meal type").click();
    // The type is now used, so the sheet asks where its meals go.
    await expect(sheet(page).getByRole("alert")).toHaveText("this meal type is still used by 2 meals");
    const target = page.getByRole("combobox", { name: "Move its 2 meals to" });
    await target.click();
    await page.getByRole("option", { name: "Dinner", exact: true }).click();
    await request.delete(`/api/meal-types/${typeId("Dinner")}`);
    await button(page, "Delete meal type").click();
    // The chosen type is gone, so it is no longer offered.
    await expect(sheet(page).getByRole("alert")).toHaveText("meals can only move to another meal type on the list");
    await expect(button(page, "Delete meal type")).toBeDisabled();
    await target.click();
    await expect(page.getByRole("option")).toHaveText(["Breakfast", "Snack"]);
    await page.getByRole("option", { name: "Snack", exact: true }).click();
    await button(page, "Delete meal type").click();
    await expect(rows(page)).toHaveText(["Breakfast0 meals", "Snack2 meals"]);

    // And a type left as the last one can't be deleted any more.
    await askToDelete(page, "Snack");
    await request.delete(`/api/meal-types/${typeId("Breakfast")}`);
    await page.getByRole("combobox", { name: "Move its 2 meals to" }).click();
    await page.getByRole("option", { name: "Breakfast", exact: true }).click();
    await button(page, "Delete meal type").click();
    await expect(sheet(page)).toContainText("This is the last meal type, so it can't be deleted. Add another one first.");
    await expect(button(page, "Delete meal type")).toBeDisabled();
  });

  test("an order that can't be saved goes back and says why, until one is saved", async ({ page, request }) => {
    await page.goto("/meal-types");
    await expect(rows(page)).toHaveText(seeded);
    await page.route("**/api/meal-types/order", (route) => route.abort());
    await dragOver(page, "Snack", "Breakfast");
    await page.mouse.up();
    await expect(page.getByRole("alert")).toHaveText("Couldn't save the new order.");
    await expect(rows(page)).toHaveText(seeded);
    await page.unroute("**/api/meal-types/order");

    await request.post("/api/meal-types", { data: { name: "Brunch" } });
    await dragOver(page, "Snack", "Breakfast");
    await page.mouse.up();
    await expect(page.getByRole("alert")).toHaveText("the order must list every meal type exactly once");
    await expect(rows(page)).toHaveText([...seeded, "Brunch0 meals"]);

    await expect(button(page, "Move Snack")).toBeEnabled();
    await dragOver(page, "Snack", "Breakfast");
    await page.mouse.up();
    await expect(rows(page)).toHaveText(["Snack0 meals", "Breakfast0 meals", "Lunch0 meals", "Dinner0 meals", "Brunch0 meals"]);
    await expect(page.getByRole("alert")).toHaveCount(0);
  });

  test("rows slide aside during a drag, the moved one flashes, and a drop in place saves nothing", async ({ page }) => {
    const saves: string[] = [];
    page.on("request", (request) => { if (request.method() === "PUT") saves.push(request.url()); });
    await page.goto("/meal-types");
    await expect(rows(page)).toHaveText(seeded);
    await dragOver(page, "Lunch", "Lunch");
    await page.mouse.up();
    await expect(rows(page)).toHaveText(seeded);
    expect(saves).toEqual([]);

    await dragOver(page, "Breakfast", "Lunch");
    const lunch = rows(page).filter({ hasText: "Lunch" });
    await expect(lunch).toHaveCSS("transition-duration", "0.3s");
    await expect(lunch).toHaveAttribute("style", /translateY\(-\d+/);
    await page.mouse.up();
    await expect(rows(page).filter({ hasText: "Breakfast" })).toHaveCSS("animation-name", "ui-landed");
    await expect(rows(page)).toHaveText(["Lunch0 meals", "Breakfast0 meals", "Dinner0 meals", "Snack0 meals"]);
    expect(saves).toHaveLength(1);
  });

  test("the keyboard moves a row", async ({ page }) => {
    await page.goto("/meal-types");
    await dragByKeyboard(page, button(page, "Move Breakfast"), "ArrowDown");
    await expect(rows(page)).toHaveText(["Lunch0 meals", "Breakfast0 meals", "Dinner0 meals", "Snack0 meals"]);
  });

  test("says so when a type can't be saved or deleted, or the list can't be loaded", async ({ page, context }) => {
    await page.goto("/meal-types");
    await expect(rows(page)).toHaveText(seeded);
    await page.route(/\/api\/meal-types/, (route) => route.request().method() === "GET" ? route.continue() : route.abort());
    await button(page, "New meal type").click();
    await nameField(page).fill("Brunch");
    await button(page, "Add meal type").click();
    await expect(sheet(page).getByRole("alert")).toHaveText("Couldn't save the meal type.");
    await button(page, "Cancel").click();
    await askToDelete(page, "Lunch");
    await button(page, "Delete meal type").click();
    await expect(sheet(page).getByRole("alert")).toHaveText("Couldn't delete the meal type.");
    await button(page, "Cancel").click();
    await expect(rows(page)).toHaveText(seeded);

    await page.unrouteAll();
    await context.route("**/api/meal-types", (route) => route.abort());
    await installRetryClock(page);
    await page.reload();
    await untilRetriesGiveUp(page, page.getByRole("alert"), "Couldn't load the meal types.");
  });
});
