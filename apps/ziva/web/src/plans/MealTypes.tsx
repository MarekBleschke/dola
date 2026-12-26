import { Button, DeletePopup, Dropdown, IconButton, Message, PlusIcon, Popup, SortableList, SortableRow, TextField, TrashIcon } from "@marekbleschke/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { problemMessage } from "../api/client";
import { addMealType, deleteMealType, fetchMealTypes, mealTypesKey, renameMealType, reorderMealTypes, type MealType } from "./mealTypeData";
import { sortTexts } from "./sortTexts";
import { planDocumentsKey, planViewsKey } from "./planData";
import { useReloadHold } from "../useReloadHold";
import { useOfflineStatus } from "../offline/offline";
import { ZivaPage } from "../ZivaPage";

function MealTypeSheet({ type, list, onClose }: { type: MealType | null; list: MealType[]; onClose: () => void }) {
  const [deleting, setDeleting] = useState(false);
  const [chosen, setChosen] = useState<number | null>(null);
  const field = useRef<HTMLInputElement>(null);
  const others = list.filter(other => other.id !== type?.id);
  const last = others.length === 0;
  const [name, setName] = useState(type?.name ?? "");
  const { offline } = useOfflineStatus();
  const client = useQueryClient();
  const save = useMutation({ networkMode: "always", mutationFn: () => type ? renameMealType(type.id, name.trim()) : addMealType(name.trim()), onSuccess: async () => {
    await client.invalidateQueries({ queryKey: mealTypesKey });
    onClose();
  } });
  const remove = useMutation({ networkMode: "always", mutationFn: () => {
    if (!type) throw new Error("Choose a meal type to delete.");
    return deleteMealType(type.id, type.mealCount ? chosen ?? undefined : undefined);
  }, onSuccess: async () => {
    client.removeQueries({ queryKey: planDocumentsKey });
    client.removeQueries({ queryKey: planViewsKey });
    onClose();
  }, onSettled: () => client.invalidateQueries({ queryKey: mealTypesKey }) });
  const pending = save.isPending || remove.isPending;
  useReloadHold(name !== (type?.name ?? "") || chosen !== null || pending);
  if (deleting && type) return <DeletePopup title="Edit meal type" closeLabel="Close" deleteLabel="Delete meal type" cancelLabel="Cancel"
    onClose={onClose} onDelete={() => remove.mutate()} disabled={offline || pending || last || (type.mealCount > 0 && !others.some(other => other.id === chosen))}>
    <p>Delete “{type.name}”? This cannot be undone.</p>
    {type.mealCount > 0 && <Dropdown label={`Move its ${type.mealCount} ${type.mealCount === 1 ? "meal" : "meals"} to`}
      placeholder="Choose a type" value={others.some(other => other.id === chosen) ? chosen : null} onChange={setChosen} disabled={offline || pending}
      options={others.map(other => ({ value: other.id, label: other.name }))} />}
    {last && <p className="text-ui-small text-ui-muted">This is the last meal type, so it can't be deleted. Add another one first.</p>}
    {offline && <p className="text-ui-small text-ui-muted">Editing needs the server.</p>}
    {remove.isError && <Message kind="error">{problemMessage(remove.error, "Couldn't delete the meal type.")}</Message>}
  </DeletePopup>;

  return <Popup title={type ? "Edit meal type" : "New meal type"} closeLabel="Close" onClose={onClose} initialFocus={field}
    onSubmit={() => { if (!offline && !pending && name.trim()) save.mutate(); }}
    actions={<>
      <Button type="submit" kind="main" disabled={offline || pending || !name.trim()}>{type ? "Save meal type" : "Add meal type"}</Button>
      <Button onClick={onClose}>Cancel</Button>
      {type && <IconButton label={`Delete ${type.name}`} icon={<TrashIcon />} kind="danger" disabled={offline || pending || last} onClick={() => setDeleting(true)} />}
    </>}>
    <TextField label="Meal type name" ref={field} value={name} onChange={setName} />
    {offline && <p className="text-ui-small text-ui-muted">Editing needs the server.</p>}
    {save.isError && <Message kind="error">{problemMessage(save.error, "Couldn't save the meal type.")}</Message>}
    {type && last && <p className="text-ui-small text-ui-muted">This is the last meal type, so it can't be deleted. Add another one first.</p>}
  </Popup>;
}

export function MealTypes() {
  const client = useQueryClient();
  const reorder = useMutation({ networkMode: "always", mutationFn: reorderMealTypes,
    onMutate: async list => {
      await client.cancelQueries({ queryKey: mealTypesKey });
      const previous = client.getQueryData<MealType[]>(mealTypesKey);
      client.setQueryData(mealTypesKey, list);
      return { previous };
    },
    onError: (_error, _list, context) => client.setQueryData(mealTypesKey, context?.previous),
    onSettled: () => client.invalidateQueries({ queryKey: mealTypesKey }),
  });
  const types = useQuery({ queryKey: mealTypesKey, queryFn: fetchMealTypes });
  const { offline } = useOfflineStatus();
  const [editing, setEditing] = useState<MealType | null | undefined>(undefined);
  const byId = new Map(types.data?.map(type => [type.id, type]));
  return <ZivaPage title="Meal types"
    actions={<IconButton kind="main" label="New meal type" icon={<PlusIcon />} disabled={offline} onClick={() => setEditing(null)} />}>
    {offline && <p className="text-ui-small text-ui-muted">Editing needs the server.</p>}
    {types.isPending && <Message kind="status">Loading meal types…</Message>}
    {types.isError && <Message kind="error">Couldn't load the meal types.</Message>}
    <SortableList label="Meal types" ids={types.data?.map(type => type.id) ?? []} disabled={offline || reorder.isPending}
      texts={sortTexts("meal type", id => byId.get(id)?.name ?? "Meal type")}
      onReorder={ids => { if (!offline && !reorder.isPending) reorder.mutate(ids.flatMap(id => byId.get(id) ?? [])); }}>
      {types.data?.map(type => <SortableRow key={type.id} id={type.id} name={type.name} gripLabel={`Move ${type.name}`}
        value={`${type.mealCount} ${type.mealCount === 1 ? "meal" : "meals"}`} openLabel={`Edit ${type.name}`}
        openDisabled={offline || reorder.isPending} onOpen={() => setEditing(type)} />)}
    </SortableList>
    {reorder.isError && <Message kind="error">{problemMessage(reorder.error, "Couldn't save the new order.")}</Message>}
    {editing !== undefined && <MealTypeSheet type={types.data?.find(type => type.id === editing?.id) ?? editing} list={types.data ?? []} onClose={() => setEditing(undefined)} />}
  </ZivaPage>;
}
