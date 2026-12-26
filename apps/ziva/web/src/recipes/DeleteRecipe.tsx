import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { currentPlanViewKey } from "../plans/currentPlan";
import { planDocumentsKey, plansKey, planViewsKey } from "../plans/planData";
import { refreshLibrary } from "./refreshLibrary";
import { recipeGroceriesKey } from "./recipeGroceries";
import type { RecipeDocument } from "./recipeDraft";
import { Button, DeletePopup, Message } from "@marekbleschke/ui";
type ApiProblem = components["schemas"]["ErrorModel"];
// returnTo is the screen shown once the recipe is gone.
export function DeleteRecipe({ recipe, disabled, returnTo }: { recipe: RecipeDocument; disabled: boolean; returnTo: string }) {
  const [asking, setAsking] = useState(false);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const mealCount = recipe.usedBy.reduce((sum, use) => sum + use.mealCount, 0);
  const remove = useMutation<null, ApiProblem>({
    networkMode: "always",
    mutationFn: async () => {
      const { error } = await api.DELETE("/recipes/{id}", { params: { path: { id: recipe.id } } });
      if (error) throw error;
      return null;
    },
    onSuccess: () => {
      queryClient.removeQueries({ queryKey: ["recipe", recipe.id] });
      queryClient.removeQueries({ queryKey: planDocumentsKey });
      queryClient.removeQueries({ queryKey: planViewsKey });
      void queryClient.invalidateQueries({ queryKey: currentPlanViewKey });
      void refreshLibrary(queryClient);
      void queryClient.invalidateQueries({ queryKey: recipeGroceriesKey });
      void queryClient.invalidateQueries({ queryKey: plansKey });
      void navigate(returnTo);
    },
  });
  return (
    <div>
      <Button kind="danger" disabled={disabled} onClick={() => setAsking(true)}>Delete recipe</Button>
      {asking && (
        <DeletePopup title="Delete recipe" deleteLabel="Delete recipe" cancelLabel="Cancel" closeLabel="Close"
          disabled={remove.isPending || disabled} onClose={() => setAsking(false)} onDelete={() => remove.mutate()}>
          <p>Delete {recipe.name}? This can't be undone.</p>
          {recipe.usedBy.length > 0 && (
            <p>
              Used by {recipe.usedBy.length} {recipe.usedBy.length === 1 ? "plan" : "plans"}{" "}
              ({recipe.usedBy.map((use) => use.planName).join(", ")}). {mealCount}{" "}
              {mealCount === 1 ? "meal becomes a placeholder" : "meals become placeholders"} named {recipe.name}.
            </p>
          )}
        {remove.error?.detail && <Message kind="error">{remove.error.detail}</Message>}
        </DeletePopup>
      )}
    </div>
  );
}
