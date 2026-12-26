import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { currentPlanViewKey } from "../plans/currentPlan";
import { planDocumentsKey, plansKey, planViewsKey } from "../plans/planData";
import { recipeGroceriesKey } from "./recipeGroceries";
import { refreshLibrary } from "./refreshLibrary";
import {
  deleteVariantGroup,
  previewVariantGroupDeletion,
  variantGroupsKey,
  type GroupDeletionMode,
  type VariantGroup,
} from "./variantGroupData";
import { useOfflineStatus } from "../offline/offline";
import { Button, Message, Popup } from "@marekbleschke/ui";

function count(n: number, one: string, many: string) {
  return `${n} ${n === 1 ? one : many}`;
}

// Asks what becomes of the group's recipes: ungrouped, they stay in the
// library; deleted, their plan meals become placeholders named after them. The
// counts are asked afresh each time the sheet opens.
export function DeleteVariantGroupSheet({ group, onClose }: { group: VariantGroup; onClose: () => void }) {
  const queryClient = useQueryClient();
  const { offline } = useOfflineStatus();
  const preview = useQuery({
    queryKey: [...variantGroupsKey, group.id, "deletion"],
    queryFn: () => previewVariantGroupDeletion(group.id),
    gcTime: 0,
    retry: false,
  });
  const remove = useMutation({
    networkMode: "always",
    mutationFn: (mode?: GroupDeletionMode) => deleteVariantGroup(group.id, mode),
    onSuccess: async (_, mode) => {
      if (mode === "delete-recipes") {
        queryClient.removeQueries({ queryKey: ["recipe"] });
        queryClient.removeQueries({ queryKey: planDocumentsKey });
        queryClient.removeQueries({ queryKey: planViewsKey });
        for (const queryKey of [currentPlanViewKey, recipeGroceriesKey, plansKey]) void queryClient.invalidateQueries({ queryKey });
      } else {
        void queryClient.invalidateQueries({ queryKey: ["recipe"] });
      }
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: variantGroupsKey }),
        refreshLibrary(queryClient),
      ]);
      onClose();
    },
  });
  const disabled = offline || remove.isPending;
  const deletion = preview.data;
  return <Popup title={`Delete ${group.name}?`} closeLabel="Close" onClose={onClose}
    actions={<>
      {deletion?.recipeCount === 0 && <Button kind="danger" disabled={disabled} onClick={() => remove.mutate(undefined)}>Delete group</Button>}
      {deletion && deletion.recipeCount > 0 && <>
        <Button disabled={disabled} onClick={() => remove.mutate("ungroup")}>Ungroup</Button>
        <Button kind="danger" disabled={disabled} onClick={() => remove.mutate("delete-recipes")}>Delete recipes</Button>
      </>}
      <Button onClick={onClose}>Cancel</Button>
    </>}>
    {preview.isPending && <Message kind="status">Counting its recipes…</Message>}
    {preview.isError && <Message kind="error">{preview.error.message}</Message>}
    {deletion && <p>{group.name} has {deletion.recipeCount === 0 ? "no recipes" : count(deletion.recipeCount, "recipe", "recipes")}. This can't be undone.</p>}
    {deletion && deletion.recipeCount > 0 && <ul className="space-y-1 text-ui-small text-ui-muted">
      <li><span className="font-semibold text-ui-content">Ungroup:</span> recipes stay, plans don't change.</li>
      <li><span className="font-semibold text-ui-content">Delete recipes:</span> {deletion.placeholderMealCount === 0
        ? "no plan meals use them."
        : `${count(deletion.placeholderMealCount, "plan meal becomes a placeholder", "plan meals become placeholders")}.`}</li>
    </ul>}
    {offline && <Message kind="status">Deleting needs the server.</Message>}
    {remove.isError && <Message kind="error">{remove.error.message}</Message>}
  </Popup>;
}
