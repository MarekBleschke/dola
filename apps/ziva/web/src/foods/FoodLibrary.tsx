import { useState } from "react";
import { IconButton, Message, PlusIcon } from "@marekbleschke/ui";
import type { Food } from "./foodForm";
import { FoodSearch } from "./FoodSearch";
import { FoodSheet } from "./FoodSheet";
import { useOfflineStatus } from "../offline/offline";
import { ZivaPage } from "../ZivaPage";

// The Food library: the user's own Foods only, to look through, edit, create by hand
// and delete. Its search and scanning leave the Catalog out.
export function FoodLibrary() {
  const { offline } = useOfflineStatus();
  const [editing, setEditing] = useState<Food | null>();
  return <ZivaPage title="Foods"
    actions={<IconButton kind="main" label="New food" icon={<PlusIcon />} disabled={offline} onClick={() => setEditing(null)} />}>
    {offline && <Message kind="status">Editing foods needs the server.</Message>}
    <FoodSearch onPick={setEditing} />
    {editing !== undefined && <FoodSheet key={editing?.id ?? "new"} food={editing ?? undefined} onClose={() => setEditing(undefined)} />}
  </ZivaPage>;
}
