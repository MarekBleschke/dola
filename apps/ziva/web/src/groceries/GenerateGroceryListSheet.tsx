import { Message, Popup } from "@marekbleschke/ui";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router";
import { planChangesScope } from "../plans/planChanges";
import { addPlanToList, newListFromPlan } from "./planListAdds";
import type { ListId } from "./waitingChanges";
import { ListChoice } from "./ListChoice";
import { useOfflineStatus } from "../offline/offline";

// Shared by the Plans library and the plan page's actions. It works offline
// (ADR 0006): a new list is created on the device and the plan added to it, or
// to an existing list, from the device's copy of the plan's view. The mutation
// waits for the plan's own changes, so the plan is added as last saved.
export function GenerateGroceryListSheet({ planId, onClose }: { planId: number; onClose: () => void }) {
  const client = useQueryClient();
  const navigate = useNavigate();
  const { offline } = useOfflineStatus();
  const generate = useMutation({ networkMode: "always", scope: planChangesScope(planId), mutationFn: async (listId: ListId | undefined): Promise<ListId> => {
    if (listId === undefined) return newListFromPlan(client, planId, offline);
    await addPlanToList(client, listId, planId, offline);
    return listId;
  }, onSuccess: (listId) => {
    onClose();
    navigate(`/groceries/${listId}`);
  } });
  return <Popup title="Generate grocery list" closeLabel="Close" onClose={onClose}>
    <ListChoice disabled={generate.isPending} onNew={() => generate.mutate(undefined)} onExisting={(id) => generate.mutate(id)} onBack={() => generate.reset()} onClose={onClose} />
    {generate.isPending && <Message kind="status">Generating grocery list…</Message>}
    {generate.isError && <Message kind="error">{generate.error.message}</Message>}
  </Popup>;
}
