import { Button, Message, Popup, TextField } from "@marekbleschke/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router";
import { formatServings } from "../numbers";
import { toServingsRequest, servingsLabel } from "../intake/recipeEntryForm";
import { fetchRecipes, recipesKey } from "../recipes/recipeList";
import { recipeGroceriesQuery, type RecipeGroceries } from "../recipes/recipeGroceries";
import { addRecipeToList, newListFromRecipe } from "./recipeListAdds";
import type { ListId } from "./waitingChanges";
import { ListChoice } from "./ListChoice";
import { useOfflineStatus } from "../offline/offline";
import { RecipePicker } from "../recipes/RecipePicker";

// The servings to buy for, as typed, starting at the recipe's serving count.
function useServings(initial: number) {
  const [text, setText] = useState(formatServings(initial));
  const [problem, setProblem] = useState<string>();
  return {
    field: <TextField label="Servings" inputMode="decimal" value={text} error={problem} onChange={(value) => { setText(value); setProblem(undefined); }} />,
    // The servings typed, or undefined after showing what's wrong with them.
    // Left as they started, they are the recipe's exact count.
    read() {
      if (text === formatServings(initial)) return initial;
      const request = toServingsRequest(text);
      if ("body" in request) return request.body.servings;
      setProblem(request.problems.servings);
      return undefined;
    },
  };
}

// Adding a recipe from a grocery list: pick it, then say for how many servings.
export function AddRecipeSheet({ listId, offline, onClose }: { listId: ListId; offline: boolean; onClose: () => void }) {
  const [picked, setPicked] = useState<RecipeGroceries>();
  return <Popup title="Add a recipe" closeLabel="Close" onClose={onClose} actions={<Button onClick={onClose}>Cancel</Button>}>
    {picked
      ? <AddPicked key={picked.id} recipe={picked} listId={listId} offline={offline} onBack={() => setPicked(undefined)} onClose={onClose} />
      : <RecipeChoice onPick={setPicked} />}
  </Popup>;
}

function RecipeChoice({ onPick }: { onPick: (recipe: RecipeGroceries) => void }) {
  const recipes = useQuery(recipeGroceriesQuery);
  // Groups and macros come from the recipe summaries; offline, without them,
  // the picker lists plain recipes.
  const summaries = useQuery({ queryKey: recipesKey, queryFn: fetchRecipes });
  const known = new Map((summaries.data ?? []).map((summary) => [summary.id, summary]));
  const all = (recipes.data ?? []).map((recipe) => ({ ...recipe, macros: known.get(recipe.id)?.macros ?? null, variantGroup: known.get(recipe.id)?.variantGroup ?? null }));
  if (recipes.isPending) return <Message kind="status">Loading recipes…</Message>;
  if (!recipes.data) return <Message kind="error" actions={<Button onClick={() => void recipes.refetch()}>Try again</Button>}>Couldn't load recipes.</Message>;
  if (all.length === 0) return <Message kind="empty">No recipes yet.</Message>;
  return <>
    <RecipePicker recipes={all} detail={(recipe) => servingsLabel(recipe.servings)} onPick={onPick} />
  </>;
}

function AddPicked({ recipe, listId, offline, onBack, onClose }: { recipe: RecipeGroceries; listId: ListId; offline: boolean; onBack: () => void; onClose: () => void }) {
  const client = useQueryClient();
  const servings = useServings(recipe.servings);
  const add = useMutation({ networkMode: "always", mutationFn: (count: number) => addRecipeToList(client, listId, recipe.id, count, offline), onSuccess: onClose });
  return <form noValidate className="flex flex-col gap-4" onSubmit={(event) => {
    event.preventDefault();
    const count = servings.read();
    if (count !== undefined && !add.isPending) add.mutate(count);
  }}>
    <div><Button disabled={add.isPending} onClick={onBack}>Back</Button></div>
    <p className="text-lg font-semibold">{recipe.name}</p>
    {servings.field}
    <Button type="submit" kind="main" disabled={add.isPending}>Add to list</Button>
    {add.isError && <Message kind="error">{add.error.message}</Message>}
  </form>;
}

// Adding a recipe from its own page, to a new grocery list or an existing one.
export function RecipeToListSheet({ recipe, onClose }: { recipe: { id: number; servings: number }; onClose: () => void }) {
  const client = useQueryClient();
  const navigate = useNavigate();
  const { offline } = useOfflineStatus();
  const servings = useServings(recipe.servings);
  const add = useMutation({ networkMode: "always", mutationFn: async ({ listId, count }: { listId?: ListId; count: number }): Promise<ListId> => {
    if (listId === undefined) return newListFromRecipe(client, recipe.id, count, offline);
    await addRecipeToList(client, listId, recipe.id, count, offline);
    return listId;
  }, onSuccess: (listId) => {
    onClose();
    navigate(`/groceries/${listId}`);
  } });
  function addTo(listId?: ListId) {
    const count = servings.read();
    if (count !== undefined) add.mutate({ listId, count });
  }
  return <Popup title="Add to grocery list" closeLabel="Close" onClose={onClose}>
    {servings.field}
    <ListChoice disabled={add.isPending} onNew={() => addTo()} onExisting={addTo} onBack={() => add.reset()} onClose={onClose} />
    {add.isError && <Message kind="error">{add.error.message}</Message>}
  </Popup>;
}
