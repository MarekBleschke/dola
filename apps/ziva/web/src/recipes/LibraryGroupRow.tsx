import { Button, DeletePopup, IconButton, List, Message, PencilIcon, PlusIcon, Popup, Row, TextField, TrashIcon } from "@marekbleschke/ui";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useOfflineStatus } from "../offline/offline";
import { AddToBookSheet } from "./AddToBook";
import { DeleteVariantGroupSheet } from "./DeleteVariantGroup";
import { matchRecipes } from "./libraryFilter";
import { addVariantGroupToBook } from "./recipeBookData";
import type { RecipeSummary } from "./recipeList";
import { refreshLibrary } from "./refreshLibrary";
import { addRecipeToVariantGroup, removeRecipeFromVariantGroup, renameVariantGroup, type VariantGroup } from "./variantGroupData";
import { GroupNameSheet, GroupRow, type ShownGroup } from "./VariantGroups";

// A group in All recipes, with the actions that change the group itself and
// the one that files it in a book.
// recipes is the whole library, to pick recipes to add from.
export function LibraryGroupRow({ recipes, ...shown }: ShownGroup & { recipes: RecipeSummary[] }) {
  const { group } = shown;
  const [renaming, setRenaming] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [adding, setAdding] = useState(false);
  const [filing, setFiling] = useState(false);
  // The name of the book the group was last added to here.
  const [filedIn, setFiledIn] = useState<string>();
  const [removing, setRemoving] = useState<RecipeSummary>();
  const { offline } = useOfflineStatus();
  return <GroupRow {...shown} emptyHint="Add existing recipes, or choose the group when editing a recipe's basics."
    variantActions={(recipe) => <IconButton kind="danger" label={`Remove ${recipe.name} from group`} icon={<TrashIcon />} disabled={offline} onClick={() => setRemoving(recipe)} />}>
    <div className="flex flex-wrap gap-2 py-2">
      <Button icon={<PlusIcon size="small" />} disabled={offline} onClick={() => setAdding(true)}>Add recipe</Button>
      <Button disabled={offline} onClick={() => setFiling(true)}>Add to recipe book</Button>
      <IconButton label="Rename group" icon={<PencilIcon />} disabled={offline} onClick={() => setRenaming(true)} />
      <IconButton kind="danger" label="Delete group" icon={<TrashIcon />} disabled={offline} onClick={() => setDeleting(true)} />
    </div>
    {filedIn !== undefined && <Message kind="status">Added to {filedIn}.</Message>}
    {removing && <RemoveRecipeSheet group={group} recipe={removing} onClose={() => setRemoving(undefined)} />}
    {adding && <AddRecipeSheet group={group} recipes={recipes.filter((recipe) => recipe.variantGroup?.id !== group.id)} onClose={() => setAdding(false)} />}
    {filing && <AddToBookSheet file={(bookId) => addVariantGroupToBook(bookId, group.id)} onFiled={(book) => setFiledIn(book.name)} onClose={() => setFiling(false)} />}
    {renaming && <GroupNameSheet title={`Rename ${group.name}`} name={group.name} action="Rename" onSave={(name) => renameVariantGroup(group.id, name)} onClose={() => setRenaming(false)} />}
    {deleting && <DeleteVariantGroupSheet group={group} onClose={() => setDeleting(false)} />}
  </GroupRow>;
}

// Changes which recipes are in a group, then refreshes everything that shows
// recipes with their group.
function useGroupMembership<Recipe>(change: (recipe: Recipe) => Promise<unknown>, onDone?: () => void) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: change,
    onSuccess: async () => {
      await Promise.all([refreshLibrary(queryClient), queryClient.invalidateQueries({ queryKey: ["recipe"] })]);
      onDone?.();
    },
  });
}

// Asks before taking a recipe out of its group; it stays in the library.
function RemoveRecipeSheet({ group, recipe, onClose }: { group: VariantGroup; recipe: RecipeSummary; onClose: () => void }) {
  const { offline } = useOfflineStatus();
  const remove = useGroupMembership(() => removeRecipeFromVariantGroup(group.id, recipe.id), onClose);
  return <DeletePopup title={`Remove ${recipe.name} from ${group.name}?`} closeLabel="Close" deleteLabel="Remove" cancelLabel="Cancel"
    onClose={onClose} onDelete={() => remove.mutate()} disabled={offline || remove.isPending}>
    <p>It stays in the library as a stand-alone recipe. Plans don't change.</p>
    {offline && <Message kind="status">Editing needs the server.</Message>}
    {remove.isError && <Message kind="error">{remove.error.message}</Message>}
  </DeletePopup>;
}

// Picks a recipe to put in the group, found by a search. One in another group
// is moved, which the list says.
function AddRecipeSheet({ group, recipes, onClose }: { group: VariantGroup; recipes: RecipeSummary[]; onClose: () => void }) {
  const { offline } = useOfflineStatus();
  const [search, setSearch] = useState("");
  const add = useGroupMembership((recipe: RecipeSummary) => addRecipeToVariantGroup(group.id, recipe.id), onClose);
  const found = matchRecipes(recipes, search, undefined).map(({ recipe }) => recipe);
  return <Popup title={`Add a recipe to ${group.name}`} closeLabel="Close" onClose={onClose} actions={<Button onClick={onClose}>Cancel</Button>}>
    {recipes.length > 0 && <TextField type="search" label="Search recipes" placeholder="Search recipes" hideLabel value={search} onChange={setSearch} />}
    {found.length === 0
      ? <Message kind="empty">{recipes.length === 0 ? "Every recipe is already in this group." : "No recipes match."}</Message>
      : <List label="Recipes">
        {found.map((recipe) => <Row key={recipe.id} name={recipe.name} openDisabled={offline || add.isPending} onOpen={() => add.mutate(recipe)}
          detail={recipe.variantGroup && `In ${recipe.variantGroup.name}; adding moves it here`} />)}
      </List>}
    {offline && <Message kind="status">Editing needs the server.</Message>}
    {add.isError && <Message kind="error">{add.error.message}</Message>}
  </Popup>;
}
