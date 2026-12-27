import { describe, expect, it } from "vitest";
import { lastCopiedDate, planDayChoices } from "./planCopy";

describe("copying a plan into Intake", () => {
  it("names each plan day by its place and its label", () => {
    expect(planDayChoices([{ id: 7, label: "Mon" }, { id: 4, label: "" }, { id: 9, label: "  Wed " }])).toEqual([
      { id: 7, label: "Day 1 · Mon" },
      { id: 4, label: "Day 2" },
      { id: 9, label: "Day 3 · Wed" },
    ]);
  });

  it("puts the plan's last day on the date as many days on as the plan has after its first", () => {
    expect(lastCopiedDate("2026-12-07", 1)).toBe("2026-12-07");
    expect(lastCopiedDate("2026-12-28", 7)).toBe("2027-01-03");
  });
});
