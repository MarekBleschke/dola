import { expect, it } from "vitest";
import { moveRows } from "./moveRows";

const ids = ["a", "b", "c", "d", "e"];
const move = (block: string[], held: string, over: string) => moveRows(ids, block, held, over).join("");

it("a row dragged down lands below the row it is over, and one dragged up above it", () => {
  expect(move(["a"], "a", "c")).toBe("bcade");
  expect(move(["d"], "d", "b")).toBe("adbce");
  expect(move(["a"], "a", "e")).toBe("bcdea");
  expect(move(["e"], "e", "a")).toBe("eabcd");
});

it("a block comes together where its held row lands, in the list's order", () => {
  expect(move(["e", "a"], "a", "c")).toBe("bcaed");
  expect(move(["b", "e"], "e", "d")).toBe("acbed");
  expect(move(["b", "c"], "c", "a")).toBe("bcade");
});

it("dropped over a row of its own, a block lands after the rows above that stay", () => {
  expect(move(["b", "e"], "e", "b")).toBe("abecd");
  expect(move(["a", "e"], "a", "e")).toBe("bcdae");
});

it("dropped where it was lifted, nothing moves, even when the block is apart", () => {
  expect(move(["a", "c"], "c", "c")).toBe("abcde");
});
