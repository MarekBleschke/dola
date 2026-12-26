import { useGroceryDeviceState } from "./groceryDeviceState";
import { Button, CartIcon, CloseIcon, IconButton, List, ListSection, Message, MoreIcon, PlusIcon, Popup, Row, SelectIcon, SortableList, Tabs, TextField, type SortableTexts } from "@marekbleschke/ui";
import { buildCartRows, buildGroceryView, customOrderItems, type GroceryItem, type GroceryViewMode, type GroceryViewRow } from "./groceryViews";
import { listIdOf, type ItemFields, type ListId } from "./waitingChanges";
import { useGroceryChecks } from "./WaitingChangeSync";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { Navigate, useNavigate, useParams } from "react-router";
import { PlanPicker } from "../plans/PlanPicker";
import { useReloadHold } from "../useReloadHold";
import { GroceryRow, type GroceryField } from "./GroceryRow";
import { SelectableGroceryRow } from "./SelectableGroceryRow";
import { moveBlockIfChanged } from "./customOrder";
import { dropPlace, type BlockPlace } from "../ui/dropPlace";
import { useItemSelection } from "./itemSelection";
import { formatRecentTime, useOfflineStatus, waitingLabel } from "../offline/offline";
import { checkWaitingItem, editWaitingItem, removeWaitingItem, storeWaitingAdd, storeWaitingAdds, storeWaitingDelete, storeWaitingList, useSavedAs, storeWaitingMove, storeWaitingRename, undoWaitingRemoval, useWaitingChangesOf, withdrawWaitingChange } from "./groceryOffline";
import { shownGroceryList } from "./shownGroceryList";
import { isWaitingItem } from "./waitingItems";
import { newListFromPlan } from "./planListAdds";
import { PasteList } from "./PasteList";
import { AddPlanSheet, DeleteListSheet, ListActionsSheet, ListRefusals, RenameListSheet } from "./GroceryListSheets";
import { AddRecipeSheet } from "./RecipeToList";
import { askAgainIn } from "../offline/reachability";
import { readGroceryList, readGroceryLists, useGroceryLists, groceryListKey, groceryListsKey, type GroceryItemEdit, type GroceryList, type GroceryRead } from "./groceryLists";
import { offlineCopyText, useOfflineCopy } from "../offline/offlineCopy";
import { ZivaPage } from "../ZivaPage";

export function Groceries() {
  const navigate = useNavigate();
  const client = useQueryClient();
  const [creating, setCreating] = useState<"kind" | "plan" | null>(null);
  const { offline } = useOfflineStatus();
  const offlineCopy = useOfflineCopy();
  const lists = useGroceryLists();
  // A list is created on the device, online or not (ADR 0006): it opens at once
  // under its list key and its creation is sent like any other change. One
  // from a plan holds the plan as a waiting plan add, from the plan's view.
  const create = useMutation({ networkMode: "always", mutationFn: (planId: number) => newListFromPlan(client, planId, offline), onSuccess: (key) => navigate(`/groceries/${key}`) });
  function createEmpty() {
    navigate(`/groceries/${storeWaitingList()}`);
  }
  return <ZivaPage title="Groceries"
    actions={<IconButton kind="main" label="New list" icon={<PlusIcon />} onClick={() => { create.reset(); setCreating("kind"); }} />}>
    {offlineCopy && <p className="text-ui-small text-ui-muted">{offlineCopyText[offlineCopy]}</p>}
    {lists.isPending && <Message kind="status">Loading grocery lists…</Message>}
    {lists.isError && <Message kind="error">Couldn't load grocery lists.</Message>}
    {lists.data?.length === 0 && <Message kind="empty">No grocery lists yet.</Message>}
    {!!lists.data?.length && <section aria-label="Saved grocery lists"><List>{lists.data.map((list) => <Row key={list.id} name={list.name} openLabel={list.name}
      link={{ href: `/groceries/${list.id}`, onNavigate: navigate }}
      detail={`${list.notSavedYet ? "Not saved yet" : `Started ${new Date(list.createdAt).toLocaleDateString()}`} · ${list.itemsToBuy} of ${list.itemCount} to buy`}
      value={<progress aria-label={`${list.name} shopping progress`} max={Math.max(1, list.itemCount)} value={list.itemCount - list.itemsToBuy} className="h-1.5 w-16 accent-ui-main sm:w-24" />} />)}</List></section>}
    {creating && <Popup title={creating === "kind" ? "New list" : "From which plan?"} closeLabel="Close" onClose={() => setCreating(null)}
      actions={<Button onClick={() => setCreating(null)}>Cancel</Button>}>
      {creating === "kind" ? <>
        <Button kind="main" disabled={create.isPending} onClick={createEmpty}>Empty list</Button>
        <Button disabled={create.isPending} onClick={() => setCreating("plan")}>From a plan</Button>
      </> : <>
        <div><Button disabled={create.isPending} onClick={() => setCreating("kind")}>Back</Button></div>
        <PlanPicker disabled={create.isPending} savedOnly={offline} onPick={planId => create.mutate(planId)} />
      </>}
      {create.isError && <Message kind="error">{create.error.message}</Message>}
    </Popup>}
  </ZivaPage>;
}

// This list's sync state: its changes still waiting and, counted apart, those
// the server refused. Only a list with neither is all saved.
function syncLabel({ waiting, refused }: { waiting: number; refused: number }) {
  if (waiting === 0 && refused === 0) return "Everything is saved";
  return [waiting > 0 && waitingLabel(waiting), refused > 0 && `${refused} ${refused === 1 ? "change" : "changes"} not saved`].filter(Boolean).join(" · ");
}

// A grocery list's page, under the server's id or, for a list created on the
// device, under its list key. Replay confirms the creation before handing off
// the page and its waiting changes to the server's id. Summaries can resolve
// old keyed addresses once there is no waiting creation.
export function SavedGroceries() {
  const id = listIdOf(useParams().id ?? "");
  const creating = useWaitingChangesOf(id)[0]?.kind === "create";
  const savedAs = useSavedAs(id);
  const lists = useQuery({ queryKey: groceryListsKey, queryFn: () => readGroceryLists(), enabled: typeof id === "string" && !creating && savedAs === undefined, networkMode: "always" });
  const serverId = savedAs ?? lists.data?.data?.find((list) => list.key === id)?.id;
  if (!creating && serverId !== undefined) return <Navigate replace to={`/groceries/${serverId}`} />;
  return <GroceryListPage key={id} id={id} />;
}

function GroceryListPage({ id }: { id: ListId }) {
  const navigate = useNavigate();
  const client = useQueryClient();
  const { offline } = useOfflineStatus();
  const [sheet, setSheet] = useState<"actions" | "rename" | "delete" | "paste" | "plan" | "recipe" | null>(null);
  const actionsOpener = useRef<HTMLButtonElement>(null);
  function closeSheet() {
    const opener = actionsOpener.current;
    const closingFocus = document.activeElement;
    actionsOpener.current = null;
    setSheet(null);
    // An action can replace the popup that contained it. Return to the original opener.
    if (opener) requestAnimationFrame(() => {
      if (opener.isConnected && (document.activeElement === document.body || document.activeElement === closingFocus || document.activeElement === opener)) {
        opener.focus({ preventScroll: true });
      }
    });
  }
  const [pasteText, setPasteText] = useState("");
  const [quickAdd, setQuickAdd] = useState("");
  useReloadHold(quickAdd.trim() !== "");
  const [editing, setEditing] = useState<{ key: string; field: GroceryField }>();
  const [openRow, setOpenRow] = useState<string>();
  const { viewMode, setViewMode, moved, saveMoved } = useGroceryDeviceState(id);
  const [selecting, setSelecting] = useState(false);
  // Leaving the list ends select mode, even when this page stays mounted for the next list.
  const [selectingOn, setSelectingOn] = useState(id);
  if (selectingOn !== id) {
    setSelectingOn(id);
    setSelecting(false);
  }
  function changeView(mode: GroceryViewMode) {
    setEditing(undefined); setOpenRow(undefined); setViewMode(mode);
    if (mode !== viewMode) setSelecting(false);
  }
  // The last removal, for Undo: its key and the item as it was shown.
  const [removal, setRemoval] = useState<{ key: string; item: GroceryItem }>();
  async function savedItems(saved: GroceryList) {
    client.setQueryData<GroceryRead<GroceryList>>(groceryListKey(id), { data: saved, source: "server", savedAt: new Date().toISOString() });
    await client.invalidateQueries({ queryKey: groceryListsKey });
  }
  // Quick add works offline: the add waits on the device, shown at once as an
  // item like any other (see waitingItems.ts), and is sent with the other
  // waiting changes (at once while the server answers).
  const changes = useWaitingChangesOf(id);
  function addQuickly() {
    if (!quickAdd.trim()) return;
    storeWaitingAdd(id, quickAdd);
    setQuickAdd("");
  }
  // Removing works offline: the removal waits on the device and the item goes at
  // once. Undo withdraws a removal that still waits, or else undoes it on the server.
  // A waiting item whose add has not been sent is forgotten instead, so the
  // server never gets it.
  function removeItem(item: GroceryItem) {
    const key = removeWaitingItem(id, item.id);
    if (key) setRemoval({ key, item });
  }
  function undoRemoval() {
    if (!removal) return;
    undoWaitingRemoval(id, removal.key, removal.item);
    setRemoval(undefined);
  }
  const [cartOpen, setCartOpen] = useState(false);

  // A list created on the device has no server copy until its creation is sent.
  const notSavedYet = changes[0]?.kind === "create";
  const list = useQuery({ queryKey: groceryListKey(id), queryFn: () => readGroceryList(id), enabled: !notSavedYet, retry: false, networkMode: "always", refetchOnReconnect: "always", refetchInterval: askAgainIn, refetchIntervalInBackground: true });
  const savedOnDevice = list.data?.savedAt;
  const check = useGroceryChecks(id);
  // The list as the device shows it: the server's list with the waiting changes applied.
  const shown = list.data || notSavedYet ? shownGroceryList(list.data?.data, changes) : undefined;

  const allItems = shown?.items ?? [];
  const checkedItems = allItems.filter(item => item.checked);
  const shownInCart = (item: (typeof allItems)[number]) => item.checked && moved.has(item.id);
  const groups = buildGroceryView(allItems, viewMode).map((group) => ({
    ...group, rows: group.rows.filter(({ item }) => !shownInCart(item)),
  }));
  const cartRows = buildCartRows(allItems, shownInCart);
  const selection = useItemSelection(allItems.filter(item => !item.checked).map(item => item.id));
  // Select mode exists only in the Custom view.
  function startSelecting() {
    changeView("custom");
    selection.clear();
    setSelecting(true);
    closeSheet();
  }
  // A move is a waiting change, shown at once and sent like any other, online or
  // not: the moved items in their shown order and where they go.
  function moveSelection(place: BlockPlace<number>) {
    const order = customOrderItems(allItems).map(item => item.id);
    if (!moveBlockIfChanged(order, selection.selected, place)) return;
    storeWaitingMove(id, order.filter(itemID => selection.selected.has(itemID)), place);
  }
  function reorderRows(shownIds: number[], { held, over }: { held: number; over: number }) {
    if (selecting) {
      // The selected block lands after the visible row above its drop spot.
      return moveSelection(dropPlace(shownIds, selection.selected, held, over));
    }
    // A single row moves in the whole custom order, including hidden cart rows.
    const order = customOrderItems(allItems).map(item => item.id);
    storeWaitingMove(id, [held], dropPlace(order, [held], held, over));
  }
  const moving = (ids: number[]) => ids.length === 1 ? allItems.find(item => item.id === ids[0])?.name : `${ids.length} items`;
  const sortTexts: SortableTexts<number> = {
    instructions: "Press Space to lift. Use the arrow keys to move, Space to drop, or Escape to cancel.",
    lifted: (ids) => `Lifted ${moving(ids)}.`,
    over: (ids, place, count) => `${moving(ids)}: place ${place} of ${count}.`,
    dropped: (ids, place, count) => `Dropped ${moving(ids)} at place ${place} of ${count}.`,
    cancelled: (ids) => `${moving(ids)} stays where it was.`,
  };
  const checkedInList = checkedItems.filter(item => !moved.has(item.id)).length;
  function moveCheckedToCart() {
    saveMoved(checkedItems.map(item => item.id));
    setCartOpen(false);
    closeSheet();
  }
  function row(entry: GroceryViewRow, sortable = false) {
    const { item, key, provenance, amountLabel } = entry;
    if (selecting) return <SelectableGroceryRow key={key} item={item} provenance={provenance} amountLabel={amountLabel} sortable={sortable} selected={selection.selected.has(item.id)} onToggle={() => selection.toggle(item.id)} />;
    return <GroceryRow key={key} item={item} provenance={provenance} amountLabel={amountLabel} sortable={sortable} reorderDisabled={!!editing} disabled={check.isPending} onCheck={(checked) => {
      if (!checked && moved.has(item.id)) saveMoved([...moved].filter(movedID => movedID !== item.id));
      // A waiting item is checked inside the add that brings it in.
      if (isWaitingItem(item.id)) checkWaitingItem(id, item.id, checked);
      else check.mutate({ itemID: item.id, checked });
    }}
      notSaved={shown?.notSaved.has(item.id)} typed={shown?.typed.has(item.id)} refusals={shown?.refusals.filter(refusal => refusal.itemId === item.id)} onDismiss={dismiss}
      editing={editing?.key === key ? editing.field : undefined}
      onEdit={(field) => { setOpenRow(undefined); setEditing(current => field ? { key, field } : current?.key === key ? undefined : current); }}
      open={openRow === key} onOpenChange={(open) => { setEditing(undefined); setOpenRow(open ? key : undefined); }}
      onSave={async (change) => editItem(item, change, shown?.typed.has(item.id) ?? false)} onRemove={() => removeItem(item)} />;
  }
  // Dismissing a refused change forgets it, and the list shows the server's
  // value again. A list whose creation was refused is forgotten with it.
  function dismiss(key: string) {
    const creationRefused = changes[0]?.kind === "create" && changes[0].key === key;
    withdrawWaitingChange(id, key);
    if (creationRefused) navigate("/groceries");
  }
  // An edit waits on the device like any other change, holding only the fields
  // that changed, and is sent with the rest (at once while the server answers).
  // An item shown as typed is edited as its text.
  function editItem(item: GroceryItem, change: GroceryItemEdit, typed: boolean) {
    if (typed) return void (change.name !== item.name && editWaitingItem(id, item.id, { text: change.name }));
    const fields: ItemFields = {};
    if (change.name !== item.name) fields.name = change.name;
    if (change.amount !== item.amount) fields.amount = change.amount ?? null;
    if ((change.unit ?? "") !== (item.unit ?? "")) fields.unit = change.unit ?? "";
    if (Object.keys(fields).length > 0) editWaitingItem(id, item.id, fields);
  }
  // Renaming and deleting work offline: they wait on the device and show at once
  // (the rename as typed, the deleted list gone), and are sent in order with the
  // list's other waiting changes.
  function rename(name: string) {
    storeWaitingRename(id, name);
    closeSheet();
  }
  function remove() {
    storeWaitingDelete(id);
    navigate("/groceries");
  }
  return <ZivaPage title={shown && !shown.deleted ? shown.name : "Groceries"}
    actions={shown && !shown.deleted ? <IconButton label="List actions" icon={<MoreIcon />} onClick={(event) => { actionsOpener.current = event.currentTarget; setSheet("actions"); }} /> : undefined}>
    {list.isPending && !notSavedYet && <Message kind="status">Loading grocery list…</Message>}
    {list.isError && <Message kind="error">{list.error.message}</Message>}
    {shown?.deleted && <Message kind="error">This grocery list was deleted.</Message>}
    {shown && !shown.deleted && <>
      <div className="grid gap-1 text-ui-small text-ui-muted"><p className="text-ui-body font-semibold text-ui-content">{shown?.toBuy} of {shown?.itemCount} to buy</p>
      <p role="status" aria-label="Sync status">{syncLabel(shown)}</p>
      <ListRefusals refusals={shown.listRefusals} onDismiss={dismiss} />
      {shown.notSavedYet && <p>Not saved yet</p>}
      {savedOnDevice && <p>Saved on this device <time dateTime={savedOnDevice}>{formatRecentTime(savedOnDevice)}</time></p>}
      </div>
      {/* Quick add, moving checked items to the cart and select stay pinned to the top while a long list scrolls; in select mode the row holds the selection controls. */}
      <div className="sticky top-0 z-30 -mx-4 flex items-center gap-1 border-b border-ui-line bg-ui-surface/95 px-4 py-2 backdrop-blur">
        {selecting ? <div role="toolbar" aria-label="Selection" className="flex flex-1 items-center gap-1">
          <span className="flex-1 text-ui-small font-semibold">{selection.selected.size} selected</span>
          {(["top", "bottom"] as const).map(place => <Button key={place} disabled={selection.selected.size === 0} onClick={() => moveSelection(place)}>{place === "top" ? "Top" : "Bottom"}</Button>)}
          <Button kind="main" onClick={() => setSelecting(false)}>Done</Button>
        </div> : <>
          <form className="grid min-w-0 flex-1 grid-cols-[minmax(0,1fr)_auto] gap-1" onSubmit={(event) => { event.preventDefault(); addQuickly(); }}>
            <TextField label="Quick add" hideLabel placeholder="500ml milk" value={quickAdd} onChange={setQuickAdd}
              onPaste={(event) => { const pasted = event.clipboardData.getData("text/plain"); if (/[\r\n]/.test(pasted.trim())) { event.preventDefault(); setPasteText(pasted); setSheet("paste"); } }} />
            <Button type="submit" kind="main" disabled={!quickAdd.trim()}>Add</Button>
          </form>
          <div className="relative">
            <IconButton label={`Move ${checkedInList} checked to the cart`} disabled={checkedInList === 0} onClick={moveCheckedToCart} icon={<CartIcon />} />
            {checkedInList > 0 && <span aria-hidden="true" className="pointer-events-none absolute -top-1 -right-1 min-w-4 rounded-full bg-ui-main px-1 text-center text-ui-small font-semibold text-ui-on-main">{checkedInList}</span>}
          </div>
          <IconButton label="Select items" onClick={startSelecting} icon={<SelectIcon />} />
        </>}
      </div>
      {removal && <div role="status" className="fixed inset-x-3 bottom-20 z-50 mx-auto flex max-w-lg items-center gap-2 rounded-xl border border-ui-line bg-ui-panel p-2 pl-4 text-ui-content shadow-lg lg:max-w-[46rem]">
        <span className="flex-1">Item removed</span><Button onClick={undoRemoval}>Undo</Button><IconButton label="Dismiss undo" icon={<CloseIcon />} onClick={() => setRemoval(undefined)} />
      </div>}
      {shown.itemCount === 0 && <Message kind="empty">Your list is empty.</Message>}
      {check.isError && <Message kind="error">{check.error.message}</Message>}
      <Tabs label="Grocery view" value={viewMode} onChange={changeView}
        tabs={([["az", "A–Z"], ["recipe", "By recipe"], ["custom", "Custom"]] as const).map(([mode, label]) => ({
          id: mode, label, content: mode === viewMode && <div className="grid gap-3">{groups.map(({ title, rows }) => {
            if (!rows.length) return null;
            if (mode === "custom") {
              const ids = rows.map(({ item }) => item.id);
              const reorder = (_: number[], __: number[], drop: { held: number; over: number }) => reorderRows(ids, drop);
              return <SortableList key="custom" label="Grocery items" ids={ids} allowDropOnDisabledRows isolate={false} group={selecting ? [...selection.selected] : undefined}
                onReorder={reorder} onUnchangedDrop={selecting ? reorder : undefined} texts={sortTexts}>
                {rows.map(entry => row(entry, true))}
              </SortableList>;
            }
            const list = <List key={mode} label={title ? `${title} grocery items` : "Grocery items"}>{rows.map(entry => row(entry))}</List>;
            return title ? <ListSection key={title} title={title}>{list}</ListSection> : list;
          })}</div>,
        }))} />
      {cartRows.length > 0 && <ListSection title={`In the cart (${cartRows.length})`} disclosure={{ open: cartOpen, onToggle: () => setCartOpen(!cartOpen) }}>
        <List label="In the cart">{cartRows.map(entry => row({ ...entry, key: `cart:${entry.key}` }))}</List>
      </ListSection>}
      {allItems.length > 0 && checkedItems.length === allItems.length && <Button onClick={() => setSheet("delete")}>Done, delete list</Button>}
      {sheet === "actions" && <ListActionsSheet checkedInList={checkedInList} listText={{ name: shown.name, items: allItems.filter(item => !shown.refusedAdds.has(item.id)), mode: viewMode }}
        onMoveToCart={moveCheckedToCart} onRename={() => setSheet("rename")} onPaste={() => { setPasteText(""); setSheet("paste"); }}
        onAddPlan={() => setSheet("plan")} onAddRecipe={() => setSheet("recipe")} onDelete={() => setSheet("delete")} onClose={closeSheet} />}
      {sheet === "plan" && <AddPlanSheet listId={id} offline={offline} onClose={closeSheet} />}
      {sheet === "recipe" && <AddRecipeSheet listId={id} offline={offline} onClose={closeSheet} />}
      {sheet === "paste" && <PasteList listId={id} initialText={pasteText} offline={offline || notSavedYet} onAdded={savedItems} addOffline={lines => storeWaitingAdds(id, lines)} onClose={closeSheet} />}
      {sheet === "rename" && <RenameListSheet name={shown.name} onRename={rename} onClose={closeSheet} />}
      {sheet === "delete" && <DeleteListSheet name={shown.name} onDelete={remove} onClose={closeSheet} />}
    </>}
  </ZivaPage>;
}
