import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { useReloadHold } from "../useReloadHold";
import { useRequestKey, type SendOnce } from "../useRequestKey";
import { currentPlanViewKey } from "../plans/currentPlan";
import { foodsKey } from "../foods/foods";
import { planDocumentsKey, plansKey, planViewsKey } from "../plans/planData";
import { fetchRecipe } from "./recipeList";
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

export function useRecipeDraft(recipe?: RecipeDocument, onSaved?: (document: RecipeDocument) => void) {
  const queryClient = useQueryClient();
  const [draft, setDraft] = useState<RecipeDraft>(() => (recipe ? toDraft(recipe) : emptyDraft));
  // The revision the draft was filled from, which is what a save must send. The
  // query's copy could move on without the draft.
  const [revision, setRevision] = useState(recipe?.revision ?? 0);
  const [problems, setProblems] = useState<FieldProblems>({});
  const [failure, setFailure] = useState<string>();
  // Edits live only in this form until Save, even after focus has left the fields.
  const [dirty, setDirty] = useState(false);
  useReloadHold(dirty);

  function show(document: RecipeDocument) {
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
    setRevision(document.revision);
    setDirty(false);
  }

  const sendOnce = useRequestKey();
  const save = useMutation<RecipeDocument, ApiProblem, RecipeDraft>({
    networkMode: "always",
    mutationFn: (submitted) => saveRecipe(recipe && { id: recipe.id, revision }, submitted, sendOnce),
    onMutate: () => {
      setFailure(undefined);
    },
    onSuccess: (document) => {
      setProblems({});
      show(document);
      onSaved?.(document);
    },
    onError: async (error, submitted) => {
      setProblems(fieldProblems(error.errors ?? [], submitted.ingredients));
      if (recipe && error.status === 409) {
        await showNewerVersion(recipe.id);
      } else {
        setFailure(error.detail ?? "Couldn't save the recipe.");
      }
    },
  });

  async function showNewerVersion(id: number) {
    try {
      show(await fetchRecipe(id));
      setFailure("This recipe changed elsewhere, so your edits weren't saved. This is the newer version.");
    } catch {
      setFailure("This recipe changed elsewhere, so your edits weren't saved. Reload the page to see the newer version.");
    }
  }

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

  return { draft, problems, failure, save, change, addRow, clearMacros };
}
