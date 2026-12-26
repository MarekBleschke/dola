import { Message, SortableList, SortableRow } from "@marekbleschke/ui";
import { useState } from "react";
import type { Plan, PlanView } from "./planData";
import type { PlanChange } from "./planChanges";
import { sortTexts } from "./sortTexts";

export type CookOrderProps = { plan: Plan; view: PlanView; onChange: (change: PlanChange) => Promise<Plan | null>; disabled: boolean };
type GuideRecipe = PlanView["guide"]["recipes"][number];

export function CookOrder({ view, onChange, disabled }: CookOrderProps) {
  const [pending, setPending] = useState<GuideRecipe[] | null>(null);
  const shown = pending ?? view.guide.recipes;

  const byId = new Map(shown.map(recipe => [recipe.recipeId, recipe]));

  function reorder(ids: number[]) {
    if (disabled) return;
    const next = ids.flatMap(id => byId.get(id) ?? []);
    setPending(next);
    // Keep the landed order through the save and guide refresh. An earlier save
    // must not clear the optimistic order from a later drag queued behind it.
    void onChange(latest => ({ ...latest, cookOrder: next.map(recipe => recipe.recipeId) })).finally(() => {
      setPending(current => current === next ? null : current);
    });
  }

  if (!shown.length) return <Message kind="empty">No recipes in this plan.</Message>;
  return <SortableList label="Cook order" ids={shown.map(recipe => recipe.recipeId)} disabled={disabled}
    onReorder={reorder} texts={sortTexts("recipe", id => byId.get(id)?.name ?? "Recipe")}>
    {shown.map((recipe, index) => <SortableRow key={recipe.recipeId} id={recipe.recipeId} gripLabel={`Move ${recipe.name}`} name={`${index + 1}. ${recipe.name}`} />)}
  </SortableList>;
}
