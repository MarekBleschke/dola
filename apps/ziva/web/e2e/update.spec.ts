import { violations } from "./axe";
import { expect, type Page } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan } from "./plans";

async function controlled(page: Page) {
  await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
}

// Registering the worker's script under another URL installs a new worker, which
// is what a redeploy does, without a second build of the binary.
async function deploy(page: Page) {
  await page.evaluate(() => navigator.serviceWorker.register("/sw.js?redeployed"));
}

// Deploys, then resolves once the new worker controls the page and the page has
// handled that: pwaUpdate decides in its controllerchange listener, which runs
// before this one, whether to reload at once.
async function deployed(page: Page) {
  const scriptURL = await page.evaluate(async () => {
    const changed = new Promise((resolve) => navigator.serviceWorker.addEventListener("controllerchange", resolve, { once: true }));
    await navigator.serviceWorker.register("/sw.js?redeployed");
    await changed;
    return navigator.serviceWorker.controller?.scriptURL;
  });
  expect(scriptURL).toMatch(/\?redeployed$/);
}

// Marks the document, so a reload, which brings a new one, shows. A reload the
// page starts counts at once, before the new document has arrived.
async function markLoaded(page: Page) {
  await page.evaluate(() => {
    const marked = window as unknown as { loaded?: boolean; navigation: EventTarget };
    marked.loaded = true;
    marked.navigation.addEventListener("navigate", () => { marked.loaded = false; });
  });
}

async function ready(page: Page, path: string) {
  await page.goto(path);
  await controlled(page);
  await page.reload();
  await controlled(page);
  await markLoaded(page);
}

const stayed = (page: Page) => page.evaluate(() => (window as unknown as { loaded?: boolean }).loaded === true);

// `leave` blurs or clicks just before the update, after which pwaUpdate asks
// again once its settle delay (250ms) has passed. The page's clock, installed
// right before, is moved past that delay, so the retry runs now. It is installed
// no earlier because a faked clock slows Playwright's clicks.
async function updatedWithoutReload(page: Page, leave: () => Promise<void>) {
  await page.clock.install();
  await leave();
  await deployed(page);
  await page.clock.runFor(300);
  expect(await stayed(page)).toBe(true);
}

test.describe("device", () => {
  for (const action of ["Save meal", "Cancel", "Copy meal"] as const) {
    test(`a new worker waits for a meal ${action === "Copy meal" ? "copy selection" : "draft after blur"} until ${action}`, async ({ page, request }) => {
      const plan = await createPlan(request, "Update-safe meals");
      await savePlan(request, { ...plan, days: [
        { label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: null, placeholderName: "Lunch", servings: 1 }] },
        { label: "Tuesday", meals: [] },
      ] });
      await ready(page, `/plans/${plan.id}`);
      await page.getByRole("tab", { name: "Days", exact: true }).click();
      await page.getByText("Monday", { exact: true }).click();
      await page.getByRole("button", { name: "Edit Lunch", exact: true }).click();
      const sheet = page.getByRole("dialog");
      if (action === "Copy meal") {
        await sheet.getByLabel("Tuesday", { exact: true }).check();
        await updatedWithoutReload(page, () => sheet.getByLabel("Tuesday", { exact: true }).blur());
      } else {
        await sheet.getByLabel("Placeholder name").fill("Half-written lunch");
        await updatedWithoutReload(page, () => sheet.getByLabel("Placeholder name").blur());
      }
      if (action === "Copy meal") await expect(sheet.getByLabel("Tuesday", { exact: true })).toBeChecked();
      else await expect(sheet.getByLabel("Placeholder name")).toHaveValue("Half-written lunch");
      const navigated = page.waitForEvent("load");
      await sheet.getByRole("button", { name: action, exact: true }).click();
      await navigated;
      const stored = await (await request.get(`/api/plans/${plan.id}`)).json();
      expect(stored.days[0].meals[0].placeholderName).toBe(action === "Save meal" ? "Half-written lunch" : "Lunch");
      expect(stored.days[1].meals.length).toBe(action === "Copy meal" ? 1 : 0);
    });
  }

  for (const action of ["Copy day", "Cancel"] as const) {
    test(`a new worker waits for day copy targets until ${action}`, async ({ page, request }) => {
      const plan = await createPlan(request, "Update-safe days");
      await savePlan(request, { ...plan, days: [
        { label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: null, placeholderName: "Lunch", servings: 1 }] },
        { label: "Tuesday", meals: [] },
      ] });
      await ready(page, `/plans/${plan.id}`);
      await page.getByRole("tab", { name: "Days", exact: true }).click();
      await page.getByText("Monday", { exact: true }).click();
      await page.getByRole("button", { name: "Copy Monday to…", exact: true }).click();
      const sheet = page.getByRole("dialog");
      await sheet.getByLabel("Tuesday", { exact: true }).check();
      await updatedWithoutReload(page, () => sheet.getByLabel("Tuesday", { exact: true }).blur());
      await expect(sheet.getByLabel("Tuesday", { exact: true })).toBeChecked();
      const navigated = page.waitForEvent("load");
      await sheet.getByRole("button", { name: action, exact: true }).click();
      await navigated;
      const stored = await (await request.get(`/api/plans/${plan.id}`)).json();
      expect(stored.days[1].meals.length).toBe(action === "Copy day" ? 1 : 0);
    });
  }

  test("a new worker waits for meal type reassignment until canceled", async ({ page, request }) => {
    const types: { id: number; name: string }[] = await (await request.get("/api/meal-types")).json();
    const lunch = types.find(type => type.name === "Lunch");
    const dinner = types.find(type => type.name === "Dinner");
    if (!lunch || !dinner) throw new Error("Seeded meal types must exist");
    const plan = await createPlan(request, "Reassignment");
    await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: lunch.id, recipeId: null, placeholderName: "Lunch", servings: 1 }] }] });
    await ready(page, "/meal-types");
    await page.getByRole("button", { name: "Edit Lunch", exact: true }).click();
    await page.getByRole("button", { name: "Delete Lunch", exact: true }).click();
    const target = page.getByRole("combobox", { name: "Move its 1 meal to" });
    await target.click();
    await page.getByRole("option", { name: dinner.name, exact: true }).click();
    await updatedWithoutReload(page, () => target.blur());
    await expect(target).toHaveText(dinner.name);
    const navigated = page.waitForEvent("load");
    await page.getByRole("dialog").getByRole("button", { name: "Cancel", exact: true }).click();
    await navigated;
    await expect(page.getByRole("button", { name: "Edit Lunch", exact: true })).toBeVisible();
  });

  test("shows the version of the running bundle and of the server", async ({ page, request }) => {
    const { version } = await (await request.get("/api/version")).json();
    await page.goto("/");
    const label = page.getByText(/^Version \S+/);
    await expect(label).toBeVisible();
    await expect(label).toHaveText(`Version ${version}`);
    expect(await violations(page, undefined, { runOnly: ["wcag2a", "wcag2aa"] })).toEqual([]);
  });

  test("names the server's other version and promises the update", async ({ page }) => {
    await page.route("**/api/version", (route) => route.fulfill({ json: { version: "v9.9.9-other" } }));
    await page.goto("/");
    await expect(page.getByText(/^Version \S+ · Server runs v9\.9\.9-other\. Will update automatically\.$/)).toBeVisible();
    expect(await violations(page, undefined, { runOnly: ["wcag2a", "wcag2aa"] })).toEqual([]);
  });

  test("shows only its own version when the server can't be asked", async ({ page }) => {
    await page.route("**/api/version", (route) => route.abort());
    await page.goto("/");
    await expect(page.getByText(/^Version \S+$/)).toBeVisible();
    await expect(page.getByText(/Server runs/)).toHaveCount(0);
    await expect(page.getByRole("alert")).toHaveCount(0);
  });

  test("a first install does not reload the page", async ({ page }) => {
    // Listens before the app does, and settles in a later task, once the app's own
    // controllerchange listener has decided whether to reload.
    await page.addInitScript(() => {
      (window as unknown as { claimed: Promise<void> }).claimed = new Promise((resolve) => {
        navigator.serviceWorker.addEventListener("controllerchange", () => setTimeout(resolve), { once: true });
      });
    });
    await page.goto("/");
    await markLoaded(page);
    await page.evaluate(() => (window as unknown as { claimed: Promise<void> }).claimed);
    expect(await stayed(page)).toBe(true);
  });

  test("a new worker reloads a page that already had one, once nothing is being typed", async ({ page }) => {
    await page.goto("/");
    await controlled(page);
    await page.reload();
    await controlled(page);
    await page.evaluate(() => { (window as unknown as { loaded: boolean }).loaded = true; });
    const navigated = page.waitForEvent("load");
    await deploy(page);
    await navigated;
    await expect(page.getByText(/^Version \S+/)).toBeVisible();
    // The reloaded page registers /sw.js again, which can swap the worker and reload
    // once more, so the check is asked again if a reload cuts it off: expect.poll
    // gives up on a thrown error, so a destroyed context counts as still reloading.
    await expect.poll(() => page.evaluate(() => (window as unknown as { loaded?: boolean }).loaded)
      .catch(() => "reloading")).toBeUndefined();
  });

  test("a new worker deletes the cache an earlier build kept its reachability reads in", async ({ page }) => {
    await page.goto("/");
    await controlled(page);
    const stale = "ziva-current-plan-v1";
    await page.evaluate(async (name) => {
      const cache = await caches.open(name);
      await cache.put("/api/plans/1/view", new Response("{}"));
    }, stale);
    expect(await page.evaluate(() => caches.keys())).toContain(stale);
    const keeps = (name: string) => page.evaluate(async (name) => (await caches.keys()).includes(name), name)
      // A new worker reloads the page, which destroys the context this read runs in.
      .catch(() => undefined);
    await deploy(page);
    await expect.poll(() => keeps(stale), { timeout: 15_000 }).toBe(false);
    // The buckets this build reads from are left alone.
    await expect.poll(() => keeps("ziva-health-v1"), { timeout: 15_000 }).toBe(true);
  });

  test("a new worker waits for a grocery quick add after blur until added", async ({ page, request }) => {
    const list = await (await request.post("/api/grocery-lists", { data: { name: "Shopping" } })).json();
    await ready(page, `/groceries/${list.id}`);
    const quickAdd = page.getByRole("textbox", { name: "Quick add", exact: true });
    await quickAdd.fill("2 apples");
    await updatedWithoutReload(page, () => quickAdd.blur());
    await expect(quickAdd).toHaveValue("2 apples");
    const navigated = page.waitForEvent("load");
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await navigated;
    await expect(page.getByRole("checkbox", { name: "apples in the cart" })).toBeVisible();
  });

  test("a new worker waits while a field is focused, then reloads", async ({ page }) => {
    await ready(page, "/recipes");
    await page.getByRole("button", { name: "New recipe", exact: true }).click();
    const name = page.getByLabel("Recipe name");
    await updatedWithoutReload(page, () => name.click());
    const navigated = page.waitForEvent("load");
    await name.blur();
    await navigated;
  });

  test("a new worker waits for a recipe draft that was never saved", async ({ page }) => {
    await ready(page, "/recipes");
    await page.getByRole("button", { name: "New recipe", exact: true }).click();
    const name = page.getByLabel("Recipe name");
    await name.fill("Half-written soup");
    await updatedWithoutReload(page, () => name.blur());
    await expect(name).toHaveValue("Half-written soup");
  });
});
