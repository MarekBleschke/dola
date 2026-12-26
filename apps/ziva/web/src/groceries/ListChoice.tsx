import { Button, List, Message, Row } from "@marekbleschke/ui";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { readGroceryLists, groceryListsKey } from "./groceryLists";
import { useGroceryOffline } from "./groceryOffline";
import { shownGroceryLists } from "./shownGroceryList";
import type { ListId } from "./waitingChanges";

// Sheet content for choosing the grocery list to add to: a new one, or an
// existing one, lists created on the device and not saved yet included.
export function ListChoice({ disabled, onNew, onExisting, onBack, onClose }: { disabled: boolean; onNew: () => void; onExisting: (id: ListId) => void; onBack: () => void; onClose: () => void }) {
  const [existing, setExisting] = useState(false);
  const { changes } = useGroceryOffline();
  const lists = useQuery({ queryKey: groceryListsKey, queryFn: () => readGroceryLists(), enabled: existing, networkMode: "always", select: (read) => shownGroceryLists(read.data ?? [], changes) });
  return <div className="shared-ui grid gap-3 text-ui-body text-ui-content">
    {existing ? <>
      <div><Button disabled={disabled} onClick={() => { onBack(); setExisting(false); }}>Back</Button></div>
      {lists.isPending && <Message kind="status">Loading grocery lists…</Message>}
      {lists.isError && <Message kind="error" actions={<Button kind="text" onClick={() => void lists.refetch()}>Try again</Button>}>Couldn't load grocery lists.</Message>}
      {lists.isSuccess && !lists.data?.length && <Message kind="empty">No grocery lists yet. Go back to create a new list.</Message>}
      {lists.data && lists.data.length > 0 && <List label="Grocery lists">
        {lists.data.map((list) => <Row key={list.id} name={list.name} openDisabled={disabled} onOpen={() => onExisting(list.id)} />)}
      </List>}
      <div><Button onClick={onClose}>Cancel</Button></div>
    </> : <div className="grid grid-cols-[auto_minmax(0,max-content)_auto] justify-start gap-2">
      <Button disabled={disabled} onClick={onNew}>New list</Button>
      <Button disabled={disabled} onClick={() => setExisting(true)}>Add to existing list</Button>
      <Button onClick={onClose}>Cancel</Button>
    </div>}
  </div>;
}
