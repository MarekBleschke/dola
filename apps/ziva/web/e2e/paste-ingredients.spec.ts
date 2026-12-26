import { expect, test } from "@playwright/test";

test.describe("on the device", () => {
  test("paste a list of ingredients, review it with a warning, go back and add it after the others", async ({ page, request }) => {
    const recipe = await (await request.post("/api/recipes", { data: { name: "Pasted soup", ingredients: [{ amount: 1, name: "bread" }] } })).json() as { id: number };
    await page.setViewportSize({ width: 320, height: 720 });
    await page.goto(`/recipes/${recipe.id}`);
    await page.getByRole("button", { name: "Edit ingredients" }).click();
    const sheet = page.getByRole("dialog", { name: "Ingredients" });
    await sheet.getByRole("button", { name: "Paste a list" }).click();
    const text = sheet.getByRole("textbox", { name: "List text" });
    const preview = sheet.getByRole("button", { name: "Preview" });
    const cancelPaste = sheet.getByRole("button", { name: "Cancel paste", exact: true });
    await expect(preview).toBeDisabled();
    expect((await cancelPaste.boundingBox())?.y).toBe((await preview.boundingBox())?.y);
    await text.fill("- 3 eggs, beaten\n\n[x] 2 cups flour\n• 1,5kg potatoes");
    await sheet.getByRole("button", { name: "Preview" }).click();
    const review = sheet.getByRole("list", { name: "Ingredients to add" });
    await expect(review.getByRole("listitem")).toHaveCount(3);
    await expect(review.getByRole("listitem").nth(0)).toContainText("3");
    await expect(review.getByRole("listitem").nth(0)).toContainText("eggs, beaten");
    await expect(review.getByRole("listitem").nth(1)).toContainText("looks like a unit");
    await expect(review.getByRole("listitem").nth(2)).toContainText("1.5 kg");
    const back = sheet.getByRole("button", { name: "Back" });
    const add = sheet.getByRole("button", { name: "Add 3 ingredients" });
    const [backBox, addBox, cancelBox] = await Promise.all([back.boundingBox(), add.boundingBox(), cancelPaste.boundingBox()]);
    if (!backBox || !addBox || !cancelBox) throw new Error("Paste review actions must be visible");
    expect([addBox.y, cancelBox.y]).toEqual([backBox.y, backBox.y]);
    expect(cancelBox.x + cancelBox.width).toBeLessThanOrEqual(320);
    await back.click();
    await expect(text).toHaveValue("- 3 eggs, beaten\n\n[x] 2 cups flour\n• 1,5kg potatoes");
    await text.fill("- 3 eggs, beaten\n[x] 2cups flour\n• 1,5kg potatoes");
    await sheet.getByRole("button", { name: "Preview" }).click();
    await sheet.getByRole("button", { name: "Add 3 ingredients" }).click();
    await expect(text).not.toBeVisible();
    const names = sheet.getByRole("textbox", { name: "Ingredient name", exact: true });
    await expect(names).toHaveCount(4);
    for (const [index, name] of ["bread", "eggs, beaten", "flour", "potatoes"].entries()) await expect(names.nth(index)).toHaveValue(name);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await sheet.getByRole("button", { name: "Save", exact: true }).click();
    await expect(sheet).toHaveCount(0);
    await expect(page.getByRole("list", { name: "Ingredients" }).getByRole("listitem")).toHaveText(["1 bread", "3 eggs, beaten", "2 cups flour", "1.5 kg potatoes"]);
  });

  test("pasting several lines into Quick add opens Paste a list filled in", async ({ page, request }) => {
    const recipe = await (await request.post("/api/recipes", { data: { name: "Pasted quickly" } })).json() as { id: number };
    await page.goto(`/recipes/${recipe.id}`);
    await page.getByRole("button", { name: "Edit ingredients" }).click();
    const sheet = page.getByRole("dialog", { name: "Ingredients" });
    const quickAdd = sheet.getByRole("textbox", { name: "Quick add" });
    await quickAdd.focus();
    await page.evaluate(() => {
      const data = new DataTransfer();
      data.setData("text/plain", "500ml milk\n2 eggs");
      document.activeElement?.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true }));
    });
    await expect(sheet.getByRole("textbox", { name: "List text" })).toHaveValue("500ml milk\n2 eggs");
    await sheet.getByRole("button", { name: "Cancel paste", exact: true }).click();
    await expect(sheet.getByRole("textbox", { name: "List text" })).toBeHidden();
    await expect(sheet.getByRole("button", { name: "Paste a list", exact: true })).toBeFocused();
    await expect(quickAdd).toHaveValue("");
  });
});
