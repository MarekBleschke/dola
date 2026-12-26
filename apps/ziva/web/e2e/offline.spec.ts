import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan } from "./plans";

// The device asks the server again on intervals of 2 to 15 seconds (askAgainIn).
// Tests that wait for the next ask install the page's clock before the page loads
// and move it on here a second at a time until the check passes, instead of
// waiting the interval out. The clock still flows by itself in between, and the
// fetches, the service worker and storage the asks cause take real time, so the
// check is retried after every step.
async function advanceUntil(page: Page, check: () => Promise<unknown> | unknown) {
  await expect(async () => {
    await page.clock.runFor(1_000);
    await check();
  }).toPass({ intervals: [20], timeout: 15_000 });
}
const settled = { timeout: 50 };
// Waits until the service worker keeps a copy of each read. Its being ready does
// not mean the page's first reads are saved, and blocking one without a copy
// leaves it failing through its retries instead of answering from the device.
async function savedByWorker(page: Page, ...urls: string[]) {
  for (const url of urls) {
    await expect.poll(() => page.evaluate(async (url) => !!(await caches.match(url)), url)).toBe(true);
  }
}
// The rows the server doesn't have the latest change of yet, which carry a
// "not saved" marker: waiting adds among them, as they sit among the items.
const notSaved = (page: Page) => page.getByRole("listitem").filter({ has: page.getByRole("img", { name: "Not saved" }) });

for (const entry of ["/", "/groceries"]) {
  test(`opening ${entry} caches every unopened grocery list and keeps waiting checks across reload`, async ({ page, context, request }) => {
    const recipe = await request.post("/api/recipes", { data: { name: "Soup", servings: 1, ingredients: [{ name: "Carrots", amount: 4, unit: "kg" }] } });
    const plan = await createPlan(request, "Offline cooking");
    await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: (await recipe.json()).id, servings: 1 }] }] });
    const first = await (await request.post("/api/grocery-lists", { data: { name: "First shop", planId: plan.id } })).json();
    const second = await (await request.post("/api/grocery-lists", { data: { name: "Second shop", planId: plan.id } })).json();
    await page.goto(entry);
    if (entry === "/") await expect(page).toHaveURL(/\/intake$/);
    else await expect(page.getByRole("link", { name: /Second shop/ })).toBeVisible();
    for (const id of [first.id, second.id]) {
      await expect.poll(() => page.evaluate(async (url) => !!(await caches.match(url)), `/api/grocery-lists/${id}`)).toBe(true);
    }
    await context.setOffline(true);
    if (entry === "/") await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" }).click();
    await page.getByRole("link", { name: /First shop/ }).click();
    const check = page.getByRole("checkbox", { name: "carrots in the cart" });
    await expect(check).not.toBeChecked();
    await check.click();
    await expect(check).toBeChecked();
    await expect(page.getByRole("status", { name: "Offline status" })).toContainText("1 change waiting");
    await page.reload();
    await expect(check).toBeChecked();
    await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" }).click();
    await page.getByRole("link", { name: /Second shop/ }).click();
    await expect(check).not.toBeChecked();
    await check.click();
    await expect(page.getByRole("status", { name: "Offline status" })).toContainText("2 changes waiting");
    await context.setOffline(false);
    await expect.poll(async () => (await (await request.get(`/api/grocery-lists/${first.id}`)).json()).items[0].checked).toBe(true);
    await expect.poll(async () => (await (await request.get(`/api/grocery-lists/${second.id}`)).json()).items[0].checked).toBe(true);
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await page.reload();
    await expect(check).toBeChecked();
  });
}

type Item = { id: number; name: string; checked: boolean };
async function serverItems(request: APIRequestContext, id: number): Promise<Item[]> {
  return (await (await request.get(`/api/grocery-lists/${id}`)).json()).items;
}

type GroceryReadGate = { started: boolean; wait: Promise<undefined>; release: () => void };
declare global {
  interface Window { groceryReadGates: Map<string, GroceryReadGate> }
}

// Pause a browser read before it reaches the worker, so its network timeout
// cannot deliver an offline copy before the test releases the read.
async function installGroceryReadGates(page: Page) {
  await page.addInitScript(() => {
    const gates = window.groceryReadGates = new Map<string, GroceryReadGate>();
    const fetch = window.fetch;
    window.fetch = async (input, init) => {
      const path = new URL(input instanceof Request ? input.url : input, location.href).pathname;
      const gate = gates.get(path);
      if (gate && !gate.started) {
        gate.started = true;
        await gate.wait;
      }
      return fetch(input, init);
    };
  });
}

async function holdGroceryRead(page: Page, path: string) {
  await page.evaluate((path) => {
    const gate = Promise.withResolvers<undefined>();
    window.groceryReadGates.set(path, { started: false, wait: gate.promise, release: () => gate.resolve(undefined) });
  }, path);
  return {
    started: () => expect.poll(() => page.evaluate((path) =>
      window.groceryReadGates.get(path)?.started, path)).toBe(true),
    release: async () => {
      const read = page.waitForResponse((response) => response.url().endsWith(path));
      await page.evaluate((path) => window.groceryReadGates.get(path)?.release(), path);
      return read;
    },
  };
}

for (const confirmation of ["offline copy", "server"] as const) {
  const outcome = confirmation === "server" ? "a server confirmation clears" : "an offline copy from replay keeps";
  for (const first of ["confirming read", "other list's read"] as const) {
    test(`${outcome} the waiting check when the ${first} finishes first`, async ({ page, context, request }) => {
      const created = await (await request.post("/api/grocery-lists", { data: { name: "Today's shop" } })).json();
      const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples" } })).json();
      const other = await (await request.post("/api/grocery-lists", { data: { name: "Tomorrow's shop" } })).json();
      const path = `/api/grocery-lists/${list.id}`;
      const otherPath = `/api/grocery-lists/${other.id}`;
      await installGroceryReadGates(page);
      await page.clock.install();
      await page.goto("/groceries");
      for (const url of [path, otherPath]) {
        await expect.poll(() => page.evaluate(async (url) => !!(await caches.match(url)), url)).toBe(true);
      }

      const today = page.getByRole("link", { name: /Today's shop/ });
      const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
      const sync = page.getByRole("status", { name: "Sync status" });
      const offline = page.getByRole("status", { name: "Offline status" });
      const nextReadOfToday = () => page.waitForResponse((response) => response.url().endsWith(path));
      await Promise.all([nextReadOfToday(), today.click()]);
      await expect(apples).not.toBeChecked();
      // Keep interval-driven reads out of the two-response schedule.
      const runningAt = await page.evaluate(() => Date.now());
      await page.clock.pauseAt(runningAt + 1_000);

      const written = Promise.withResolvers<undefined>();
      const releaseWrite = Promise.withResolvers<undefined>();
      await context.route(`**${path}/checks`, async (route) => {
        const response = await route.fetch();
        expect(response.ok()).toBe(true);
        written.resolve(undefined);
        await releaseWrite.promise;
        await route.fulfill({ response });
      }, { times: 1 });
      try {
        await apples.click();
        await written.promise;
        expect((await serverItems(request, list.id)).map(({ name, checked }) => [name, checked])).toEqual([["Apples", true]]);
        await expect(sync).toHaveText("1 change waiting");

        const otherRead = await holdGroceryRead(page, otherPath);
        // The picker starts an unrelated detail prefetch. Come back to the
        // changed list while that read and the check write are still in flight.
        await Promise.all([nextReadOfToday(), page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" }).click()]);
        await otherRead.started();
        await Promise.all([nextReadOfToday(), today.click()]);
        await expect(sync).toHaveText("1 change waiting");
        const confirmingRead = await holdGroceryRead(page, path);
        const offlinePath = confirmation === "offline copy" ? path : otherPath;
        await context.route(`**${offlinePath}`, (route) => route.abort());
        releaseWrite.resolve(undefined);
        await confirmingRead.started();

        const reads = first === "confirming read" ? [confirmingRead, otherRead] : [otherRead, confirmingRead];
        let expectedStatus = "1 change waiting";
        for (const read of reads) {
          const response = await read.release();
          await response.finished();
          const fromOfflineCopy = response.url().endsWith(offlinePath);
          expect(response.headers()["x-ziva-from-cache"] === "true").toBe(fromOfflineCopy);
          if (fromOfflineCopy) await expect(offline).toBeVisible();
          else await expect(offline).toHaveCount(0);
          if (read === confirmingRead && confirmation === "server") expectedStatus = "Everything is saved";
          await expect(sync).toHaveText(expectedStatus);
        }
        await expect(apples).toBeChecked();
      } finally {
        releaseWrite.resolve(undefined);
      }
    });
  }
}

test("replay waits for a server pre-read and sends the check when the shopper retries", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Retry shop" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples" } })).json();
  const path = `/api/grocery-lists/${list.id}`;
  await page.goto(`/groceries/${list.id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(apples).not.toBeChecked();
  await expect.poll(() => page.evaluate(async (url) => !!(await caches.match(url)), path)).toBe(true);

  await context.route(`**${path}`, (route) => route.abort());
  const offline = page.getByRole("status", { name: "Offline status" });
  const preRead = page.waitForResponse((response) =>
    response.url().endsWith(path) && response.headers()["x-ziva-from-cache"] === "true");
  await apples.click();
  await preRead;
  await expect(offline).toContainText("1 change waiting");
  expect((await serverItems(request, list.id)).map(({ name, checked }) => [name, checked])).toEqual([["Apples", false]]);

  await context.unroute(`**${path}`);
  await offline.getByRole("button", { name: "Retry" }).click();
  await expect(sync).toHaveText("Everything is saved");
  await expect(apples).toBeChecked();
  expect((await serverItems(request, list.id)).map(({ name, checked }) => [name, checked])).toEqual([["Apples", true]]);
});

test("waiting checks apply to a list changed elsewhere and keep both changes, with no dialog", async ({ page, context, request }) => {
  const recipe = await request.post("/api/recipes", { data: { name: "Breakfast", servings: 1, ingredients: [{ name: "Milk", amount: 1, unit: "l" }, { name: "Oats", amount: 50, unit: "g" }] } });
  const plan = await createPlan(request, "Changed shop");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: (await recipe.json()).id, servings: 1 }] }] });
  const list = await (await request.post("/api/grocery-lists", { data: { planId: plan.id } })).json();
  await page.goto(`/groceries/${list.id}`);
  const milk = page.getByRole("checkbox", { name: "milk in the cart" });
  await expect(milk).not.toBeChecked();
  await context.setOffline(true);
  await milk.click();
  await expect(milk).toBeChecked();
  await page.reload();
  await expect(milk).toBeChecked();
  // Another device renames the list, adds an item and checks something else.
  expect((await request.patch(`/api/grocery-lists/${list.id}`, { data: { name: "Renamed shop" } })).ok()).toBe(true);
  expect((await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: "Bread" } })).ok()).toBe(true);
  const oats = list.items.find((item: Item) => item.name === "oats");
  expect((await request.put(`/api/grocery-lists/${list.id}/checks`, { data: { checks: [{ id: oats.id, checked: true }] } })).ok()).toBe(true);
  await context.setOffline(false);
  await expect.poll(async () => (await serverItems(request, list.id)).find((item) => item.name === "milk")?.checked).toBe(true);
  const saved = await (await request.get(`/api/grocery-lists/${list.id}`)).json();
  expect(saved.name).toBe("Renamed shop");
  expect(saved.items.map((item: Item) => [item.name, item.checked])).toEqual(expect.arrayContaining([["milk", true], ["oats", true], ["Bread", false]]));
  await expect(page.getByRole("heading", { name: "Renamed shop" })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "oats in the cart" })).toBeChecked();
  await expect(page.getByRole("checkbox", { name: "Bread in the cart" })).not.toBeChecked();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.reload();
  await expect(milk).toBeChecked();
});

test("a check write whose reply is lost is sent again and ends saved, with no dialog", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Lost reply" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } })).json();
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  await expect(apples).not.toBeChecked();
  let writes = 0;
  await context.route(`**/api/grocery-lists/${list.id}/checks`, async (route) => {
    writes++;
    if (writes > 1) { await route.continue(); return; }
    // The server saves the checks, but the device never hears back.
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    await route.abort();
  });
  await apples.click();
  await expect(apples).toBeChecked();
  // The lost reply makes the server look unreachable, so the next send waits for an interval.
  await advanceUntil(page, () => expect(writes).toBeGreaterThan(1));
  await expect.poll(async () => (await serverItems(request, list.id)).find((item) => item.name === "Apples")?.checked).toBe(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toHaveCount(0);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(apples).toBeChecked();
  await page.reload();
  await expect(apples).toBeChecked();
});

test("an empty server error on a write leaves the check waiting until Retry saves it", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Unavailable shop" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples" } })).json();
  await page.goto(`/groceries/${list.id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(apples).not.toBeChecked();
  let failWrites = true;
  await context.route(`**/api/grocery-lists/${list.id}/checks`, async (route) => {
    if (failWrites) await route.fulfill({ status: 503, headers: { "content-length": "0" } });
    else await route.continue();
  });
  await apples.click();
  const retry = page.getByRole("button", { name: "Retry" });
  await expect(retry).toBeEnabled();
  await expect(sync).toHaveText("1 change waiting");
  await expect(apples).toBeChecked();
  expect((await serverItems(request, list.id)).map((item) => item.checked)).toEqual([false]);

  failWrites = false;
  await retry.click();
  await expect(sync).toHaveText("Everything is saved");
  expect((await serverItems(request, list.id)).map((item) => item.checked)).toEqual([true]);
});

test("a stalled check write is abandoned after ten seconds and later changes are still sent", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Stalled shop" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } })).json();
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  const bread = page.getByRole("checkbox", { name: "Bread in the cart" });
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(apples).not.toBeChecked();
  let writes = 0;
  let release = () => {};
  const held = new Promise<void>((resolve) => { release = resolve; });
  await context.route(`**/api/grocery-lists/${list.id}/checks`, async (route) => {
    writes++;
    if (writes > 1) { await route.continue(); return; }
    // The connection stalls: this write never gets an answer.
    await held;
    await route.abort().catch(() => {});
  });
  try {
    await apples.click();
    await expect.poll(() => writes).toBe(1);
    await bread.click();
    await expect(sync).toHaveText("2 changes waiting");
    await page.clock.fastForward(9_000);
    expect(writes).toBe(1);
    await page.clock.fastForward(1_500);
    await expect.poll(async () => (await serverItems(request, list.id)).map((item) => [item.name, item.checked])).toEqual([["Apples", true], ["Bread", true]]);
    await expect(sync).toHaveText("Everything is saved");
    expect(writes).toBe(2);
  } finally { release(); }
});

test("a stalled add write is abandoned after ten seconds and the add is still saved once", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Stalled add" } })).json();
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(sync).toHaveText("Everything is saved");
  let writes = 0;
  let release = () => {};
  const held = new Promise<void>((resolve) => { release = resolve; });
  await context.route(`**/api/grocery-lists/${list.id}/items`, async (route) => {
    writes++;
    if (writes > 1) { await route.continue(); return; }
    // The connection stalls: this write never gets an answer.
    await held;
    await route.abort().catch(() => {});
  });
  try {
    await page.getByRole("textbox", { name: "Quick add" }).fill("2 lemons");
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await expect.poll(() => writes).toBe(1);
    await expect(sync).toHaveText("1 change waiting");
    await page.clock.fastForward(9_000);
    expect(writes).toBe(1);
    await page.clock.fastForward(1_500);
    await expect.poll(async () => (await serverItems(request, list.id)).map((item) => [item.name, (item as Item & { amount?: number }).amount])).toEqual([["lemons", 2]]);
    await expect(sync).toHaveText("Everything is saved");
    expect(writes).toBe(2);
  } finally { release(); }
});

test("while the server is unreachable the device asks less and less often, and again at once when there is a reason to", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Long shop" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } })).json();
  await page.clock.install();
  // Counts the page's requests still on their way, so moving the clock can wait
  // for the asks it caused to finish instead of pausing a fixed while every step.
  await page.addInitScript(() => {
    const inFlight = { count: 0 };
    Object.assign(window, { inFlight });
    const fetch = window.fetch.bind(window);
    window.fetch = (...args) => {
      inFlight.count++;
      return fetch(...args).finally(() => { inFlight.count--; });
    };
  });
  await page.goto(`/groceries/${list.id}`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  // The service worker answers this load, so it keeps a copy to fall back to.
  await page.reload();
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  const strip = page.getByRole("status", { name: "Offline status" });
  await expect(apples).not.toBeChecked();

  // From here on the device's clock only moves when the test moves it, so every
  // read below is either due by the clock or caused by something the shopper did.
  let now = await page.evaluate(() => Date.now()) + 1000;
  await page.clock.pauseAt(now);
  const inFlight = () => page.evaluate(() => (window as unknown as { inFlight: { count: number } }).inFlight.count);
  async function wait(ms: number) {
    for (let waited = 0; waited < ms; waited += 500) {
      await page.clock.runFor(500);
      now += 500;
      // An ask that came due is answered, and the next one scheduled, before the
      // clock moves again. A short pause covers the work after its answer.
      while (await inFlight() > 0) await new Promise((resolve) => setTimeout(resolve, 5));
      await new Promise((resolve) => setTimeout(resolve, 5));
    }
  }
  const reads: number[] = [];
  // The server is unreachable while the device still reports a connection.
  await context.route("**/api/current-plan/view", (route) => route.abort());
  await context.route(`**/api/grocery-lists/${list.id}`, async (route) => { reads.push(now); await route.abort(); });
  await apples.click();
  await expect(strip).toBeVisible();
  const since = now;
  await wait(70_000);
  // Two loops ask: one sends the waiting check and one refreshes the list. At
  // 15 seconds each asks at most three times in 45 seconds; at 2 or 8 seconds
  // they would ask far more often.
  const late = reads.filter((at) => at >= since + 20_000 && at < since + 65_000);
  expect(late.length).toBeGreaterThanOrEqual(4);
  expect(late.length).toBeLessThanOrEqual(6);

  // Zero-delay timers still run, so nothing waits on the clock but the intervals.
  async function readsSoFar() {
    await page.clock.runFor(1);
    now += 1;
    return reads.length;
  }

  // A new check or add while the server is unreachable does not ask.
  let before = reads.length;
  await page.getByRole("checkbox", { name: "Bread in the cart" }).click();
  await page.getByRole("textbox", { name: "Quick add" }).fill("Cheese");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("3 changes waiting");
  for (let tick = 0; tick < 10; tick++) {
    expect(await readsSoFar()).toBe(before);
    await new Promise((resolve) => setTimeout(resolve, 100));
  }

  // Retry, returning to the app and a connection each ask at once, both for the
  // waiting changes and for the list.
  await strip.getByRole("button", { name: "Retry" }).click();
  await expect.poll(readsSoFar).toBeGreaterThanOrEqual(before + 2);
  before = reads.length;
  await page.evaluate(() => {
    // The shopper switches to another app and back.
    Object.defineProperty(document, "visibilityState", { configurable: true, get: () => "hidden" });
    document.dispatchEvent(new Event("visibilitychange", { bubbles: true }));
    Reflect.deleteProperty(document, "visibilityState");
    document.dispatchEvent(new Event("visibilitychange", { bubbles: true }));
  });
  await expect.poll(readsSoFar).toBeGreaterThanOrEqual(before + 2);
  before = reads.length;
  await context.setOffline(true);
  await context.setOffline(false);
  await expect.poll(readsSoFar).toBeGreaterThanOrEqual(before + 2);

  // The server comes back: within one interval the strip goes, editing returns
  // and the waiting changes are saved, with nothing tapped.
  await context.unroute("**/api/current-plan/view");
  await context.unroute(`**/api/grocery-lists/${list.id}`);
  await wait(16_000);
  await expect(strip).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Apples", exact: true })).toBeEnabled();
  await expect.poll(async () => (await serverItems(request, list.id)).map((item) => [item.name, item.checked]).sort()).toEqual([["Apples", true], ["Bread", true], ["Cheese", false]]);
});

test("an item added offline waits on the device across a reload, then is saved before waiting checks and combined with the same item", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Remembered shop" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "500ml milk\nBread" } })).json();
  await page.goto(`/groceries/${list.id}`);
  const bread = page.getByRole("checkbox", { name: "Bread in the cart" });
  const toBuy = page.getByText(/\d+ of \d+ to buy/);
  const sync = page.getByRole("status", { name: "Sync status" });
  const strip = page.getByRole("status", { name: "Offline status" });
  const waiting = notSaved(page);
  await expect(toBuy).toHaveText("2 of 2 to buy");
  await context.setOffline(true);
  await expect(strip).toBeVisible();
  const quickAdd = page.getByRole("textbox", { name: "Quick add" });
  await quickAdd.fill("250ml Milk");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await expect(quickAdd).toHaveValue("");
  await expect(waiting).toHaveText([/^250ml Milk/]);
  await bread.click();
  await expect(toBuy).toHaveText("2 of 3 to buy");
  await expect(sync).toHaveText("2 changes waiting");
  await expect(strip).toContainText("2 changes waiting");
  for (const [mode, list] of [["By recipe", "Added by hand grocery items"], ["Custom", "Grocery items"], ["A–Z", "Grocery items"]]) {
    await page.getByRole("tab", { name: mode }).click();
    await expect(page.getByRole("list", { name: list, exact: true }).getByRole("checkbox", { name: "250ml Milk in the cart" })).toBeVisible();
  }
  await page.reload();
  await expect(notSaved(page).filter({ hasText: "250ml Milk" })).toHaveCount(1);
  await expect(sync).toHaveText("2 changes waiting");

  const writes: string[] = [];
  await context.route(`**/api/grocery-lists/${list.id}/**`, async (route) => {
    if (route.request().method() !== "GET") writes.push(new URL(route.request().url()).pathname.split("/").pop() ?? "");
    await route.continue();
  });
  await context.setOffline(false);
  await expect(sync).toHaveText("Everything is saved", { timeout: 15000 });
  expect(writes).toEqual(["items", "checks"]);
  expect((await serverItems(request, list.id)).map((item) => [item.name, (item as Item & { amount?: number }).amount, item.checked]).sort()).toEqual([["Bread", undefined, true], ["milk", 750, false]]);
  await expect(waiting).toHaveCount(0);
  await expect(page.getByRole("checkbox", { name: "milk in the cart" })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "250ml Milk in the cart" })).toHaveCount(0);
  await expect(toBuy).toHaveText("1 of 2 to buy");
  await page.reload();
  await expect(waiting).toHaveCount(0);
  await expect(toBuy).toHaveText("1 of 2 to buy");
});

test("a waiting add checked offline is saved already checked", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Checked waiting" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples" } })).json();
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeVisible();
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  const quickAdd = page.getByRole("textbox", { name: "Quick add" });
  for (const text of ["Cheese", "2 lemons"]) {
    await quickAdd.fill(text);
    await page.getByRole("button", { name: "Add", exact: true }).click();
  }
  const cheese = page.getByRole("checkbox", { name: "Cheese in the cart" });
  const lemons = page.getByRole("checkbox", { name: "2 lemons in the cart" });
  const toBuy = page.getByText(/\d+ of \d+ to buy/);
  await expect(toBuy).toHaveText("3 of 3 to buy");
  await cheese.click();
  await expect(cheese).toBeChecked();
  await lemons.click();
  await lemons.click();
  await expect(lemons).not.toBeChecked();
  await expect(toBuy).toHaveText("2 of 3 to buy");
  // Checking a waiting add changes the add itself, not a separate check.
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("2 changes waiting");
  await page.reload();
  await expect(cheese).toBeChecked();
  await expect(lemons).not.toBeChecked();
  await context.setOffline(false);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved", { timeout: 15000 });
  expect((await serverItems(request, list.id)).map((item) => [item.name, item.checked]).sort()).toEqual([["Apples", false], ["Cheese", true], ["lemons", false]]);
  await expect(page.getByRole("checkbox", { name: "Cheese in the cart" })).toBeChecked();
  await expect(toBuy).toHaveText("2 of 3 to buy");
});

test("a waiting add removed offline never reaches the server, even after a reload", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Typo shop" } })).json();
  await page.goto(`/groceries/${list.id}`);
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(sync).toHaveText("Everything is saved");
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  const quickAdd = page.getByRole("textbox", { name: "Quick add" });
  for (const text of ["Chese", "Cheese"]) {
    await quickAdd.fill(text);
    await page.getByRole("button", { name: "Add", exact: true }).click();
  }
  const waiting = notSaved(page);
  await expect(sync).toHaveText("2 changes waiting");
  await page.getByRole("button", { name: "Chese", exact: true }).click();
  await page.getByRole("button", { name: "Remove", exact: true }).click();
  await expect(waiting).toHaveText([/^Cheese/]);
  await expect(sync).toHaveText("1 change waiting");
  await page.reload();
  await expect(waiting).toHaveText([/^Cheese/]);
  const sent: string[] = [];
  await context.route(`**/api/grocery-lists/${list.id}/items`, async (route) => { sent.push(route.request().postDataJSON().text); await route.continue(); });
  await context.setOffline(false);
  await expect(sync).toHaveText("Everything is saved", { timeout: 15000 });
  expect(sent).toEqual(["Cheese"]);
  expect((await serverItems(request, list.id)).map((item) => item.name)).toEqual(["Cheese"]);
});

test("a refused add stays visible with the server's reason, is not retried and can be removed", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Refused shop" } })).json();
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(sync).toHaveText("Everything is saved");
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  const quickAdd = page.getByRole("textbox", { name: "Quick add" });
  for (const text of ["0 eggs", "Bread"]) {
    await quickAdd.fill(text);
    await page.getByRole("button", { name: "Add", exact: true }).click();
  }
  await expect(sync).toHaveText("2 changes waiting");
  const sent: string[] = [];
  let reads = 0;
  await context.route(`**/api/grocery-lists/${list.id}/items`, async (route) => { sent.push(route.request().postDataJSON().text); await route.continue(); });
  await context.route(`**/api/grocery-lists/${list.id}`, async (route) => { reads++; await route.continue(); });
  await context.setOffline(false);
  // The refusal does not hold up the adds made after it.
  await advanceUntil(page, () => expect(sync).toHaveText("1 change not saved", settled));
  const refused = page.getByRole("listitem").filter({ hasText: "Not saved:" });
  await expect(refused).toHaveCount(1);
  await expect(refused).toContainText("0 eggs");
  await expect(refused).toContainText("Not saved: Use a name and an amount greater than zero; recipe items need an amount.");
  await expect(sync).toHaveText("1 change not saved");
  // More rounds of asking the server pass without sending it again, also after
  // a reload, which asks at once.
  let before = reads;
  await advanceUntil(page, () => expect(reads).toBeGreaterThanOrEqual(before + 2));
  expect(sent).toEqual(["0 eggs", "Bread"]);
  await page.reload();
  await expect(refused).toContainText("Not saved: Use a name and an amount greater than zero");
  before = reads;
  await advanceUntil(page, () => expect(reads).toBeGreaterThanOrEqual(before + 1));
  expect(sent).toEqual(["0 eggs", "Bread"]);
  await refused.getByRole("button", { name: "Dismiss the change to 0 eggs that was not saved" }).click();
  await expect(refused).toHaveCount(0);
  await expect(page.getByRole("checkbox", { name: "0 eggs in the cart" })).toHaveCount(0);
  await expect(sync).toHaveText("Everything is saved");
  expect((await serverItems(request, list.id)).map((item) => item.name)).toEqual(["Bread"]);
});

test("a waiting add the server already has is shown and counted once while its reply is late", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Late reply" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples" } })).json();
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeVisible();
  let saved = () => {};
  const added = new Promise<void>((resolve) => { saved = resolve; });
  let release = () => {};
  const held = new Promise<void>((resolve) => { release = resolve; });
  await context.route(`**/api/grocery-lists/${list.id}/items`, async (route) => {
    // The server adds the item, but its reply is slow to reach the device.
    const response = await route.fetch();
    saved();
    await held;
    await route.fulfill({ response }).catch(() => {});
  });
  try {
    await page.getByRole("textbox", { name: "Quick add" }).fill("2 lemons");
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await added;
    // The list's own refresh reads the list with the item in it meanwhile.
    await advanceUntil(page, () => expect(page.getByRole("list", { name: "Grocery items", exact: true }).getByRole("checkbox", { name: "lemons in the cart" })).toBeVisible(settled));
    await expect(page.getByRole("checkbox", { name: "2 lemons in the cart" })).toHaveCount(0);
    await expect(page.getByText(/\d+ of \d+ to buy/)).toHaveText("2 of 2 to buy");
  } finally { release(); }
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  expect((await serverItems(request, list.id)).map((item) => item.name).sort()).toEqual(["Apples", "lemons"]);
});

test("a quick add whose reply is lost waits and is sent again by itself, and is added once", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Lost add" } })).json();
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  let adds = 0;
  await context.route(`**/api/grocery-lists/${list.id}/items`, async (route) => {
    adds++;
    if (adds > 1) { await route.continue(); return; }
    // The server adds the item, but the device never hears back.
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    await route.abort();
  });
  const quickAdd = page.getByRole("textbox", { name: "Quick add" });
  const add = page.getByRole("button", { name: "Add", exact: true });
  const sync = page.getByRole("status", { name: "Sync status" });
  await quickAdd.fill("2 lemons");
  await add.click();
  await expect(quickAdd).toHaveValue("");
  await expect(notSaved(page)).toContainText("2 lemons");
  await advanceUntil(page, async () => {
    await expect(page.getByRole("checkbox", { name: "lemons in the cart" })).toBeVisible(settled);
    await expect(sync).toHaveText("Everything is saved", settled);
  });
  expect(adds).toBe(2);
  expect((await serverItems(request, list.id)).map((item) => [item.name, (item as Item & { amount?: number }).amount])).toEqual([["lemons", 2]]);
  // A new add is a new item, even with the same text.
  await quickAdd.fill("2 lemons");
  await add.click();
  await expect(quickAdd).toHaveValue("");
  await expect.poll(async () => (await serverItems(request, list.id)).map((item) => (item as Item & { amount?: number }).amount)).toEqual([4]);
  await expect(page.getByRole("checkbox", { name: "2 lemons in the cart" })).toHaveCount(0);
  await expect(page.getByText("1 of 1 to buy")).toBeVisible();
});

test("a waiting add checked after its reply was lost arrives on the server checked, and is added once", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Lost then checked" } })).json();
  await page.goto(`/groceries/${list.id}`);
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(sync).toHaveText("Everything is saved");
  let adds = 0;
  await context.route(`**/api/grocery-lists/${list.id}/items`, async (route) => {
    adds++;
    if (adds > 1) { await route.continue(); return; }
    // The server adds the item unchecked, then the connection drops before the
    // device hears back.
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    await context.setOffline(true);
    await route.abort();
  });
  await page.getByRole("textbox", { name: "Quick add" }).fill("2 lemons");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  const lemons = page.getByRole("checkbox", { name: "2 lemons in the cart" });
  await lemons.click();
  await expect(lemons).toBeChecked();
  await context.setOffline(false);
  await expect(sync).toHaveText("Everything is saved", { timeout: 15000 });
  expect(adds).toBeGreaterThan(1);
  expect((await serverItems(request, list.id)).map((item) => [item.name, (item as Item & { amount?: number }).amount, item.checked])).toEqual([["lemons", 2, true]]);
  await expect(page.getByRole("checkbox", { name: "lemons in the cart" })).toBeChecked();
});

test("a waiting add checked while it is being sent arrives on the server checked, and is added once", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Checked in flight" } })).json();
  await page.goto(`/groceries/${list.id}`);
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(sync).toHaveText("Everything is saved");
  let adds = 0;
  let sending = () => {};
  const sent = new Promise<void>((resolve) => { sending = resolve; });
  let release = () => {};
  const held = new Promise<void>((resolve) => { release = resolve; });
  await context.route(`**/api/grocery-lists/${list.id}/items`, async (route) => {
    adds++;
    if (adds > 1) { await route.continue(); return; }
    // The add is on its way, unchecked, when the shopper checks it.
    sending();
    await held;
    await route.continue();
  });
  try {
    await page.getByRole("textbox", { name: "Quick add" }).fill("2 lemons");
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await sent;
    const lemons = page.getByRole("checkbox", { name: "2 lemons in the cart" });
    await lemons.click();
    await expect(lemons).toBeChecked();
  } finally { release(); }
  await expect.poll(async () => (await serverItems(request, list.id)).map((item) => [item.name, (item as Item & { amount?: number }).amount, item.checked]), { timeout: 15000 }).toEqual([["lemons", 2, true]]);
  await expect(sync).toHaveText("Everything is saved");
  await expect(page.getByRole("checkbox", { name: "lemons in the cart" })).toBeChecked();
});

test("a delayed answer to an older read does not uncheck a saved check", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Slow shop" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } })).json();
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  await expect(apples).not.toBeChecked();
  let reads = 0;
  let hold = true;
  let readHeld = () => {};
  let isHeld = false;
  const held = new Promise<void>((resolve) => { readHeld = resolve; }).then(() => { isHeld = true; });
  let release = () => {};
  const released = new Promise<void>((resolve) => { release = resolve; });
  await context.route(`**/api/grocery-lists/${list.id}`, async (route) => {
    reads++;
    if (!hold) { await route.continue(); return; }
    hold = false;
    // The server answers before the check, but the answer reaches the device late.
    const response = await route.fetch();
    readHeld();
    await released;
    await route.fulfill({ response }).catch(() => {});
  });
  try {
    // The list's own refresh makes the read that is held.
    await advanceUntil(page, () => expect(isHeld).toBe(true));
    await held;
    await apples.click();
    await expect.poll(async () => (await serverItems(request, list.id)).find((item) => item.name === "Apples")?.checked).toBe(true);
    await advanceUntil(page, () => expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved", settled));
    await expect(apples).toBeChecked();
    await page.evaluate(() => {
      const box = document.querySelector('[aria-label="Apples in the cart"]');
      if (!box) throw new Error("missing checkbox");
      const flicked = { seen: false };
      Object.assign(window, { flicked });
      new MutationObserver(() => { if (box.getAttribute("aria-checked") !== "true") flicked.seen = true; }).observe(box, { attributes: true });
    });
    const before = reads;
    release();
    // Reads of one list wait for each other, so a second read after the release
    // means the late answer has been handled.
    await advanceUntil(page, () => expect(reads).toBeGreaterThan(before + 1));
    await expect(apples).toBeChecked();
    expect(await page.evaluate(() => (window as unknown as { flicked: { seen: boolean } }).flicked.seen)).toBe(false);
  } finally { release(); }
});

test("going offline after seeing a newer grocery list never shows an older cached copy", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Cached shop" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } })).json();
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  await expect(apples).not.toBeChecked();
  const savedOnDevice = page.getByText(/^Saved on this device/).locator("time");
  await expect(savedOnDevice).toHaveAttribute("datetime", /.+/);
  const originalSavedAt = await savedOnDevice.getAttribute("datetime");
  // From here on the worker passes answers on without caching them, so its copy
  // stays at the version from before the check.
  await context.route(`**/api/grocery-lists/${list.id}`, async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, status: 203 });
  });
  const applesId = list.items.find((item: Item) => item.name === "Apples").id;
  expect((await request.put(`/api/grocery-lists/${list.id}/checks`, { data: { checks: [{ id: applesId, checked: true }] } })).ok()).toBe(true);
  await advanceUntil(page, () => expect(apples).toBeChecked(settled));
  const newerSavedAt = await savedOnDevice.getAttribute("datetime") ?? "";
  expect(newerSavedAt > (originalSavedAt ?? "")).toBe(true);
  await context.unroute(`**/api/grocery-lists/${list.id}`);
  let cachedReads = 0;
  page.on("response", (response) => {
    if (response.url().endsWith(`/api/grocery-lists/${list.id}`) && response.headers()["x-ziva-from-cache"] === "true") cachedReads++;
  });
  await context.setOffline(true);
  const strip = page.getByRole("status", { name: "Offline status" });
  await expect(strip).toBeVisible();
  // Reads of one list wait for each other, so a second cached read means the first has been handled.
  await advanceUntil(page, () => expect(cachedReads).toBeGreaterThan(1));
  await expect(apples).toBeChecked();
  await expect(savedOnDevice).toHaveAttribute("datetime", newerSavedAt);
  await page.reload();
  await expect(strip).toBeVisible();
  await advanceUntil(page, () => expect(cachedReads).toBeGreaterThan(3));
  await expect(apples).toBeChecked();
  await expect(savedOnDevice).toHaveAttribute("datetime", newerSavedAt);
});

test("waiting checks saved by the previous bundle are still sent after the device updates", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Updated device" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } })).json();
  await page.goto(`/groceries/${list.id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  await expect(apples).not.toBeChecked();
  await context.setOffline(true);
  // The previous bundle kept a base version and the time of the change with its checks.
  const previous = { [list.id]: { baseVersion: "2020-01-01T00:00:00Z", changedAt: new Date().toISOString(), checks: [{ id: list.items.find((item: Item) => item.name === "Apples").id, checked: true }] } };
  await page.evaluate((queues) => localStorage.setItem("grocery-check-queues-v1", JSON.stringify(queues)), previous);
  await page.reload();
  await expect(apples).toBeChecked();
  await context.setOffline(false);
  await expect.poll(async () => (await serverItems(request, list.id)).find((item) => item.name === "Apples")?.checked).toBe(true);
  await expect(page.getByRole("dialog")).toHaveCount(0);
});

test("waiting checks and waiting adds saved by the previous bundle are still sent after the device updates, the add once", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Updated mid-trip" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } })).json();
  await page.goto(`/groceries/${list.id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  await expect(apples).not.toBeChecked();
  await context.setOffline(true);
  const made = new Date().toISOString();
  const checks = { [list.id]: { checks: [{ id: list.items.find((item: Item) => item.name === "Apples").id, checked: true, checkedAt: made }] } };
  const adds = { [list.id]: [{ key: "previous-bundle-add", text: "2 lemons", madeAt: made, checked: false }, { key: "previous-bundle-refused", text: "0 eggs", madeAt: made, checked: false, refused: "Not a grocery." }] };
  await page.evaluate(({ checks, adds }) => {
    localStorage.setItem("grocery-check-queues-v1", JSON.stringify(checks));
    localStorage.setItem("grocery-waiting-adds-v1", JSON.stringify(adds));
  }, { checks, adds });
  await page.reload();
  await expect(apples).toBeChecked();
  await expect(notSaved(page).filter({ hasText: "2 lemons" })).toHaveCount(1);
  await expect(page.getByRole("listitem").filter({ hasText: "0 eggs" })).toContainText("Not saved: Not a grocery.");
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(sync).toHaveText("2 changes waiting · 1 change not saved");
  await page.reload();
  await expect(sync).toHaveText("2 changes waiting · 1 change not saved");
  await context.setOffline(false);
  await expect(sync).toHaveText("1 change not saved", { timeout: 15000 });
  expect((await serverItems(request, list.id)).map((item) => [item.name, item.checked]).sort()).toEqual([["Apples", true], ["Bread", false], ["lemons", false]]);
});

test("a list's waiting checks and waiting adds are sent in the order they were made", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Ordered shop" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } })).json();
  await page.goto(`/groceries/${list.id}`);
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).not.toBeChecked();
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await page.getByRole("checkbox", { name: "Bread in the cart" }).click();
  await page.getByRole("textbox", { name: "Quick add" }).fill("2 lemons");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await page.getByRole("checkbox", { name: "Apples in the cart" }).click();
  await expect(sync).toHaveText("3 changes waiting");
  await page.reload();
  await expect(sync).toHaveText("3 changes waiting");
  const writes: string[] = [];
  await context.route(`**/api/grocery-lists/${list.id}/**`, async (route) => {
    if (route.request().method() !== "GET") writes.push(new URL(route.request().url()).pathname.split("/").pop() ?? "");
    await route.continue();
  });
  await context.setOffline(false);
  await expect(sync).toHaveText("Everything is saved", { timeout: 15000 });
  expect(writes).toEqual(["checks", "items", "checks"]);
  expect((await serverItems(request, list.id)).map((item) => [item.name, item.checked]).sort()).toEqual([["Apples", true], ["Bread", true], ["lemons", false]]);
});

test("online reads use the latest current plan and a stalled network falls back after three seconds", async ({ page, context, request }) => {
  const original = await createPlan(request, "First plan");
  await request.put("/api/current-plan", { data: { planId: original.id } });
  await page.goto("/guide");
  await expect(page.getByText("First plan", { exact: true })).toBeVisible();
  const latest = await createPlan(request, "Latest plan");
  await request.put("/api/current-plan", { data: { planId: latest.id } });
  await page.reload();
  await expect(page.getByText("Latest plan", { exact: true })).toBeVisible();
  await expect(page.getByText("First plan", { exact: true })).toHaveCount(0);

  let release = () => {};
  const held = new Promise<void>((resolve) => { release = resolve; });
  // Context routing includes requests made by the real service worker.
  await context.route("**/api/current-plan/view", async (route) => {
    await held;
    await route.continue().catch(() => {});
  });
  const started = Date.now();
  try {
    await page.reload();
    await expect(page.getByText("Latest plan", { exact: true })).toBeVisible({ timeout: 4500 });
    const elapsed = Date.now() - started;
    expect(elapsed).toBeGreaterThanOrEqual(2800);
    expect(elapsed).toBeLessThan(4500);
  } finally {
    release();
  }
});

test("ziva has an installable manifest and working home-screen icons", async ({ page, context }) => {
  await page.goto("/");
  await page.evaluate(() => navigator.serviceWorker.ready);
  const session = await context.newCDPSession(page);
  const manifest = await session.send("Page.getAppManifest");
  expect(manifest.errors).toEqual([]);
  const data: { name: string; display: string; start_url: string; icons: { src: string; sizes: string }[] } = JSON.parse(manifest.data ?? "{}");
  expect(data).toMatchObject({ name: "ziva", display: "standalone", start_url: "/" });
  expect(data.icons.map((icon) => icon.sizes)).toEqual(expect.arrayContaining(["192x192", "512x512"]));
  for (const icon of data.icons) {
    const dimensions = await page.evaluate(async (src) => {
      const bitmap = await createImageBitmap(await (await fetch(src)).blob());
      return [bitmap.width, bitmap.height];
    }, icon.src);
    const size = Number(icon.sizes.split("x")[0]);
    expect(dimensions).toEqual([size, size]);
  }
  const installability = await session.send("Page.getInstallabilityErrors");
  expect(installability.installabilityErrors).toEqual([]);
});

test("writes need the network and an offline write is never replayed", async ({ page, context, request }) => {
  await page.goto("/");
  await page.evaluate(() => navigator.serviceWorker.ready);
  await context.setOffline(true);
  const failed = await page.evaluate(async () => {
    try {
      await fetch("/api/plans", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: "Offline write" }) });
      return false;
    } catch { return true; }
  });
  expect(failed).toBe(true);
  await context.setOffline(false);
  const status = await page.evaluate(async () => (await fetch("/api/plans", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: "Online write" }) })).status);
  expect(status).toBe(201);
  const plans: { name: string }[] = await (await request.get("/api/plans")).json();
  expect(plans.map((plan) => plan.name)).toEqual(["Online write"]);
});


test("an unavailable worker does not prevent reading online", async ({ page, context, request }) => {
  const plan = await createPlan(request, "Online without a worker");
  await request.put("/api/current-plan", { data: { planId: plan.id } });
  await context.route("**/sw.js", (route) => route.abort());
  await page.goto("/");
  await expect(page).toHaveURL(/\/intake$/);
  await expect(page.getByRole("heading", { name: "Intake", exact: true })).toBeVisible({ timeout: 6500 });
  await page.getByRole("link", { name: "Plans", exact: true }).click();
  await expect(page.getByText("Online without a worker", { exact: true })).toBeVisible({ timeout: 6500 });
});

test("server failure disables editing even with a connected device, and reconnect restores it", async ({ page, context, request }) => {
  const original = await createPlan(request, "Saved plan");
  await request.put("/api/current-plan", { data: { planId: original.id } });
  await page.goto("/guide");
  await expect(page.getByText("Saved plan", { exact: true })).toBeVisible();
  await savedByWorker(page, "/api/current-plan/view");
  await context.route("**/api/current-plan/view", (route) => route.abort());
  await page.reload();
  expect(await page.evaluate(() => navigator.onLine)).toBe(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await page.getByRole("link", { name: "Plans", exact: true }).click();
  const newPlan = page.getByRole("button", { name: "New plan", exact: true });
  await expect(newPlan).toBeDisabled();
  const latest = await createPlan(request, "Reconnected plan");
  await request.put("/api/current-plan", { data: { planId: latest.id } });
  await context.unroute("**/api/current-plan/view");
  await context.setOffline(true);
  await context.setOffline(false);
  await expect(page.getByText("Reconnected plan", { exact: true })).toBeVisible();
  await expect(page.getByRole("status", { name: "Offline status" })).toHaveCount(0);
  await expect(newPlan).toBeEnabled();
  await newPlan.click();
  await expect(page.getByRole("dialog", { name: "New plan" })).toBeVisible();
});

test("saved-list actions recover when its server returns without a network event", async ({ page, context, request }) => {
  const list = await (await request.post("/api/grocery-lists", { data: { name: "Tailscale shop" } })).json();
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("heading", { name: "Tailscale shop" })).toBeVisible();
  await savedByWorker(page, "/api/current-plan/view", `/api/grocery-lists/${list.id}`);
  await context.route("**/api/current-plan/view", (route) => route.abort());
  await context.route(`**/api/grocery-lists/${list.id}`, (route) => route.abort());
  await page.reload();
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  // No list action needs the server, so offline they all stay available.
  await page.getByRole("button", { name: "List actions" }).click();
  for (const action of ["Rename", "Add a plan", "Delete list"]) {
    await expect(page.getByRole("button", { name: action, exact: true })).toBeEnabled();
  }
  await context.unroute(`**/api/grocery-lists/${list.id}`);
  // The current-plan request still fails, and navigator.onLine never changes.
  // The device asks less often while the server is unreachable, so the clock is
  // moved through one of its longer intervals.
  await advanceUntil(page, () => expect(page.getByRole("status", { name: "Offline status" })).toHaveCount(0, settled));
  await expect(page.getByRole("button", { name: "Rename", exact: true })).toBeEnabled();
});

for (const { entry, reads } of [
  { entry: "/plans", reads: ["/api/current-plan/view"] },
  { entry: "/groceries", reads: ["/api/current-plan/view", "/api/grocery-lists"] },
]) {
  test(`the offline strip on ${entry} goes when its server returns without a network event`, async ({ page, context }) => {
    await page.clock.install();
    await page.goto(entry);
    await savedByWorker(page, ...reads);
    await context.route("**/api/current-plan/view", (route) => route.abort());
    await context.route("**/api/grocery-lists", (route) => route.abort());
    await page.reload();
    await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
    await context.unroute("**/api/current-plan/view");
    await context.unroute("**/api/grocery-lists");
    expect(await page.evaluate(() => navigator.onLine)).toBe(true);
    // Moves the clock through one of the longer intervals while the server was unreachable.
    await advanceUntil(page, () => expect(page.getByRole("status", { name: "Offline status" })).toHaveCount(0, settled));
  });
}

test("the offline strip shows only the time for a load from today, and the date with the time for an earlier day", async ({ page, context }) => {
  await page.goto("/groceries");
  await page.evaluate(() => navigator.serviceWorker.ready);
  // The service worker answers this read, so its copy carries the load time.
  await page.reload();
  await expect(page.getByRole("heading", { name: "Groceries" })).toBeVisible();
  await savedByWorker(page, "/api/grocery-lists");
  await context.setOffline(true);
  await page.reload();
  const strip = page.getByRole("status", { name: "Offline status" });
  await expect(strip).toContainText(/Last loaded \d{1,2}:\d{2}/);
  await expect(strip).not.toContainText(/Last loaded [A-Z][a-z]{2} \d{1,2}/);

  // The device's clock moves to the next day, which makes that load an earlier day.
  await page.clock.setFixedTime(new Date(Date.now() + 36 * 60 * 60 * 1000));
  await page.reload();
  await expect(strip).toContainText(/Last loaded [A-Z][a-z]{2} \d{1,2}, \d{1,2}:\d{2}/);
});

test("retrying from the offline strip asks the server again at once", async ({ page, context }) => {
  await page.goto("/plans");
  await savedByWorker(page, "/api/current-plan/view");
  let reads = 0;
  await context.route("**/api/current-plan/view", async (route) => { reads++; await route.abort(); });
  await page.reload();
  const strip = page.getByRole("status", { name: "Offline status" });
  await expect(strip.getByRole("button", { name: "Retry" })).toBeEnabled();
  const before = reads;
  await strip.getByRole("button", { name: "Retry" }).click();
  await expect.poll(() => reads, { timeout: 2000 }).toBeGreaterThan(before);
});

test("deleted lists discard waiting checks without recreating the list", async ({ page, context, request }) => {
  const recipe = await request.post("/api/recipes", { data: { name: "Fruit", servings: 1, ingredients: [{ name: "Apple", amount: 1, unit: "" }] } });
  const plan = await createPlan(request, "Deleted shop");
  await savePlan(request, { ...plan, days: [{ label: "Monday", meals: [{ mealTypeId: await firstMealTypeId(request), recipeId: (await recipe.json()).id, servings: 1 }] }] });
  const list = await (await request.post("/api/grocery-lists", { data: { planId: plan.id } })).json();
  await page.goto(`/groceries/${list.id}`);
  const check = page.getByRole("checkbox", { name: "apple in the cart" });
  await expect(check).toBeVisible();
  await context.setOffline(true);
  await check.click();
  await expect(check).toBeChecked();
  expect((await request.delete(`/api/grocery-lists/${list.id}`)).ok()).toBe(true);
  await context.setOffline(false);
  await expect(page.getByRole("alert")).toBeVisible();
  // The detail's 404 can arrive before replay's read has discarded the queued check.
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toContainText("0 changes waiting");
  expect((await request.get(`/api/grocery-lists/${list.id}`)).status()).toBe(404);
});

test("replay discards changes for a deleted list and keeps it out of the offline picker across reload", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Deleted adds" } })).json();
  await request.post("/api/grocery-lists", { data: { name: "Next shop" } });
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples" } })).json();
  const summaries = "/api/grocery-lists";
  const originalSummaries: unknown = await (await request.get(summaries)).json();
  await page.goto("/groceries");
  await expect.poll(() => page.evaluate(async (url) => !!(await caches.match(url)), summaries)).toBe(true);
  const deletedShop = page.getByRole("link", { name: /Deleted adds/ });
  await deletedShop.click();
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  await expect(apples).toBeVisible();
  await context.setOffline(true);
  await apples.click();
  await page.getByRole("textbox", { name: "Quick add" }).fill("Bread");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await page.getByRole("textbox", { name: "Quick add" }).fill("Eggs");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  const strip = page.getByRole("status", { name: "Offline status" });
  await expect(strip).toContainText("3 changes waiting");
  expect((await request.delete(`/api/grocery-lists/${list.id}`)).ok()).toBe(true);
  let adds = 0;
  await context.route(`**/api/grocery-lists/${list.id}/items`, async (route) => { adds++; await route.continue(); });
  // Detail reaches the server, but the worker still has the old picker copy.
  await context.route(`**${summaries}`, (route) => route.abort());
  await context.setOffline(false);
  await expect(page.getByRole("alert")).toBeVisible();
  await context.setOffline(true);
  await expect(strip).toContainText("0 changes waiting");
  await page.reload();
  await expect(strip).toContainText("0 changes waiting");
  // The read before sending already finds the list gone, so no add is sent.
  expect(adds).toBe(0);
  expect((await request.get(`/api/grocery-lists/${list.id}`)).status()).toBe(404);
  const nextShop = page.getByRole("link", { name: /Next shop/ });
  for (const openPicker of [() => page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" }).click(), () => page.reload()]) {
    const [response] = await Promise.all([
      page.waitForResponse((response) => response.url().endsWith(summaries)),
      openPicker(),
    ]);
    expect(await response.headerValue("X-Ziva-From-Cache")).toBe("true");
    await expect(nextShop).toBeVisible();
    await expect(deletedShop).toHaveCount(0);
  }
  await nextShop.click();
  await expect(page.getByRole("heading", { name: "Next shop" })).toBeVisible();

  // An authoritative summary can show the same list again after a restore.
  await context.unroute(`**${summaries}`);
  await context.route(`**${summaries}`, (route) => route.fulfill({ json: originalSummaries }));
  await context.setOffline(false);
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" }).click();
  await expect(deletedShop).toBeVisible();
});

test("offline, quick add, editing and removing stay enabled while other edits stay disabled with their reason", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Offline edits" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples" } })).json();
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeVisible();
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  const quickAdd = page.getByRole("textbox", { name: "Quick add" });
  await expect(quickAdd).toBeEnabled();
  // Editing and removing items work offline, so the list has no reason line for them.
  await expect(page.getByText("needs the server. You can still", { exact: false })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Apples", exact: true })).toBeEnabled();
  await page.getByRole("tab", { name: "Custom" }).click();
  // Moving works offline.
  await expect(page.getByRole("button", { name: "Reorder Apples" })).toBeEnabled();
  await page.getByRole("button", { name: "List actions" }).click();
  for (const action of ["Rename", "Add a plan", "Delete list"]) {
    await expect(page.getByRole("button", { name: action, exact: true })).toBeEnabled();
  }
  await expect(page.getByRole("dialog", { name: "List actions" }).getByText(/needs? the server/)).toHaveCount(0);
  const listActions = page.getByRole("button", { name: "List actions" });
  await page.getByRole("dialog", { name: "List actions" }).getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(listActions).toBeFocused();
  // Pasting several lines still opens the paste sheet, which works offline too.
  await quickAdd.focus();
  await expect(quickAdd).toBeFocused();
  await page.evaluate(() => {
    const data = new DataTransfer();
    data.setData("text/plain", "milk\neggs");
    document.activeElement?.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true }));
  });
  const sheet = page.getByRole("dialog", { name: "Paste a list" });
  await expect(sheet.getByRole("textbox", { name: "List text" })).toHaveValue("milk\neggs");
  await expect(sheet.getByRole("button", { name: "Preview" })).toBeEnabled();
  await expect(notSaved(page)).toHaveCount(0);
});

test("a waiting check for an item removed elsewhere is dropped quietly", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Changed rows" } })).json();
  const added = await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } });
  expect(added.ok()).toBe(true);
  const list = await added.json();
  await page.goto(`/groceries/${list.id}`);
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toBeVisible();
  await context.setOffline(true);
  await expect(page.getByRole("textbox", { name: "Name", exact: true })).toHaveCount(0);
  await page.getByRole("checkbox", { name: "Apples in the cart" }).click();
  await page.getByRole("checkbox", { name: "Bread in the cart" }).click();
  await expect(page.getByRole("status", { name: "Offline status" })).toContainText("2 changes waiting");
  const apples = list.items.find((item: { name: string }) => item.name === "Apples");
  expect((await request.delete(`/api/grocery-lists/${list.id}/items/${apples.id}`)).ok()).toBe(true);
  await context.setOffline(false);
  await expect.poll(async () => (await serverItems(request, list.id)).map((item) => [item.name, item.checked])).toEqual([["Bread", true]]);
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toHaveCount(0);
  await expect(page.getByRole("checkbox", { name: "Bread in the cart" })).toBeChecked();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  await page.reload();
  await expect(page.getByRole("checkbox", { name: "Apples in the cart" })).toHaveCount(0);
  await expect(page.getByRole("checkbox", { name: "Bread in the cart" })).toBeChecked();
});

for (const confirmation of ["an empty server error", "an offline copy"] as const) {
  test(`a sent check stays waiting across reload when confirmation returns ${confirmation}`, async ({ page, context, request }) => {
    const created = await (await request.post("/api/grocery-lists", { data: { name: "Interrupted shop" } })).json();
    const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } })).json();
    const url = `/api/grocery-lists/${list.id}`;
    await page.goto(`/groceries/${list.id}`);
    const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
    const sync = page.getByRole("status", { name: "Sync status" });
    await expect(apples).not.toBeChecked();
    await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
    await page.reload();
    await expect.poll(() => page.evaluate(async (path) => !!(await caches.match(path)), url)).toBe(true);
    await expect(apples).not.toBeChecked();

    let failReads = false;
    await context.route(`**${url}`, async (route) => {
      if (!failReads) await route.continue();
      else if (confirmation === "an offline copy") await route.abort();
      else await route.fulfill({ status: 503, headers: { "content-length": "0" } });
    });
    await context.route(`**${url}/checks`, async (route) => {
      const response = await route.fetch();
      expect(response.ok()).toBe(true);
      failReads = true;
      await route.fulfill({ response });
    }, { times: 1 });
    const unconfirmed = page.waitForResponse((response) => response.url().endsWith(url) && (
      confirmation === "an offline copy" ? response.headers()["x-ziva-from-cache"] === "true" : response.status() === 503
    ));
    await apples.click();
    await unconfirmed;
    await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
    await expect(sync).toHaveText("1 change waiting");
    expect((await serverItems(request, list.id)).map((item) => [item.name, item.checked])).toEqual([["Apples", true], ["Bread", false]]);

    await context.setOffline(true);
    failReads = false;
    await page.reload();
    await expect(apples).toBeChecked();
    await expect(sync).toHaveText("1 change waiting");
    await context.setOffline(false);
    await expect(sync).toHaveText("Everything is saved");
    await expect(apples).toBeChecked();
  });
}

test("a replacement check and a new check made during a write survive its confirmation", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Busy shop" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } })).json();
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  const bread = page.getByRole("checkbox", { name: "Bread in the cart" });
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(apples).not.toBeChecked();
  const firstSaved = Promise.withResolvers<undefined>();
  const firstReply = Promise.withResolvers<undefined>();
  const nextWrite = Promise.withResolvers<undefined>();
  let writes = 0;
  await context.route(`**/api/grocery-lists/${list.id}/checks`, async (route) => {
    if (++writes > 1) {
      await nextWrite.promise;
      await route.continue();
      return;
    }
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    firstSaved.resolve(undefined);
    await firstReply.promise;
    await route.fulfill({ response });
  });
  try {
    await apples.click();
    await firstSaved.promise;
    await apples.click();
    await bread.click();
    await expect(apples).not.toBeChecked();
    await expect(bread).toBeChecked();
    firstReply.resolve(undefined);
    await advanceUntil(page, () => expect(writes).toBe(2));
    await expect(sync).toHaveText("2 changes waiting");
    expect((await serverItems(request, list.id)).map((item) => [item.name, item.checked])).toEqual([["Apples", true], ["Bread", false]]);
  } finally {
    firstReply.resolve(undefined);
    nextWrite.resolve(undefined);
  }
  await expect(sync).toHaveText("Everything is saved");
  expect((await serverItems(request, list.id)).map((item) => [item.name, item.checked])).toEqual([["Apples", false], ["Bread", true]]);
  await expect(apples).not.toBeChecked();
  await expect(bread).toBeChecked();
});

test("the grocery list shows how many changes are waiting, even when the device is not offline, and then that everything is saved", async ({ page, context, request }) => {
  const created = await (await request.post("/api/grocery-lists", { data: { name: "Sync state" } })).json();
  const list = await (await request.post(`/api/grocery-lists/${created.id}/items`, { data: { text: "Apples\nBread" } })).json();
  await page.clock.install();
  await page.goto(`/groceries/${list.id}`);
  const apples = page.getByRole("checkbox", { name: "Apples in the cart" });
  const bread = page.getByRole("checkbox", { name: "Bread in the cart" });
  const sync = page.getByRole("status", { name: "Sync status" });
  await expect(apples).not.toBeChecked();
  await expect(sync).toHaveText("Everything is saved");
  let release = () => {};
  const held = new Promise<void>((resolve) => { release = resolve; });
  // The server is reachable for reads, but the checks do not reach it yet.
  await context.route(`**/api/grocery-lists/${list.id}/checks`, async (route) => { await held; await route.continue(); });
  try {
    await apples.click();
    await expect(sync).toHaveText("1 change waiting");
    await bread.click();
    await expect(sync).toHaveText("2 changes waiting");
    await expect(page.getByRole("status", { name: "Offline status" })).toHaveCount(0);
  } finally { release(); }
  await advanceUntil(page, () => expect(sync).toHaveText("Everything is saved", settled));
  expect((await serverItems(request, list.id)).map((item) => [item.name, item.checked])).toEqual([["Apples", true], ["Bread", true]]);
  await expect(page.getByRole("status", { name: "Offline status" })).toHaveCount(0);
});
