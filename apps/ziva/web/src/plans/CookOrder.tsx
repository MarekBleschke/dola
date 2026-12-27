import { Message, SortableList, SortableRow } from "@marekbleschke/ui";
import type { Plan, PlanView } from "./planData";
import { changePlan, type PlanChange } from "./planEdits";
import { sortTexts } from "./sortTexts";

export type CookOrderProps = { plan: Plan; view: PlanView; onChange: (change: PlanChange) => Promise<Plan | null>; disabled: boolean };

// The guide's recipes in the plan's order, which is ahead of the guide's own until
// a save and the guide's reload are done. As on the server, recipes the order
// doesn't have go last.
function inCookOrder(recipes: PlanView["guide"]["recipes"], cookOrder: Plan["cookOrder"]) {
  const position = new Map(cookOrder.map((id, index) => [id, index]));
  const positionOf = (id: number) => position.get(id) ?? cookOrder.length;
  return recipes.toSorted((a, b) => positionOf(a.recipeId) - positionOf(b.recipeId));
}

export function CookOrder({ plan, view, onChange, disabled }: CookOrderProps) {
  const shown = inCookOrder(view.guide.recipes, plan.cookOrder);
  const byId = new Map(shown.map(recipe => [recipe.recipeId, recipe]));

  function reorder(ids: number[]) {
    if (disabled) return;
    void onChange(changePlan(latest => ({ ...latest, cookOrder: ids })));
  }

  if (!shown.length) return <Message kind="empty">No recipes in this plan.</Message>;
  return <SortableList label="Cook order" ids={shown.map(recipe => recipe.recipeId)} disabled={disabled}
    onReorder={reorder} texts={sortTexts("recipe", id => byId.get(id)?.name ?? "Recipe")}>
    {shown.map((recipe, index) => <SortableRow key={recipe.recipeId} id={recipe.recipeId} gripLabel={`Move ${recipe.name}`} name={`${index + 1}. ${recipe.name}`} />)}
  </SortableList>;
}
