import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { useReloadHold } from "../useReloadHold";
import { useRequestKey, type SendOnce } from "../useRequestKey";
import { currentPlanViewKey } from "../plans/currentPlan";
import { foodsKey } from "../foods/foods";
import { planDocumentsKey, plansKey, planViewsKey } from "../plans/planData";
import { fetchRecipe, isRecipeNotFound } from "./recipeList";
import { refreshLibrary } from "./refreshLibrary";
import { recipeGroceriesKey } from "./recipeGroceries";
import { emptyDraft, fieldProblems, macroFields, macroOverrideOf, toDraft, toRequest, type FieldProblems, type IngredientRow, type RecipeDocument, type RecipeDraft } from "./recipeDraft";
type ApiProblem = components["schemas"]["ErrorModel"];
// The override is all four macros or none, which the form checks before sending,
// answering the way the server answers a recipe it can't save.
function partialOverride(draft: RecipeDraft): ApiProblem | undefined {
  const override = macroOverrideOf(draft);
  if (!("missing" in override)) return undefined;
  return {
    type: "about:blank",
    status: 422,
    detail: "Enter all four macros, or clear them to leave the macros unknown.",
    errors: override.missing.map((location) => ({ location, message: "Enter a value, or clear all four." })),
  };
}

async function saveRecipe(existing: Pick<RecipeDocument, "id" | "revision"> | undefined, draft: RecipeDraft, sendOnce: SendOnce) {
  const partial = partialOverride(draft);
  if (partial) throw partial;
  const invalid = [
    ...(["servings", ...macroFields] as const).filter((field) => draft[field] === "NaN"),
    ...draft.ingredients.flatMap((row, index) => row.amount === "NaN" ? [`ingredients[${index}].amount`] : []),
  ];
  if (invalid.length > 0) {
    throw {
      type: "about:blank",
      status: 422,
      detail: "Correct the numbers before saving.",
      errors: invalid.map((location) => ({ location, message: "Enter a number." })),
    } satisfies ApiProblem;
  }
  const body = toRequest(draft);
  const { data, error } = existing
    ? await api.PUT("/recipes/{id}", {
        params: { path: { id: existing.id } },
        body: { ...body, revision: existing.revision },
      })
    : await sendOnce(body, (header) => api.POST("/recipes", { params: { header }, body }));
  if (error) throw error;
  return data;
}

export function useRecipeDraft(opened?: RecipeDocument, onSaved?: (document: RecipeDocument) => void) {
  const queryClient = useQueryClient();
  // The version the draft was filled from, whose revision a save must send. The
  // query's copy could move on without the draft.
  const [recipe, setRecipe] = useState(opened);
  const [draft, setDraft] = useState<RecipeDraft>(() => (recipe ? toDraft(recipe) : emptyDraft));
  const [problems, setProblems] = useState<FieldProblems>({});
  // Edits live only in this form until Save, even after focus has left the fields.
  const [dirty, setDirty] = useState(false);
  useReloadHold(dirty);

  async function show(document: RecipeDocument) {
    // A read that is still under way, such as the one after a refused save, may
    // bring an older version than this one.
    await queryClient.cancelQueries({ queryKey: ["recipe", document.id] });
    queryClient.setQueryData(["recipe", document.id], document);
    void queryClient.invalidateQueries({ queryKey: currentPlanViewKey });
    void refreshLibrary(queryClient);
    void queryClient.invalidateQueries({ queryKey: recipeGroceriesKey });
    void queryClient.invalidateQueries({ queryKey: plansKey });
    void queryClient.invalidateQueries({ queryKey: planViewsKey });
    // Saving copies the Catalog products picked for ingredients into foods.
    void queryClient.invalidateQueries({ queryKey: foodsKey });
    // A recipe changes what plans yield, without changing their documents or
    // revisions. Mark documents stale for the next visit; keep open drafts.
    void queryClient.invalidateQueries({ queryKey: planDocumentsKey, refetchType: "none" });
    setDraft(toDraft(document));
    setRecipe(document);
    setDirty(false);
  }

  const sendOnce = useRequestKey();
  const save = useMutation<RecipeDocument, ApiProblem, RecipeDraft>({
    networkMode: "always",
    mutationFn: (submitted) => saveRecipe(recipe, submitted, sendOnce),
    onMutate: () => latest.reset(),
    onSuccess: async (document) => {
      setProblems({});
      await show(document);
      onSaved?.(document);
    },
    onError: (error, submitted) => {
      setProblems(fieldProblems(error.errors ?? [], submitted.ingredients));
      // The page behind the popup is as old as the draft.
      if (recipe && (error.status === 409 || isRecipeNotFound(error))) void queryClient.invalidateQueries({ queryKey: ["recipe", recipe.id] });
    },
  });
  // Replaces what was typed, so only when asked.
  const latest = useMutation<RecipeDocument, ApiProblem>({
    networkMode: "always",
    mutationFn: () => fetchRecipe(recipe?.id ?? 0),
    onSuccess: async (newer) => {
      await show(newer);
      setProblems({});
      save.reset();
    },
  });
  const deletedElsewhere = recipe !== undefined && (isRecipeNotFound(save.error) || isRecipeNotFound(latest.error));
  const changedElsewhere = recipe !== undefined && !deletedElsewhere && save.error?.status === 409;
  const failure = save.isError && !changedElsewhere && !deletedElsewhere ? (save.error.detail ?? "Couldn't save the recipe.") : undefined;
  const latestFailure = changedElsewhere && latest.isError ? problemMessage(latest.error, "Couldn't load the latest version.") : undefined;

  function change(part: Partial<RecipeDraft>) {
    setDraft((current) => ({ ...current, ...part }));
    setDirty(true);
  }

  // Goes through the current draft, because the quick-add line adds rows once the
  // server has answered, by which time this render's draft may be out of date.
  function addRow(row: IngredientRow) {
    setDraft((current) => ({ ...current, ingredients: [...current.ingredients, row] }));
    setDirty(true);
  }

  // Discards the override, leaving the recipe's macros unknown once saved.
  function clearMacros() {
    change({ calories: "", protein: "", carbs: "", fat: "" });
  }

  return { recipe, draft, problems, failure, changedElsewhere, deletedElsewhere, latestFailure, save, latest, change, addRow, clearMacros };
}
