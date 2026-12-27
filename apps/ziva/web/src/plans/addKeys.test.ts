import { expect, test } from "vitest";
import { createAddKeys } from "./addKeys";

const toast = { placeholderName: "Toast" };

test("an add tried again keeps its key: from the same row at any revision, or from another row at the same one", () => {
  const keys = createAddKeys();
  const key = keys.keyFor(-1, 4, toast);
  expect(keys.keyFor(-1, 5, toast)).toBe(key);
  expect(keys.keyFor(-2, 4, toast)).toBe(key);
});

test("other content, or another row once the plan is newer, is another add", () => {
  const keys = createAddKeys();
  const key = keys.keyFor(-1, 4, toast);
  expect(keys.keyFor(-1, 4, { placeholderName: "Eggs" })).not.toBe(key);
  expect(keys.keyFor(-2, 5, toast)).not.toBe(key);
});

test("a settled add gives its key to nothing, also at the revision it was tried again at", () => {
  const keys = createAddKeys();
  const key = keys.keyFor(-1, 4, toast);
  keys.keyFor(-1, 5, toast);
  keys.forget(key);
  expect(keys.keyFor(-1, 5, toast)).not.toBe(key);
  expect(keys.keyFor(-2, 5, toast)).not.toBe(key);
});
