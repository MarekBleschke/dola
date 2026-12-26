import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Locator, type Page } from "@playwright/test";

const bills = (page: Page) => page.getByRole("region", { name: "Regular bills" });
const names = (list: Locator) => list.getByRole("listitem").evaluateAll((rows) => rows.map((row) => row.querySelector("[aria-label^='Move'], [type=checkbox], [role=checkbox]")?.getAttribute("aria-label")?.replace(/^(Move:|Select) /, "").split(" ")[0]));
const groceries = (page: Page) => page.getByRole("list", { name: "Grocery list", exact: true });
const selecting = (page: Page) => page.getByRole("list", { name: "Selecting groceries", exact: true });
const moved = (page: Page, text: string) => page.getByText(`Moved: ${text}`, { exact: true });
const said = (page: Page, text: string) => page.getByRole("status").filter({ hasText: text });
const middle = async (target: Locator) => {
  const box = await target.boundingBox();
  if (!box) throw new Error("not on the page");
  return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
};

// A mouse or one finger, with the same steps.
type Press = { down: (x: number, y: number) => Promise<void>; move: (x: number, y: number) => Promise<void>; up: () => Promise<void>; cancel: () => Promise<void> };
const presses: Record<"mouse" | "touch", (page: Page) => Promise<Press>> = {
  mouse: async ({ mouse, keyboard }) => ({
    down: async (x, y) => { await mouse.move(x, y); await mouse.down(); },
    move: (x, y) => mouse.move(x, y, { steps: 8 }),
    up: () => mouse.up(),
    cancel: () => keyboard.press("Escape"),
  }),
  touch: async (page) => {
    const session = await page.context().newCDPSession(page);
    let from = { x: 0, y: 0 };
    const send = async (type: "touchStart" | "touchMove" | "touchEnd" | "touchCancel", touchPoints: { x: number; y: number }[]) => { await session.send("Input.dispatchTouchEvent", { type, touchPoints }); };
    return {
      down: async (x, y) => { from = { x, y }; await send("touchStart", [from]); },
      move: async (x, y) => {
        for (let step = 1; step <= 8; step++) await send("touchMove", [{ x: from.x + (x - from.x) * step / 8, y: from.y + (y - from.y) * step / 8 }]);
        from = { x, y };
      },
      up: () => send("touchEnd", []),
      cancel: () => send("touchCancel", []),
    };
  },
};

async function holdsStill(page: Page, at: { x: number; y: number }, by = 0) {
  await page.mouse.move(at.x, at.y);
  await page.mouse.down();
  if (by) await page.mouse.move(at.x + by, at.y + by, { steps: 5 });
  await page.waitForTimeout(350);
  await expect(lifted(page)).toHaveCount(0);
  await page.mouse.up();
}

async function show(page: Page, list: Locator) {
  await page.goto("/");
  await list.evaluate((element) => element.scrollIntoView({ block: "center" }));
}

const start = ["Council", "Electricity", "Broadband", "Insurance", "Swimming"];
const lifted = (page: Page) => page.locator("[data-dragging]");
// How far the lifted row is out of its list, on the side where that is most. Measured at
// once, as the page may be scrolling.
const escaped = (page: Page) => lifted(page).evaluate((element) => {
  const [row, list] = [element.getBoundingClientRect(), element.parentElement?.getBoundingClientRect()];
  return list ? Math.max(list.top - row.top, row.bottom - list.bottom, Math.abs(row.left - list.left)) : Infinity;
});

for (const way of ["mouse", "touch"] as const) {
  test.describe(way, () => {
    test("the grip lifts a row at once, and the order is told once", async ({ page }) => {
      await show(page, bills(page));
      const press = await presses[way](page);
      const from = await middle(page.getByRole("button", { name: "Move: Council tax" }));
      const to = await middle(page.getByRole("button", { name: "Move: Broadband" }));
      await press.down(from.x, from.y);
      await press.move(from.x, from.y + 10);
      await expect(lifted(page)).toContainText("Council tax", { timeout: 200 });
      await expect(lifted(page)).toHaveCSS("outline-color", "rgb(151, 62, 22)");
      await press.move(to.x, to.y);
      await press.up();
      await expect.poll(() => names(bills(page))).toEqual(["Electricity", "Broadband", "Council", "Insurance", "Swimming"]);
      await expect(moved(page, "0")).toBeVisible();
      await expect(lifted(page)).toHaveCount(0);
    });

    test("holding a row anywhere lifts it, and the press opens nothing", async ({ page }) => {
      await show(page, bills(page));
      const press = await presses[way](page);
      const from = await middle(page.getByText("Electricity", { exact: true }).last());
      const to = await middle(page.getByRole("button", { name: "Move: Council tax" }));
      await press.down(from.x, from.y);
      await expect(lifted(page)).toContainText("Electricity");
      await press.move(from.x, to.y);
      await press.up();
      await expect.poll(() => names(bills(page))).toEqual(["Electricity", "Council", "Broadband", "Insurance", "Swimming"]);
      await expect(page.getByText("Opened: nothing").first()).toBeVisible();
    });

    test("a short press on the name opens the row, and moves nothing", async ({ page }) => {
      await show(page, bills(page));
      const at = await middle(page.getByRole("button", { name: "Open: Electricity" }));
      if (way === "mouse") await page.mouse.click(at.x, at.y);
      else await page.touchscreen.tap(at.x, at.y);
      await expect(page.getByText("Opened: Electricity")).toBeVisible();
      await page.waitForTimeout(300);
      await expect(lifted(page)).toHaveCount(0);
      expect(await names(bills(page))).toEqual(start);
    });

    test("a row lifted and put back where it was tells nothing", async ({ page }) => {
      await show(page, bills(page));
      const press = await presses[way](page);
      const from = await middle(page.getByRole("button", { name: "Move: Electricity" }));
      const to = await middle(page.getByRole("button", { name: "Move: Broadband" }));
      await press.down(from.x, from.y);
      await press.move(to.x, to.y);
      await press.move(from.x, from.y);
      await press.up();
      await expect(lifted(page)).toHaveCount(0);
      expect(await names(bills(page))).toEqual(start);
      await expect(moved(page, "nothing").first()).toBeVisible();
    });

    test("a held row stays inside its list", async ({ page }) => {
      await show(page, bills(page));
      const press = await presses[way](page);
      const from = await middle(page.getByRole("button", { name: "Move: Broadband" }));
      await press.down(from.x, from.y);
      for (const y of [from.y - 350, from.y + 350]) {
        await press.move(from.x + 80, Math.min(Math.max(y, 60), 780));
        await expect(lifted(page)).toHaveCount(1);
        expect(await escaped(page)).toBeLessThanOrEqual(1);
      }
      await press.up();
    });

    test("a row taller than its neighbours reaches both ends of the list", async ({ page }) => {
      await show(page, bills(page));
      const press = await presses[way](page);
      const tall = page.getByRole("button", { name: "Move: Insurance" });
      const drag = async (by: number) => {
        const from = await middle(tall);
        await press.down(from.x, from.y);
        await press.move(from.x, from.y + by);
        await press.up();
        await expect(lifted(page)).toHaveCount(0);
      };
      await drag(-300);
      await expect.poll(() => names(bills(page))).toEqual(["Insurance", "Council", "Electricity", "Broadband", "Swimming"]);
      await expect(page.locator("[data-landed]")).toHaveCount(0);
      await drag(300);
      await expect.poll(() => names(bills(page))).toEqual(["Council", "Electricity", "Broadband", "Swimming", "Insurance"]);
    });

    test("holding a row by its tick circle moves only that row, without ticking it", async ({ page }) => {
      const list = groceries(page);
      await show(page, list);
      const press = await presses[way](page);
      // In the cart, which doesn't make it part of a group.
      const tick = list.getByRole("checkbox", { name: "Cheese in the cart" });
      await expect(tick).toBeChecked();
      const at = await middle(tick);
      const to = await middle(list.getByText("Eggs"));
      await press.down(at.x, at.y);
      await expect(lifted(page)).toContainText("Cheese");
      await expect(page.locator("[data-carried]")).toHaveCount(0);
      await press.move(at.x, to.y);
      await press.up();
      await expect.poll(() => names(list)).toEqual(["Apples", "Bread", "Dill", "Eggs", "Cheese", "Flour"]);
      await expect(moved(page, "3")).toBeVisible();
      await page.waitForTimeout(100);
      await expect(tick).toBeChecked();
      // The next press counts again.
      await tick.click();
      await expect(tick).not.toBeChecked();
    });

    test("a group moves as one block, and only its rows lift", async ({ page }) => {
      const list = selecting(page);
      await show(page, list);
      const press = await presses[way](page);
      await expect(list.getByRole("button", { name: "Move: Apples" })).toHaveCount(0);
      // Checked, so it can't be selected, has no grip and holding it does nothing.
      const cheese = await middle(list.getByText("Cheese"));
      await press.down(cheese.x, cheese.y);
      await page.waitForTimeout(350);
      await expect(lifted(page)).toHaveCount(0);
      await press.up();
      const from = await middle(list.getByRole("button", { name: "Move: Bread" }));
      const to = await middle(list.getByText("Dill"));
      await press.down(from.x, from.y);
      await press.move(from.x, to.y);
      await expect(lifted(page)).toContainText("Bread");
      await expect(page.locator("[data-carried]")).toContainText("Eggs");
      await press.up();
      await expect.poll(() => names(list)).toEqual(["Apples", "Cheese", "Dill", "Bread", "Eggs", "Flour"]);
      await expect(moved(page, "2 5")).toBeVisible();
      await expect(page.locator("[data-landed]")).toHaveText([/^Bread/, /^Eggs/]);
      await expect(page.locator("[data-landed]")).toHaveCount(0);
    });
  });
}

test("a finger that moves before the hold scrolls the page", async ({ page }) => {
  await show(page, bills(page));
  const before = await page.evaluate(() => window.scrollY);
  const press = await presses.touch(page);
  const from = await middle(page.getByText("Electricity", { exact: true }).last());
  await press.down(from.x, from.y);
  await press.move(from.x, from.y - 150);
  await page.waitForTimeout(350);
  await expect(lifted(page)).toHaveCount(0);
  await press.up();
  expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(before + 50);
  expect(await names(bills(page))).toEqual(start);
});

test("the grip moves a row with the keyboard, says each step and keeps the focus", async ({ page }) => {
  await show(page, bills(page));
  const grip = page.getByRole("button", { name: "Move: Council tax" });
  await expect(grip).toHaveAccessibleDescription(/^Press space to lift/);
  await grip.focus();
  await page.keyboard.press("Space");
  await expect(said(page, "Lifted Council tax.")).toBeAttached();
  await page.keyboard.press("ArrowDown");
  await expect(said(page, "Council tax: place 2 of 5.")).toBeAttached();
  await page.keyboard.press("ArrowDown");
  await expect(said(page, "Council tax: place 3 of 5.")).toBeAttached();
  await page.keyboard.press("ArrowUp");
  await expect(said(page, "Council tax: place 2 of 5.")).toBeAttached();
  await page.keyboard.press("Space");
  await expect(said(page, "Dropped Council tax at place 2 of 5.")).toBeAttached();
  expect(await names(bills(page))).toEqual(["Electricity", "Council", "Broadband", "Insurance", "Swimming"]);
  await expect(moved(page, "0")).toBeVisible();
  await expect(grip).toBeFocused();
});

test("the keyboard takes a tall row one place at a time, to both ends", async ({ page }) => {
  await show(page, bills(page));
  const name = "Insurance for the car, the house and everything that is in both of them";
  await page.getByRole("button", { name: "Move: Insurance" }).focus();
  await page.keyboard.press("Space");
  await expect(said(page, `Lifted ${name}.`)).toBeAttached();
  for (const [key, place] of [["ArrowUp", 3], ["ArrowUp", 2], ["ArrowUp", 1], ["ArrowDown", 2], ["ArrowDown", 3], ["ArrowDown", 4], ["ArrowDown", 5]] as const) {
    await page.keyboard.press(key);
    await expect(said(page, `${name}: place ${place} of 5.`)).toBeAttached();
  }
  await page.keyboard.press("Space");
  await expect.poll(() => names(bills(page))).toEqual(["Council", "Electricity", "Broadband", "Swimming", "Insurance"]);
});

test("a cancelled touch puts the row back", async ({ page }) => {
  await show(page, bills(page));
  const press = await presses.touch(page);
  const from = await middle(page.getByRole("button", { name: "Move: Council tax" }));
  await press.down(from.x, from.y);
  await press.move(from.x, from.y + 120);
  await expect(lifted(page)).toContainText("Council tax");
  await press.cancel();
  await expect(lifted(page)).toHaveCount(0);
  expect(await names(bills(page))).toEqual(start);
});

test("a release after Escape opens nothing", async ({ page }) => {
  await show(page, bills(page));
  const at = await middle(page.getByRole("button", { name: "Open: Electricity" }));
  await page.mouse.move(at.x, at.y);
  await page.mouse.down();
  await expect(lifted(page)).toContainText("Electricity");
  await page.keyboard.press("Escape");
  await expect(lifted(page)).toHaveCount(0);
  await page.waitForTimeout(100);
  await page.mouse.up();
  await expect(page.getByText("Opened: nothing").first()).toBeVisible();
});

test("the cursor shows which grips can be used", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("button", { name: "Move: Swimming" })).toHaveCSS("cursor", "grab");
  await expect(page.getByRole("button", { name: "Move: Tuesday’s dinner" })).toHaveCSS("cursor", "default");
});

for (const app of ["ziva", "mera"]) {
  for (const theme of ["light", "dark"]) {
    test(`a lifted group is accessible for ${app} in ${theme}`, async ({ page }) => {
      await page.goto(`/?app=${app}&theme=${theme}`);
      await selecting(page).getByRole("button", { name: "Move: Bread" }).focus();
      await page.keyboard.press("Space");
      await expect(page.locator("[data-carried]")).toContainText("Eggs");
      await page.waitForTimeout(350);
      expect((await new AxeBuilder({ page }).include("[aria-label='Selecting groceries']").analyze()).violations).toEqual([]);
    });
  }
}

test("Escape puts a group back", async ({ page }) => {
  const list = selecting(page);
  await show(page, list);
  const before = await names(list);
  await list.getByRole("button", { name: "Move: Eggs" }).focus();
  await page.keyboard.press("Space");
  await expect(said(page, "Lifted 2 groceries.")).toBeAttached();
  await page.keyboard.press("ArrowUp");
  await expect(said(page, "2 groceries: place 3 of 6.")).toBeAttached();
  await page.keyboard.press("Escape");
  await expect(said(page, "2 groceries stays where it was.")).toBeAttached();
  await expect(page.locator("[data-carried]")).toHaveCount(0);
  expect(await names(list)).toEqual(before);
});

test("a group is spoken as one", async ({ page }) => {
  await show(page, selecting(page));
  await selecting(page).getByRole("button", { name: "Move: Bread" }).focus();
  await page.keyboard.press("Space");
  await expect(said(page, "Lifted 2 groceries.")).toBeAttached();
  await page.keyboard.press("ArrowDown");
  await expect(said(page, "2 groceries: place 3 of 6.")).toBeAttached();
  await page.keyboard.press("Space");
  await expect(moved(page, "2 5")).toBeVisible();
});

test("tapping a row selects it, and a checked one can't be selected", async ({ page }) => {
  const list = selecting(page);
  await show(page, list);
  await list.getByText("Apples").click();
  await expect(list.getByRole("checkbox", { name: "Select Apples" })).toBeChecked();
  await expect(list.getByRole("button", { name: "Move: Apples" })).toBeVisible();
  await list.getByText("Bread").click();
  await expect(list.getByRole("checkbox", { name: "Select Bread" })).not.toBeChecked();
  await expect(list.getByRole("button", { name: "Move: Bread" })).toHaveCount(0);
  await expect(list.getByRole("checkbox", { name: "Select Cheese" })).toBeDisabled();
  await list.getByText("Cheese").click();
  await expect(list.getByRole("button", { name: "Move: Cheese" })).toHaveCount(0);
});

test("a move leaves the rows hidden in the cart in their place", async ({ page }) => {
  const list = selecting(page);
  await show(page, list);
  await list.getByRole("button", { name: "Move: Bread" }).focus();
  await page.keyboard.press("Space");
  await expect(said(page, "Lifted 2 groceries.")).toBeAttached();
  await page.keyboard.press("ArrowDown");
  await expect(said(page, "2 groceries: place 3 of 6.")).toBeAttached();
  await page.keyboard.press("ArrowDown");
  await expect(said(page, "2 groceries: place 4 of 6.")).toBeAttached();
  await page.keyboard.press("Space");
  await expect.poll(() => names(list)).toEqual(["Apples", "Cheese", "Dill", "Bread", "Eggs", "Flour"]);
  // Garlic was between Cheese and Dill, and is there again when it leaves the cart.
  await page.getByRole("list", { name: "Selecting groceries: in the cart" }).getByRole("checkbox", { name: "Garlic in the cart" }).click();
  await expect.poll(() => names(list)).toEqual(["Apples", "Cheese", "Garlic", "Dill", "Bread", "Eggs", "Flour"]);
});

test("checked rows stay in the list until they are moved to the cart", async ({ page }) => {
  const list = groceries(page);
  await show(page, list);
  await list.getByRole("checkbox", { name: "Bread in the cart" }).click();
  expect(await names(list)).toEqual(["Apples", "Bread", "Cheese", "Dill", "Eggs", "Flour"]);
  await page.getByRole("button", { name: "Move 2 checked to the cart" }).click();
  await expect.poll(() => names(list)).toEqual(["Apples", "Dill", "Eggs", "Flour"]);
  const cart = page.getByRole("list", { name: "Grocery list: in the cart" });
  // The one checked last comes first, and none of them can be moved.
  expect(await names(cart)).toEqual(["Bread", "Cheese", "Garlic"]);
  await expect(cart.getByRole("button", { name: /^Move/ })).toHaveCount(0);
});

test("Escape puts the row back", async ({ page }) => {
  await show(page, bills(page));
  await page.getByRole("button", { name: "Move: Council tax" }).focus();
  await page.keyboard.press("Space");
  await expect(said(page, "Lifted Council tax.")).toBeAttached();
  await page.keyboard.press("ArrowDown");
  await expect(said(page, "Council tax: place 2 of 5.")).toBeAttached();
  await page.keyboard.press("Escape");
  await expect(said(page, "Council tax stays where it was.")).toBeAttached();
  await expect(lifted(page)).toHaveCount(0);
  expect(await names(bills(page))).toEqual(start);
});

test.describe("in a popup", () => {
  const popup = (page: Page) => page.getByRole("dialog", { name: "Steps" });
  test.beforeEach(async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto("/");
    await page.getByRole("button", { name: "Order the steps" }).click();
    await expect(popup(page)).toBeFocused();
  });

  for (const way of ["keyboard", "mouse"] as const) {
    test(`Escape cancels a move by ${way} without closing the popup, and then closes it`, async ({ page }) => {
      const grip = page.getByRole("button", { name: "Move: Step 1", exact: true });
      if (way === "keyboard") {
        await grip.focus();
        await page.keyboard.press("Space");
        await expect(said(page, "Lifted Step 1.")).toBeAttached();
        await page.keyboard.press("ArrowDown");
        await expect(said(page, "Step 1: place 2 of 24.")).toBeAttached();
      } else {
        const from = await middle(grip);
        await page.mouse.move(from.x, from.y);
        await page.mouse.down();
        await page.mouse.move(from.x, from.y + 60, { steps: 5 });
        await expect(lifted(page)).toContainText("Step 1");
      }
      await page.keyboard.press("Escape");
      await expect(lifted(page)).toHaveCount(0);
      await page.mouse.up();
      await expect(popup(page)).toBeVisible();
      await expect(moved(page, "nothing").last()).toBeAttached();
      await page.keyboard.press("Escape");
      await expect(popup(page)).toBeHidden();
    });
  }

  test("a row held at the edge scrolls a long list, and stays in it", async ({ page }) => {
    const from = await middle(page.getByRole("button", { name: "Move: Step 1", exact: true }));
    const box = await popup(page).boundingBox();
    if (!box) throw new Error("no popup");
    await page.mouse.move(from.x, from.y);
    await page.mouse.down();
    await page.mouse.move(from.x, box.y + box.height - 8, { steps: 8 });
    // Until the list's end and more has scrolled by.
    await expect(popup(page).getByText("Something under the list").last()).toBeInViewport({ timeout: 15_000 });
    expect(await escaped(page)).toBeLessThanOrEqual(1);
    await page.mouse.up();
    await expect(moved(page, "1")).toBeAttached();
    expect((await names(popup(page))).length).toBe(24);
    await expect(popup(page).getByRole("listitem").last()).toContainText("Step 1");
  });
});

test("a press in a field or in a popup that a row opened lifts nothing", async ({ page }) => {
  await show(page, bills(page));
  await page.getByRole("button", { name: "Swimming 35.00 £" }).click();
  const field = await middle(page.getByRole("textbox", { name: "Swimming" }));
  await holdsStill(page, field);
  await page.getByRole("button", { name: "About the passport" }).click();
  const text = await middle(page.getByText("It is in the drawer."));
  await holdsStill(page, text);
});

test("a row or a whole list that is switched off can't be lifted", async ({ page }) => {
  const dinners = page.getByRole("list", { name: "Dinners" });
  await show(page, dinners);
  for (const name of ["Move: Tuesday’s dinner", "Move: Monday’s lunch"]) {
    const grip = page.getByRole("button", { name });
    await expect(grip).toBeDisabled();
    await grip.scrollIntoViewIfNeeded();
    await holdsStill(page, await middle(grip), 30);
    await grip.focus();
    await page.keyboard.press("Space");
    await page.waitForTimeout(100);
    await expect(lifted(page)).toHaveCount(0);
  }
  // The others can still move past it.
  await page.getByRole("button", { name: "Move: Monday’s dinner" }).focus();
  await page.keyboard.press("Space");
  await expect(said(page, "Lifted Monday’s dinner.")).toBeAttached();
  await page.keyboard.press("ArrowDown");
  await expect(said(page, "Monday’s dinner: place 2 of 3.")).toBeAttached();
  await page.keyboard.press("Space");
  await expect.poll(() => names(dinners)).toEqual(["Tuesday’s", "Monday’s", "Wednesday’s"]);
});
