import { expect, test } from "vitest";
import { dropPlace } from "./dropPlace";

// Dropping a dragged row: `shown` are the rows on screen, the held row is dropped
// over another one. Like a single row, it goes below the row it is dropped over
// when dragged down and above it when dragged up.
const shown = ["a", "c", "d", "e", "f"];

test("a block dragged down lands after the row it is dropped over", () => {
  expect(dropPlace(shown, ["a", "e"], "a", "d")).toEqual({ after: "d" });
});

test("a block dragged up lands after the shown row above the drop spot", () => {
  expect(dropPlace(shown, ["c", "f"], "f", "e")).toEqual({ after: "d" });
});

test("a block dragged above the first shown row goes to the top", () => {
  expect(dropPlace(shown, ["d"], "d", "a")).toBe("top");
});

test("the block's own rows above the drop spot are skipped, since they move with it", () => {
  expect(dropPlace(shown, ["a", "c", "f"], "f", "d")).toBe("top");
  expect(dropPlace(shown, ["a", "d", "f"], "a", "e")).toEqual({ after: "e" });
  expect(dropPlace(shown, ["c", "e", "f"], "c", "f")).toEqual({ after: "d" });
});
