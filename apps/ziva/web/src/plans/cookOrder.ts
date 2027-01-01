import type { PlanView } from "./planData";

type GuideRecipe = PlanView["guide"]["recipes"][number];

// The guide's recipes in the plan's order, which is ahead of the guide's own until a
// save and the guide's reload are done. As on the server, recipes the order doesn't
// have go last, and each row is numbered from where it now sits, so the numbers follow
// a drag before its save comes back.
export function inCookOrder(recipes: readonly GuideRecipe[], cookOrder: readonly number[]): GuideRecipe[] {
  const position = new Map(cookOrder.map((id, index) => [id, index]));
  const positionOf = (id: number) => position.get(id) ?? cookOrder.length;
  return recipes
    .toSorted((a, b) => positionOf(a.recipeId) - positionOf(b.recipeId))
    .map((recipe, index) => (recipe.number === index + 1 ? recipe : { ...recipe, number: index + 1 }));
}
