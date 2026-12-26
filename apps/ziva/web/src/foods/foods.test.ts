import { describe, expect, it } from "vitest";
import { deletionImpact } from "./foods";

describe("deleting a food", () => {
  it("says how many recipes lose their links", () => {
    expect(deletionImpact(0)).toBe("No recipes use it.");
    expect(deletionImpact(1)).toBe("1 recipe uses it. Its ingredients keep their names but are unlinked, so its computed macros change.");
    expect(deletionImpact(3)).toBe("3 recipes use it. Their ingredients keep their names but are unlinked, so their computed macros change.");
  });
});
