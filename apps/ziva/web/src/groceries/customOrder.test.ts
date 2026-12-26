import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, test } from "vitest";
import { dropPlace } from "../ui/dropPlace";
import { applyMove, moveBlock, moveBlockIfChanged } from "./customOrder";

// The server applies a relative move with MovedGroceryOrder, tested against the
// same cases, so the list the device shows after a waiting move is the list the
// server makes of it.
type SharedMove = { name: string; order: number[]; moved: number[]; place: "top" | "bottom" | "after"; after?: number; want: number[] };
const sharedMoves = JSON.parse(readFileSync(resolve(__dirname, "../../../internal/mealprep/domain/testdata/grocery_moves.json"), "utf8")) as SharedMove[];
test.each(sharedMoves.map((move) => [move.name, move] as const))("a move %s lands where the server puts it", (_name, move) => {
  expect(applyMove(move.order, move.moved, move.place === "after" ? { after: move.after ?? 0 } : move.place)).toEqual(move.want);
});

test("a move that changes nothing gives no new order to save", () => {
  expect(moveBlockIfChanged(["a", "b", "c"], ["a", "b"], "top")).toBeUndefined();
  expect(moveBlockIfChanged(["a", "b", "c"], ["c"], { after: "b" })).toBeUndefined();
  expect(moveBlockIfChanged(["a", "b", "c"], ["a", "b"], "bottom")).toEqual(["c", "a", "b"]);
});

// Items a–f in their custom order.
const order = ["a", "b", "c", "d", "e", "f"];

test("non-adjacent items moved to the top land first, one after another, in their existing order", () => {
  expect(moveBlock(order, ["e", "b", "d"], "top")).toEqual(["b", "d", "e", "a", "c", "f"]);
});

test("non-adjacent items moved to the bottom land last, one after another, in their existing order", () => {
  expect(moveBlock(order, ["d", "a", "c"], "bottom")).toEqual(["b", "e", "f", "a", "c", "d"]);
});

test("a selection that already sits together keeps its order and moves as one", () => {
  expect(moveBlock(order, ["c", "d"], "top")).toEqual(["c", "d", "a", "b", "e", "f"]);
  expect(moveBlock(order, ["c", "d"], "bottom")).toEqual(["a", "b", "e", "f", "c", "d"]);
});

test("a selection that includes the first or last item", () => {
  expect(moveBlock(order, ["a", "c"], "top")).toEqual(["a", "c", "b", "d", "e", "f"]);
  expect(moveBlock(order, ["a", "c"], "bottom")).toEqual(["b", "d", "e", "f", "a", "c"]);
  expect(moveBlock(order, ["d", "f"], "bottom")).toEqual(["a", "b", "c", "e", "d", "f"]);
  expect(moveBlock(order, ["d", "f"], "top")).toEqual(["d", "f", "a", "b", "c", "e"]);
});

test("items moved to the cart keep their place relative to everything else", () => {
  // b and e are checked and moved to the cart, out of sight; they are never part of a selection.
  expect(moveBlock(order, ["c", "f"], "top")).toEqual(["c", "f", "a", "b", "d", "e"]);
  expect(moveBlock(order, ["a", "d"], "bottom")).toEqual(["b", "c", "e", "f", "a", "d"]);
});

test("a block dropped after an item lands right after it", () => {
  expect(moveBlock(order, ["a", "e"], { after: "c" })).toEqual(["b", "c", "a", "e", "d", "f"]);
});

test("a block dropped after one of its own items goes after the nearest unselected item above it", () => {
  expect(moveBlock(order, ["b", "d", "f"], { after: "d" })).toEqual(["a", "c", "b", "d", "f", "e"]);
  expect(moveBlock(order, ["a", "b", "e"], { after: "b" })).toEqual(["a", "b", "e", "c", "d", "f"]);
});

test("ids that are not in the order are ignored", () => {
  expect(moveBlock(order, ["z", "c"], "top")).toEqual(["c", "a", "b", "d", "e", "f"]);
});

test("dropped blocks land one after another in their order, with hidden items keeping their place", () => {
  // b is checked and moved to the cart, out of sight.
  const place = dropPlace(["a", "c", "d", "e", "f"], ["a", "e"], "a", "d");
  expect(moveBlock(order, ["a", "e"], place)).toEqual(["b", "c", "d", "a", "e", "f"]);
});
