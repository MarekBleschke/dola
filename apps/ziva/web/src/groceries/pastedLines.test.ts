import { expect, test } from "vitest";
import { pastedLines } from "./pastedLines";

test("each non-empty line is kept as typed once its list marker is removed", () => {
  expect(pastedLines("- 500ml milk\n  * [ ] eggs\r\n\n1. dish soap\n2)\n☑ Bread  \n• - 2 onions")).toEqual(["500ml milk", "eggs", "dish soap", "Bread", "2 onions"]);
});

test("numbering needs a space after it, so an amount at the start of a line stays", () => {
  expect(pastedLines("1.5kg flour\n2) 3 lemons\n10 eggs")).toEqual(["1.5kg flour", "3 lemons", "10 eggs"]);
});

test("at most 50 lines can be pasted at once, with the server's reason", () => {
  const lines = (count: number) => Array.from({ length: count }, (_, index) => `item ${index + 1}`).join("\n");
  expect(pastedLines(lines(50))).toHaveLength(50);
  expect(() => pastedLines(lines(51))).toThrow("At most 50 grocery items can be added at once.");
});

test("text with no lines left is refused with the server's reason", () => {
  expect(() => pastedLines("-\n [ ] \n\n")).toThrow("Use a name and an amount greater than zero; recipe items need an amount.");
});
