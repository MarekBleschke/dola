import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRef, useState, type ComponentProps } from "react";
import { addPlanToList } from "./planListAdds";
import { ListTextActions } from "./ListTextActions";
import type { ListId } from "./waitingChanges";
import { PlanPicker } from "../plans/PlanPicker";
import { Button, CloseIcon, DeletePopup, IconButton, List, Message, Popup, Row, TextField } from "@marekbleschke/ui";

// The sheets a grocery list's page opens from its list actions. Every one of
// them works offline (ADR 0006): what it changes waits on the device and is
// sent with the list's other waiting changes.

export function ListActionsSheet({ checkedInList, listText, onMoveToCart, onRename, onPaste, onAddPlan, onAddRecipe, onDelete, onClose }: {
  checkedInList: number;
  listText: ComponentProps<typeof ListTextActions>["list"];
  onMoveToCart: () => void;
  onRename: () => void;
  onPaste: () => void;
  onAddPlan: () => void;
  onAddRecipe: () => void;
  onDelete: () => void;
  onClose: () => void;
}) {
  return <Popup title="List actions" closeLabel="Close" onClose={onClose} actions={<Button onClick={onClose}>Cancel</Button>}>
    <Button disabled={checkedInList === 0} onClick={onMoveToCart}>Move checked items to the cart ({checkedInList})</Button>
    {checkedInList === 0 && <Message kind="status">Nothing new is checked.</Message>}
    <Button onClick={onRename}>Rename</Button>
    <Button onClick={onPaste}>Paste a list</Button>
    <Button onClick={onAddPlan}>Add a plan</Button>
    <Button onClick={onAddRecipe}>Add a recipe</Button>
    <ListTextActions list={listText} />
    <Button kind="danger" onClick={onDelete}>Delete list</Button>
  </Popup>;
}

// Adding a plan works from the device's copy of the plan's view, a fresh one
// while the server answers, and shows its items merged into the list at once.
// The server later gets exactly those items.
export function AddPlanSheet({ listId, offline, onClose }: { listId: ListId; offline: boolean; onClose: () => void }) {
  const client = useQueryClient();
  const addPlan = useMutation({ networkMode: "always", mutationFn: (planId: number) => addPlanToList(client, listId, planId, offline), onSuccess: onClose });
  return <Popup title="Add a plan" closeLabel="Close" onClose={onClose} actions={<Button onClick={onClose}>Cancel</Button>}>
    <PlanPicker savedOnly={offline} disabled={addPlan.isPending} onPick={planId => addPlan.mutate(planId)} />
    {addPlan.isError && <Message kind="error">{addPlan.error.message}</Message>}
  </Popup>;
}

// A rename carries only the name, as typed.
export function RenameListSheet({ name, onRename, onClose }: { name: string; onRename: (name: string) => void; onClose: () => void }) {
  const [draft, setDraft] = useState(name);
  const field = useRef<HTMLInputElement>(null);
  return <Popup title="Rename list" closeLabel="Close" onClose={onClose} initialFocus={field}
    onSubmit={() => { if (draft.trim()) onRename(draft); }}
    actions={<><Button type="submit" kind="main" disabled={!draft.trim()}>Save name</Button><Button onClick={onClose}>Cancel</Button></>}>
    <TextField ref={field} label="List name" value={draft} onChange={setDraft} />
  </Popup>;
}

export function DeleteListSheet({ name, onDelete, onClose }: { name: string; onDelete: () => void; onClose: () => void }) {
  return <DeletePopup title="Delete list?" closeLabel="Close" deleteLabel="Confirm delete" cancelLabel="Keep list" onClose={onClose} onDelete={onDelete}>
    <p>Delete “{name}” and all its items?</p>
  </DeletePopup>;
}

// The changes the server refused that show on the list rather than on a row,
// each with what was refused and the server's reason, until dismissed.
export function ListRefusals({ refusals, onDismiss }: { refusals: { key: string; what: string; reason: string }[]; onDismiss: (key: string) => void }) {
  if (refusals.length === 0) return null;
  return <List label="Changes not saved">{refusals.map(({ key, what, reason }) => <Row key={key}
    editor={<Message kind="error">{what} was not saved: {reason}</Message>}
    actions={<IconButton label={`Dismiss: ${what}`} icon={<CloseIcon />} onClick={() => onDismiss(key)} />} />)}</List>;
}
