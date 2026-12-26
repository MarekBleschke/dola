import { ApiError } from "../api/errors";
import { expect, test } from "vitest";
import { isSummaryDayIncomplete, planCounts } from "./planData";

test.each([
  [{ dayCount: 0, recipeCount: 0, warningCount: 0 }, "0 days · 0 recipes · 0 warnings"],
  [{ dayCount: 1, recipeCount: 1, warningCount: 1 }, "1 day · 1 recipe · 1 warning"],
  [{ dayCount: 7, recipeCount: 12, warningCount: 2 }, "7 days · 12 recipes · 2 warnings"],
])("counts %j as %s", (plan, expected) => {
  expect(planCounts(plan)).toBe(expected);
});

test("an API error says what the first problem is", () => {
  const error = new ApiError(422, {
    detail: "the plan is not valid",
    errors: [{ message: "a plan needs a name", location: "name" }],
  });

  expect(error.message).toBe("a plan needs a name");
});

test("an API error with no problems listed falls back on its detail", () => {
  expect(new ApiError(404, { detail: "this plan doesn't exist" }).message).toBe("this plan doesn't exist");
});

const summaryMacros = { calories: 400, protein: 30, carbs: 20, fat: 10 };
const zeroMacros = { calories: 0, protein: 0, carbs: 0, fat: 0 };

test.each([
  ["no meals", [], false],
  ["only known macros", [{ placeholder: false, macros: summaryMacros }], false],
  ["a recipe whose macros are all 0", [{ placeholder: false, macros: zeroMacros }], false],
  ["a placeholder", [{ placeholder: false, macros: summaryMacros }, { placeholder: true, macros: zeroMacros }], true],
  ["a recipe with unknown macros", [{ placeholder: false, macros: summaryMacros }, { placeholder: false, macros: null }], true],
])("whether a day of the plan's summary is incomplete: %s", (_name, meals, expected) => {
  expect(isSummaryDayIncomplete({ meals })).toBe(expected);
});
