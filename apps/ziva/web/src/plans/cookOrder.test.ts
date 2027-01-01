import { describe, expect, it } from "vitest";
import { inCookOrder } from "./cookOrder";
import type { PlanView } from "./planData";

type GuideRecipe = PlanView["guide"]["recipes"][number];

const recipe = (recipeId: number, name: string, number: number): GuideRecipe => ({
  recipeId, name, number, placed: true, leftovers: false, totalServings: 1, recipeServings: 1,
  ingredients: [], description: "",
});

describe("inCookOrder", () => {
  const guide = [recipe(1, "Apple soup", 1), recipe(2, "Bread", 2), recipe(3, "Curry", 3)];

  it("keeps the guide's own order and numbers when the plan agrees", () => {
    expect(inCookOrder(guide, [1, 2, 3])).toEqual(guide);
  });

  it("follows an order the guide hasn't caught up with, and renumbers from the new places", () => {
    expect(inCookOrder(guide, [3, 1, 2]).map(({ number, name }) => `${number}. ${name}`))
      .toEqual(["1. Curry", "2. Apple soup", "3. Bread"]);
  });

  it("puts recipes the order doesn't have last, in the guide's order", () => {
    expect(inCookOrder(guide, [3]).map(({ number, name }) => `${number}. ${name}`))
      .toEqual(["1. Curry", "2. Apple soup", "3. Bread"]);
  });

  it("ignores order entries the guide has no recipe for", () => {
    expect(inCookOrder(guide, [9, 2]).map(({ name }) => name)).toEqual(["Bread", "Apple soup", "Curry"]);
  });

  it("has nothing to order in an empty guide", () => {
    expect(inCookOrder([], [1, 2])).toEqual([]);
  });
});
