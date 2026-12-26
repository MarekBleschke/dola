import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

// Opens the list picker online and reloads it once the service worker is in
// charge, so that the worker keeps the reads the device needs offline.
async function openOnline(page: Page) {
  await page.goto("/groceries");
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
}
async function createEmptyList(page: Page) {
  await page.getByRole("button", { name: "New list", exact: true }).click();
  await page.getByRole("button", { name: "Empty list", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Groceries", exact: true })).toBeVisible();
}
async function quickAdd(page: Page, text: string) {
  await page.getByRole("textbox", { name: "Quick add" }).fill(text);
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await expect(page.getByRole("textbox", { name: "Quick add" })).toHaveValue("");
}
type ServerList = { id: number; name: string; key?: string; items: { name: string; checked: boolean }[] };
async function serverLists(request: APIRequestContext): Promise<ServerList[]> {
  const summaries = await (await request.get("/api/grocery-lists")).json() as { id: number }[];
  return Promise.all(summaries.map(async ({ id }) => (await request.get(`/api/grocery-lists/${id}`)).json() as Promise<ServerList>));
}
const contents = (lists: ServerList[]) => lists.map((list) => [list.name, list.items.map((item) => [item.name, item.checked]).sort()]);

test("an empty list created offline opens at once, takes changes across a reload and is saved with them on reconnect", async ({ page, context, request, browser }) => {
  await openOnline(page);
  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await expect(page.getByText("Creating a list needs the server.")).toHaveCount(0);
  await createEmptyList(page);
  const keyed = page.url();
  expect(keyed).not.toMatch(/\/groceries\/\d+$/);
  await expect(page.getByText("Not saved yet")).toBeVisible();
  await quickAdd(page, "Eggs");
  await quickAdd(page, "Bread");
  await page.getByRole("checkbox", { name: "Eggs in the cart" }).click();
  await expect(page.getByText("1 of 2 to buy")).toBeVisible();
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("3 changes waiting");
  await page.reload();
  await expect(page.getByRole("heading", { name: "Groceries", exact: true })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "Eggs in the cart" })).toBeChecked();
  await expect(page.getByText("1 of 2 to buy")).toBeVisible();
  // The list picker shows it, marked as not saved yet.
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries", exact: true }).click();
  await expect(page.getByRole("region", { name: "Saved grocery lists" }).getByRole("link")).toContainText("Not saved yet · 1 of 2 to buy");
  await page.goto(keyed);
  await expect(page.getByText("1 of 2 to buy")).toBeVisible();

  await context.setOffline(false);
  await expect(page).toHaveURL(/\/groceries\/\d+$/, { timeout: 15_000 });
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  await expect(page.getByText("Not saved yet")).toHaveCount(0);
  const saved = await serverLists(request);
  expect(contents(saved)).toEqual([["Groceries", [["Bread", false], ["Eggs", true]]]]);
  expect(page.url()).toMatch(new RegExp(`/groceries/${saved[0]?.id}$`));
  // The list's page under its list key keeps working once the server's id is known.
  await page.goto(keyed);
  await expect(page).toHaveURL(new RegExp(`/groceries/${saved[0]?.id}$`));
  await expect(page.getByRole("checkbox", { name: "Eggs in the cart" })).toBeChecked();
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries", exact: true }).click();
  await expect(page.getByRole("region", { name: "Saved grocery lists" }).getByRole("link")).toHaveCount(1);
  await expect(page.getByRole("region", { name: "Saved grocery lists" }).getByRole("link")).not.toContainText("Not saved yet");
  const otherDevice = await browser.newPage();
  try {
    await otherDevice.goto(keyed);
    await expect(otherDevice).toHaveURL(new RegExp(`/groceries/${saved[0]?.id}$`));
    await expect(otherDevice.getByRole("checkbox", { name: "Eggs in the cart" })).toBeChecked();
  } finally { await otherDevice.close(); }
});

test("a list created offline whose create reply is lost is created once", async ({ page, context, request }) => {
  await openOnline(page);
  await context.setOffline(true);
  await createEmptyList(page);
  await quickAdd(page, "Milk");
  let creates = 0;
  await context.route("**/api/grocery-lists", async (route) => {
    if (route.request().method() !== "POST") { await route.continue(); return; }
    creates++;
    if (creates > 1) { await route.continue(); return; }
    // The server creates the list, but the device never hears back.
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    await route.abort();
  });
  await context.setOffline(false);
  await expect(page).toHaveURL(/\/groceries\/\d+$/, { timeout: 20_000 });
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  expect(creates).toBe(2);
  expect(contents(await serverLists(request))).toEqual([["Groceries", [["Milk", false]]]]);
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries", exact: true }).click();
  await expect(page.getByRole("region", { name: "Saved grocery lists" }).getByRole("link")).toHaveCount(1);
});

test("a change made while a device-created list is being created is saved after its id is confirmed", async ({ page, context, request }) => {
  await openOnline(page);
  await context.setOffline(true);
  await createEmptyList(page);
  const keyed = page.url();
  let releaseCreate = () => {};
  const held = new Promise<void>((resolve) => { releaseCreate = resolve; });
  let createStarted = () => {};
  const started = new Promise<void>((resolve) => { createStarted = resolve; });
  const writes: string[] = [];
  await context.route("**/api/grocery-lists**", async (route) => {
    const sent = route.request();
    if (sent.method() !== "GET") writes.push(`${sent.method()} ${new URL(sent.url()).pathname}`);
    if (sent.method() === "POST" && new URL(sent.url()).pathname === "/api/grocery-lists") {
      createStarted();
      await held;
    }
    await route.continue();
  });
  try {
    await context.setOffline(false);
    await started;
    await quickAdd(page, "Milk");
    releaseCreate();
    await expect(page).toHaveURL(/\/groceries\/\d+$/, { timeout: 20_000 });
    await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
    const saved = await serverLists(request);
    expect(contents(saved)).toEqual([["Groceries", [["Milk", false]]]]);
    expect(writes).toContain("POST /api/grocery-lists");
    expect(writes.some((write) => /^POST \/api\/grocery-lists\/\d+\/items$/.test(write))).toBe(true);
    await page.goto(keyed);
    await expect(page).toHaveURL(new RegExp(`/groceries/${saved[0]?.id}$`));
    await expect(page.getByRole("listitem").filter({ hasText: "Milk" })).toBeVisible();
  } finally { releaseCreate(); }
});

test("a picker summary keeps a device-created list under its key until a fresh detail read confirms it", async ({ page, context, request }) => {
  await openOnline(page);
  await context.setOffline(true);
  await createEmptyList(page);
  const keyed = page.url();
  await quickAdd(page, "Milk");
  let creates = 0;
  let addPath: string | undefined;
  let allowConfirmation = false;
  let confirmationFailed = false;
  await context.route("**/api/grocery-lists**", async (route) => {
    const sent = route.request();
    const path = new URL(sent.url()).pathname;
    if (sent.method() === "POST" && path === "/api/grocery-lists") creates++;
    if (sent.method() === "POST" && path.endsWith("/items")) addPath = path;
    if (creates > 0 && sent.method() === "GET" && /^\/api\/grocery-lists\/\d+$/.test(path) && !allowConfirmation) {
      confirmationFailed = true;
      await route.fulfill({ status: 503, headers: { "content-length": "0" } });
      return;
    }
    await route.continue();
  });
  await context.setOffline(false);
  await expect.poll(() => confirmationFailed, { timeout: 15_000 }).toBe(true);
  await expect(page.getByRole("button", { name: "Retry" })).toBeVisible({ timeout: 15_000 });
  expect(creates).toBe(1);
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Rename", exact: true }).click();
  await page.getByRole("textbox", { name: "List name" }).fill("Market");
  await page.getByRole("button", { name: "Save name", exact: true }).click();
  const savedBeforeConfirmation = await serverLists(request);
  const summary = page.waitForResponse((response) => response.url().endsWith("/api/grocery-lists") && response.ok());
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries", exact: true }).click();
  expect(await (await summary).json()).toEqual([expect.objectContaining({ id: savedBeforeConfirmation[0]?.id, name: "Groceries" })]);
  const market = page.getByRole("link", { name: /Market/ });
  await expect(market).toHaveCount(1);
  await expect(page.getByRole("region", { name: "Saved grocery lists" }).getByRole("link", { name: "Groceries", exact: true })).toHaveCount(0);
  await expect(market).toHaveAttribute("href", new URL(keyed).pathname);
  await expect(market).toContainText("Not saved yet · 1 of 1 to buy");
  await market.click();
  await expect(page).toHaveURL(keyed);
  await page.reload();
  await expect(page).toHaveURL(keyed);
  await expect(page.getByRole("heading", { name: "Market" })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "Milk in the cart" })).toBeVisible();
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("3 changes waiting");
  expect(contents(savedBeforeConfirmation)).toEqual([["Groceries", [["Milk", false]]]]);
  expect(addPath).toBe(`/api/grocery-lists/${new URL(keyed).pathname.split("/").at(-1)}/items`);
  allowConfirmation = true;
  await expect(page).toHaveURL(/\/groceries\/\d+$/, { timeout: 20_000 });
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("Everything is saved");
  const saved = await serverLists(request);
  expect(creates).toBeGreaterThanOrEqual(2);
  expect(contents(saved)).toEqual([["Market", [["Milk", false]]]]);
  await page.goto(keyed);
  await expect(page).toHaveURL(new RegExp(`/groceries/${saved[0]?.id}$`));
});

test("a refused device-created list keeps later changes and its reason on the device until dismissed", async ({ page, context, request }) => {
  await openOnline(page);
  await context.setOffline(true);
  await createEmptyList(page);
  await quickAdd(page, "Milk");
  const refusal = "This list name is not allowed.";
  let creates = 0;
  const writes: string[] = [];
  await context.route("**/api/grocery-lists**", async (route) => {
    const sent = route.request();
    const path = new URL(sent.url()).pathname;
    if (sent.method() !== "GET") writes.push(`${sent.method()} ${path}`);
    if (sent.method() === "POST" && path === "/api/grocery-lists") {
      creates++;
      await route.fulfill({ status: 422, contentType: "application/problem+json", body: JSON.stringify({ title: "Unprocessable Entity", status: 422, detail: refusal }) });
      return;
    }
    await route.continue();
  });
  await context.setOffline(false);
  await expect(page.getByRole("status", { name: "Sync status" })).toHaveText("1 change waiting · 1 change not saved");
  await expect(page.getByRole("list", { name: "Changes not saved" })).toContainText(`Creating the list was not saved: ${refusal}`);
  await expect(page.getByRole("listitem").filter({ hasText: "Milk" })).toBeVisible();
  await page.waitForTimeout(2_500);
  expect(creates).toBe(1);
  expect(writes).toEqual(["POST /api/grocery-lists"]);
  expect(await serverLists(request)).toEqual([]);
  await page.reload();
  await expect(page.getByRole("list", { name: "Changes not saved" })).toContainText(refusal);
  await expect(page.getByRole("listitem").filter({ hasText: "Milk" })).toBeVisible();
  await page.getByRole("button", { name: "Dismiss: Creating the list" }).click();
  await expect(page).toHaveURL(/\/groceries$/);
  await expect(page.getByText("No grocery lists yet.")).toBeVisible();
  expect(writes).toEqual(["POST /api/grocery-lists"]);
});

test("a list created offline and deleted before it was ever saved is forgotten, and the server never hears of it", async ({ page, context, request }) => {
  await openOnline(page);
  await context.setOffline(true);
  await createEmptyList(page);
  await quickAdd(page, "Milk");
  const writes: string[] = [];
  await context.route("**/api/grocery-lists**", async (route) => {
    if (route.request().method() !== "GET") writes.push(`${route.request().method()} ${new URL(route.request().url()).pathname}`);
    await route.continue();
  });
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Delete list", exact: true }).click();
  await page.getByRole("button", { name: "Confirm delete" }).click();
  await expect(page).toHaveURL(/\/groceries$/);
  await expect(page.getByText("No grocery lists yet.")).toBeVisible();
  await expect(page.getByRole("status", { name: "Offline status" })).toContainText("0 changes waiting");
  await context.setOffline(false);
  await expect(page.getByRole("status", { name: "Offline status" })).toHaveCount(0, { timeout: 15_000 });
  // Give a sync attempt time to send anything it would.
  await page.waitForTimeout(2_500);
  expect(writes).toEqual([]);
  expect(await serverLists(request)).toEqual([]);
  await expect(page.getByText("No grocery lists yet.")).toBeVisible();
});

test("a list whose create reply was lost and is then deleted after a reload is deleted on the server, not forgotten", async ({ page, context, request }) => {
  await openOnline(page);
  await context.setOffline(true);
  await createEmptyList(page);
  await quickAdd(page, "Milk");
  let creates = 0;
  // The server creates the list, but the device never hears back, and from
  // then on the server can't be reached.
  await context.route("**/api/grocery-lists**", async (route) => {
    const sent = route.request();
    if (sent.method() === "POST" && new URL(sent.url()).pathname === "/api/grocery-lists" && creates++ === 0) {
      expect((await route.fetch()).ok()).toBe(true);
      return route.abort();
    }
    return creates > 0 ? route.abort() : route.continue();
  });
  await context.setOffline(false);
  await expect.poll(() => creates, { timeout: 15_000 }).toBeGreaterThan(0);
  await expect.poll(async () => contents(await serverLists(request))).toEqual([["Groceries", []]]);
  await page.reload();
  await expect(page.getByRole("checkbox", { name: "Milk in the cart" })).toBeVisible();
  await page.getByRole("button", { name: "List actions" }).click();
  await page.getByRole("button", { name: "Delete list", exact: true }).click();
  await page.getByRole("button", { name: "Confirm delete" }).click();
  await expect(page).toHaveURL(/\/groceries$/);
  // The server can be reached again; a connection makes an attempt at once.
  await context.unrouteAll();
  await context.setOffline(true);
  await context.setOffline(false);
  await expect.poll(async () => serverLists(request), { timeout: 15_000 }).toEqual([]);
  await expect(page.getByText("No grocery lists yet.")).toBeVisible();
});

test("a delete queued during creation clears the handed-off changes and picker on the first confirmed 404", async ({ page, context, request }) => {
  await openOnline(page);
  await context.setOffline(true);
  await createEmptyList(page);
  const created = Promise.withResolvers<ServerList>();
  const releaseCreate = Promise.withResolvers<undefined>();
  const missing = Promise.withResolvers<undefined>();
  let deleted = false;
  let confirmedMissing = false;
  let numericReadsBeforeDelete = 0;
  await context.route("**/api/grocery-lists**", async (route) => {
    const sent = route.request();
    const path = new URL(sent.url()).pathname;
    if (path === "/api/grocery-lists" && sent.method() === "POST") {
      const response = await route.fetch();
      expect(response.ok()).toBe(true);
      created.resolve(await response.json() as ServerList);
      await releaseCreate.promise;
      await route.fulfill({ response });
      return;
    }
    if (path === "/api/grocery-lists" && deleted) {
      await route.fulfill({ status: 503, contentType: "application/problem+json", json: { status: 503, title: "Unavailable" } });
      return;
    }
    if (/^\/api\/grocery-lists\/\d+$/.test(path) && sent.method() === "GET") {
      if (confirmedMissing) { await route.abort(); return; }
      if (!deleted) numericReadsBeforeDelete++;
      else {
        const response = await route.fetch();
        expect(response.status()).toBe(404);
        confirmedMissing = true;
        await route.fulfill({ response });
        missing.resolve(undefined);
        return;
      }
    }
    if (sent.method() === "DELETE") {
      const response = await route.fetch();
      expect(response.ok()).toBe(true);
      expect(path).toBe(`/api/grocery-lists/${(await created.promise).id}`);
      deleted = true;
      await route.fulfill({ response });
      return;
    }
    await route.continue();
  });
  try {
    await context.setOffline(false);
    await created.promise;
    await page.getByRole("button", { name: "List actions" }).click();
    await page.getByRole("button", { name: "Delete list", exact: true }).click();
    const summary = page.waitForResponse((response) => response.url().endsWith("/api/grocery-lists") && response.ok());
    await page.getByRole("button", { name: "Confirm delete" }).click();
    expect(await (await summary).json()).toEqual([expect.objectContaining({ id: (await created.promise).id })]);
    await expect(page.getByText("No grocery lists yet.")).toBeVisible();
    releaseCreate.resolve(undefined);
    await missing.promise;
    await page.goto("/");
    await expect(page).toHaveURL(/\/intake$/);
    await context.setOffline(true);
    await expect(page.getByRole("status", { name: "Offline status" })).toContainText("0 changes waiting");
    await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" }).click();
    await expect(page.getByText("No grocery lists yet.")).toBeVisible();
    expect(numericReadsBeforeDelete).toBeGreaterThanOrEqual(2);
    expect(await serverLists(request)).toEqual([]);
  } finally { releaseCreate.resolve(undefined); }
});
