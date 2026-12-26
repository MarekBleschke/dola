import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { test } from "./own-server";

type Item = { id: number; name: string; checked: boolean };

async function listWith(request: APIRequestContext, names: string[]) {
  const created = await request.post("/api/grocery-lists", { data: { name: "Moving together" } });
  const list = await created.json() as { id: number };
  expect((await request.post(`/api/grocery-lists/${list.id}/items`, { data: { text: names.join("\n") } })).ok()).toBeTruthy();
  return list.id;
}
async function serverItems(request: APIRequestContext, id: number) {
  return (await (await request.get(`/api/grocery-lists/${id}`)).json() as { items: Item[] }).items;
}
const serverOrder = async (request: APIRequestContext, id: number) => (await serverItems(request, id)).map(item => item.name);
const toolbar = (page: Page) => page.getByRole("toolbar", { name: "Selection" });
const shownOrder = (page: Page) => page.getByRole("list", { name: "Grocery items" }).getByRole("listitem").evaluateAll(rows => rows.map(row =>
  row.querySelector("[role=checkbox]")?.getAttribute("aria-label")?.replace(/ in the cart$/, "")
  ?? row.querySelector("[aria-pressed]")?.getAttribute("aria-label")?.replace(/^Select /, "")));

// dnd-kit announces every drag it starts in a live region and leaves the text
// there, so empty regions show that no drag has started since the page loaded.
async function noDragStarted(page: Page) {
  const regions = page.locator('[id^="DndLiveRegion-"]');
  await expect(regions.first()).toBeAttached();
  expect((await regions.allTextContents()).join("")).toBe("");
}

// The list is read again every two seconds. With the page's clock installed
// before it loaded, moving the clock brings that read on now.
async function afterNextRead(page: Page, settled: () => Promise<void>) {
  await expect(async () => {
    await page.clock.runFor(2_000);
    await settled();
  }).toPass({ intervals: [0], timeout: 5_000 });
}

async function startSelecting(page: Page) {
  await page.getByRole("button", { name: "Select items", exact: true }).click();
}

test("selected items move together to the top and bottom, hidden cart items keep their place, and another device sees it", async ({ page, request, browser, baseURL }) => {
  const id = await listWith(request, ["apples", "bread", "cheese", "dates", "eggs", "figs"]);
  const bread = (await serverItems(request, id)).find(item => item.name === "bread");
  if (!bread) throw new Error("bread was not added");
  expect((await request.put(`/api/grocery-lists/${id}/checks`, { data: { checks: [{ id: bread.id, checked: true }] } })).ok()).toBeTruthy();
  // Bread is in the cart and hidden from the list on this device.
  await page.addInitScript(({ id, itemId }) => {
    localStorage.setItem("grocery-cart-moves", JSON.stringify({ [id]: [itemId] }));
  }, { id, itemId: bread.id });
  await page.goto(`/groceries/${id}`);
  await expect(page.getByRole("tab", { name: "A–Z" })).toHaveAttribute("aria-selected", "true");

  await startSelecting(page);
  await expect(page.getByRole("tab", { name: "Custom" })).toHaveAttribute("aria-selected", "true");
  await expect(toolbar(page)).toContainText("0 selected");
  await page.getByRole("button", { name: "Select eggs" }).click();
  await page.getByRole("button", { name: "Select cheese" }).click();
  await expect(page.getByRole("button", { name: "Select cheese" })).toHaveAttribute("aria-pressed", "true");
  await expect(toolbar(page)).toContainText("2 selected");

  await toolbar(page).getByRole("button", { name: "Top" }).click();
  await expect.poll(() => serverOrder(request, id)).toEqual(["cheese", "eggs", "apples", "bread", "dates", "figs"]);
  await expect.poll(() => shownOrder(page)).toEqual(["cheese", "eggs", "apples", "dates", "figs"]);
  // The selection stays after a move.
  await expect(toolbar(page)).toContainText("2 selected");

  await toolbar(page).getByRole("button", { name: "Bottom" }).click();
  await expect.poll(() => serverOrder(request, id)).toEqual(["apples", "bread", "dates", "figs", "cheese", "eggs"]);

  const second = await browser.newContext({ baseURL });
  try {
    const other = await second.newPage();
    await other.goto(`/groceries/${id}`);
    await other.getByRole("tab", { name: "Custom" }).click();
    await expect.poll(() => shownOrder(other)).toEqual(["apples", "bread", "dates", "figs", "cheese", "eggs"]);
  } finally { await second.close(); }

  await toolbar(page).getByRole("button", { name: "Done" }).click();
  await expect(toolbar(page)).toHaveCount(0);
  await expect(page.getByRole("checkbox", { name: "cheese in the cart" })).toBeVisible();
});

test("in select mode, items in the cart can't be picked and checking, editing and swiping are off", async ({ page, request }) => {
  const id = await listWith(request, ["apples", "bread", "cheese"]);
  const apples = (await serverItems(request, id)).find(item => item.name === "apples");
  if (!apples) throw new Error("apples were not added");
  expect((await request.put(`/api/grocery-lists/${id}/checks`, { data: { checks: [{ id: apples.id, checked: true }] } })).ok()).toBeTruthy();
  await page.goto(`/groceries/${id}`);
  await page.getByRole("tab", { name: "Custom" }).click();
  await startSelecting(page);

  const items = page.getByRole("list", { name: "Grocery items" });
  await expect(items.getByRole("checkbox")).toHaveCount(0);
  await expect(page.getByRole("button", { name: /^Edit amount for/ })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /^Reorder/ })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Select apples" })).toBeDisabled();

  // A swipe right would check the row and a swipe left would remove it.
  // In select mode each swipe is only a tap, which picks bread or lets it go:
  // once the toolbar shows that, the swipe has been handled. A check would have
  // greyed bread out and an open row would show Remove.
  const row = page.getByRole("button", { name: "Select bread" });
  const box = await row.boundingBox();
  if (!box) throw new Error("bread is not visible");
  for (const [to, selected] of [[box.x + box.width * 0.9, 1], [box.x + 2, 0]] as const) {
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    await page.mouse.move(to, box.y + box.height / 2 + 2, { steps: 8 });
    await page.mouse.up();
    await expect(toolbar(page)).toContainText(`${selected} selected`);
  }
  await expect(row).toBeEnabled();
  await expect(page.getByRole("button", { name: /^Remove/ })).toHaveCount(0);
  expect((await serverItems(request, id)).map(item => [item.name, item.checked])).toEqual([["apples", true], ["bread", false], ["cheese", false]]);
  await expect(page.getByRole("textbox", { name: "Name", exact: true })).toHaveCount(0);
});

test("Top and Bottom are off with nothing selected and stay on offline, which keeps the selection", async ({ page, context, request }) => {
  const id = await listWith(request, ["apples", "bread", "cheese"]);
  await page.goto(`/groceries/${id}`);
  await startSelecting(page);
  await expect(toolbar(page).getByRole("button", { name: "Top" })).toBeDisabled();
  await expect(toolbar(page).getByRole("button", { name: "Bottom" })).toBeDisabled();
  await page.getByRole("button", { name: "Select cheese" }).click();
  await expect(toolbar(page).getByRole("button", { name: "Top" })).toBeEnabled();

  await context.setOffline(true);
  await expect(page.getByRole("status", { name: "Offline status" })).toBeVisible();
  await expect(toolbar(page).getByRole("button", { name: "Top" })).toBeEnabled();
  await expect(toolbar(page).getByRole("button", { name: "Bottom" })).toBeEnabled();
  await expect(toolbar(page)).toContainText("1 selected");
  await context.setOffline(false);
  await expect(toolbar(page).getByRole("button", { name: "Top" })).toBeEnabled();
  await page.getByRole("button", { name: "Select cheese" }).click();
  await expect(toolbar(page)).toContainText("0 selected");
  await expect(toolbar(page).getByRole("button", { name: "Top" })).toBeDisabled();
});

test("switching view ends select mode, and an item removed on another device drops out of the selection", async ({ page, request }) => {
  const id = await listWith(request, ["apples", "bread", "cheese"]);
  await page.clock.install();
  await page.goto(`/groceries/${id}`);
  await startSelecting(page);
  await page.getByRole("button", { name: "Select apples" }).click();
  await page.getByRole("button", { name: "Select cheese" }).click();
  await expect(toolbar(page)).toContainText("2 selected");

  const cheese = (await serverItems(request, id)).find(item => item.name === "cheese");
  if (!cheese) throw new Error("cheese was not added");
  expect((await request.delete(`/api/grocery-lists/${id}/items/${cheese.id}`)).ok()).toBeTruthy();
  await afterNextRead(page, () => expect(toolbar(page)).toContainText("1 selected", { timeout: 500 }));
  await expect(page.getByRole("button", { name: "Select cheese" })).toHaveCount(0);

  await page.getByRole("tab", { name: "A–Z" }).click();
  await expect(toolbar(page)).toHaveCount(0);
  await expect(page.getByRole("checkbox", { name: "apples in the cart" })).toBeVisible();
});

// Bread is checked and hidden in the cart on this device.
async function listWithBreadInTheCart(page: Page, request: APIRequestContext) {
  const id = await listWith(request, ["apples", "bread", "cheese", "dates", "eggs", "figs"]);
  const bread = (await serverItems(request, id)).find(item => item.name === "bread");
  if (!bread) throw new Error("bread was not added");
  expect((await request.put(`/api/grocery-lists/${id}/checks`, { data: { checks: [{ id: bread.id, checked: true }] } })).ok()).toBeTruthy();
  await page.addInitScript(({ id, itemId }) => {
    localStorage.setItem("grocery-cart-moves", JSON.stringify({ [id]: [itemId] }));
  }, { id, itemId: bread.id });
  await page.goto(`/groceries/${id}`);
  await startSelecting(page);
  return id;
}

// Holds a row as long as it takes to lift (250ms), then drags it onto another row
// and lets go. The hold moves the page's clock rather than waiting it out; the
// clock is installed only now because a faked clock slows Playwright's clicks.
async function holdAndDrag(page: Page, from: string, onto: string) {
  const box = async (name: string) => {
    const found = await page.getByRole("button", { name: `Select ${name}` }).boundingBox();
    if (!found) throw new Error(`${name} is not visible`);
    return found;
  };
  const start = await box(from);
  const target = await box(onto);
  const x = start.x + start.width / 2;
  await page.clock.install();
  await page.mouse.move(x, start.y + start.height / 2);
  await page.mouse.down();
  await page.clock.runFor(400);
  await page.mouse.move(x, start.y + start.height / 2 + 2);
  await page.mouse.move(x, target.y + target.height / 2, { steps: 15 });
  await page.mouse.up();
}

test("holding a selected row drags the whole selection as one block, and the selection stays", async ({ page, request, browser, baseURL }) => {
  const id = await listWithBreadInTheCart(page, request);
  await page.getByRole("button", { name: "Select apples" }).click();
  await page.getByRole("button", { name: "Select eggs" }).click();

  await holdAndDrag(page, "apples", "dates");
  await expect.poll(() => serverOrder(request, id)).toEqual(["bread", "cheese", "dates", "apples", "eggs", "figs"]);
  await expect.poll(() => shownOrder(page)).toEqual(["cheese", "dates", "apples", "eggs", "figs"]);
  await expect(toolbar(page)).toContainText("2 selected");
  await expect(page.getByRole("button", { name: "Select apples" })).toHaveAttribute("aria-pressed", "true");

  const second = await browser.newContext({ baseURL });
  try {
    const other = await second.newPage();
    await other.goto(`/groceries/${id}`);
    await other.getByRole("tab", { name: "Custom" }).click();
    await expect.poll(() => shownOrder(other)).toEqual(["bread", "cheese", "dates", "apples", "eggs", "figs"]);
  } finally { await second.close(); }
});

test("a block dropped on its own row keeps its place when a hidden cart item returns", async ({ page, request }) => {
  const id = await listWithBreadInTheCart(page, request);
  await page.getByRole("button", { name: "Select apples" }).click();
  await page.getByRole("button", { name: "Select cheese" }).click();

  await holdAndDrag(page, "apples", "cheese");
  await page.clock.runFor(100);
  await toolbar(page).getByRole("button", { name: "Done" }).click();
  await expect(toolbar(page)).toHaveCount(0);
  await page.getByRole("button", { name: "In the cart (1)" }).click();
  await page.getByRole("checkbox", { name: "bread in the cart" }).click();
  await expect.poll(() => shownOrder(page)).toEqual(["apples", "cheese", "bread", "dates", "eggs", "figs"]);
  await expect.poll(() => serverOrder(request, id)).toEqual(["apples", "cheese", "bread", "dates", "eggs", "figs"]);
});

test("keyboard drag on a selected row's handle moves the whole block, and every moved row flashes", async ({ page, request }) => {
  const id = await listWithBreadInTheCart(page, request);
  await page.getByRole("button", { name: "Select cheese" }).click();
  await page.getByRole("button", { name: "Select figs" }).click();

  await page.getByRole("button", { name: "Reorder figs" }).focus();
  await page.keyboard.press("Space");
  await expect(page.getByText("Lifted 2 items.", { exact: true })).toBeAttached();
  const announcement = page.getByText("2 items: place 3 of 5.", { exact: true });
  await expect(async () => {
    await page.keyboard.press("ArrowUp");
    await expect(announcement).toBeAttached({ timeout: 200 });
  }).toPass();
  await page.keyboard.press("Space");
  // Every row of the block flashes where it lands, not just the held one.
  for (const name of ["cheese", "figs"]) await expect(page.getByRole("listitem").filter({ has: page.getByRole("button", { name: `Select ${name}`, exact: true }) })).toHaveAttribute("data-landed", "true");
  await expect.poll(() => serverOrder(request, id)).toEqual(["apples", "bread", "dates", "cheese", "figs", "eggs"]);
  await expect(toolbar(page)).toContainText("2 selected");
});

test("in select mode, unselected rows have no drag handle and can't be dragged", async ({ page, request }) => {
  const id = await listWithBreadInTheCart(page, request);
  await page.getByRole("button", { name: "Select dates" }).click();
  await expect(page.getByRole("button", { name: /^Reorder/ })).toHaveCount(1);
  await expect(page.getByRole("button", { name: "Reorder dates" })).toBeEnabled();

  await holdAndDrag(page, "figs", "apples");
  await expect(page.locator("li[data-dragging]")).toHaveCount(0);
  await noDragStarted(page);
  expect(await serverOrder(request, id)).toEqual(["apples", "bread", "cheese", "dates", "eggs", "figs"]);
  // A tap still selects an unselected row.
  await page.getByRole("button", { name: "Select figs" }).click();
  await expect(toolbar(page)).toContainText("2 selected");
});

test("an item checked on another device drops out of the selection", async ({ page, request }) => {
  const id = await listWith(request, ["apples", "bread", "cheese"]);
  await page.clock.install();
  await page.goto(`/groceries/${id}`);
  await startSelecting(page);
  await page.getByRole("button", { name: "Select apples" }).click();
  await page.getByRole("button", { name: "Select cheese" }).click();
  await expect(toolbar(page)).toContainText("2 selected");

  const cheese = (await serverItems(request, id)).find(item => item.name === "cheese");
  if (!cheese) throw new Error("cheese was not added");
  expect((await request.put(`/api/grocery-lists/${id}/checks`, { data: { checks: [{ id: cheese.id, checked: true }] } })).ok()).toBeTruthy();
  await afterNextRead(page, () => expect(toolbar(page)).toContainText("1 selected", { timeout: 500 }));
  await expect(page.getByRole("button", { name: "Select cheese" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Select cheese" })).toHaveAttribute("aria-pressed", "false");
});

test("leaving the list ends select mode", async ({ page, request }) => {
  const first = await listWith(request, ["apples", "bread"]);
  const second = await listWith(request, ["cheese"]);
  await page.goto(`/groceries/${first}`);
  await startSelecting(page);
  await page.getByRole("button", { name: "Select apples" }).click();
  await expect(toolbar(page)).toContainText("1 selected");

  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Groceries" }).click();
  await page.locator(`a[href="/groceries/${first}"]`).click();
  await expect(page.getByRole("checkbox", { name: "apples in the cart" })).toBeVisible();
  await expect(toolbar(page)).toHaveCount(0);

  // Straight to another list and back, as the browser's history can go.
  await startSelecting(page);
  await page.getByRole("button", { name: "Select apples" }).click();
  await expect(toolbar(page)).toContainText("1 selected");
  await page.evaluate(path => { history.pushState(null, "", path); dispatchEvent(new PopStateEvent("popstate")); }, `/groceries/${second}`);
  await expect(page.getByRole("button", { name: /cheese/ }).first()).toBeVisible();
  await page.evaluate(path => { history.pushState(null, "", path); dispatchEvent(new PopStateEvent("popstate")); }, `/groceries/${first}`);
  await expect(page.getByRole("checkbox", { name: "apples in the cart" })).toBeVisible();
  await expect(toolbar(page)).toHaveCount(0);
});
