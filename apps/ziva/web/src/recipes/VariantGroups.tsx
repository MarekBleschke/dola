import { Button, Dropdown, List, Message, PlusIcon, Popup, Row, TextField } from "@marekbleschke/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Fragment, useState, type ReactNode } from "react";
import { useNavigate } from "react-router";
import { recipePath } from "./recipeBookData";
import { recipesKey, type RecipeSummary } from "./recipeList";
import { refreshLibrary } from "./refreshLibrary";
import { useReloadHold } from "../useReloadHold";
import { useRequestKey } from "../useRequestKey";
import {
  createVariantGroup,
  duplicateAsVariant,
  fetchVariantGroups,
  macroParts,
  macroRanges,
  variantCountLabel,
  variantGroupsKey,
  type MacroRanges,
  type VariantGroup,
} from "./variantGroupData";
import { useOfflineStatus } from "../offline/offline";
import { GroupIcon } from "../ui/icons";

export function useVariantGroups() {
  return useQuery({ queryKey: variantGroupsKey, queryFn: fetchVariantGroups });
}

// A recipe's kcal, protein, fat and carbs per serving, as the library and the
// pickers list it, alike for a recipe alone and a variant in a group.
export function variantMacros(recipe: { macros?: RecipeSummary["macros"] }) {
  return <MacroLine ranges={macroRanges([recipe])} />;
}

// The macro line, wrapping only between its parts.
export function MacroLine({ ranges }: { ranges: MacroRanges | undefined }) {
  return macroParts(ranges).map((part, index) => <Fragment key={part}>{index > 0 && " · "}<span className="whitespace-nowrap">{part}</span></Fragment>);
}

// The mark that tells a group from a recipe in a list.
export function GroupMark() {
  return <span aria-hidden="true" className="inline-flex shrink-0 rounded-lg bg-variant-surface p-1.5 text-variant"><GroupIcon /></span>;
}

// A group in a list of recipes, as a library row gives it.
export type ShownGroup = { group: VariantGroup; variants: RecipeSummary[]; macros: MacroRanges | undefined };

// A group's row: collapsed, its name, variant count and macro ranges, that
// opens to its variants. What can be done with it depends on where it is shown:
// actions are on the row itself, variantActions on each variant, and children
// under the variants. emptyHint says how a group with no variants gets some,
// and bookId is the book a variant opened from here leads back to.
export function GroupRow({ group, variants, macros, bookId, emptyHint, actions, variantActions, children }: ShownGroup & {
  bookId?: number;
  emptyHint: string;
  actions?: ReactNode;
  variantActions: (recipe: RecipeSummary) => ReactNode;
  children?: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const navigate = useNavigate();
  return <Row before={<GroupMark />} name={group.name}
    onOpen={() => setOpen(!open)} isExpanded={open}
    detail={<>{variantCountLabel(variants.length)} · <MacroLine ranges={macros} /></>}
    actions={actions}
    notes={open && <>
      {variants.length > 0
        ? <List label={`Variants of ${group.name}`}>
          {variants.map((recipe) => <Row key={recipe.id} name={recipe.name} detail={variantMacros(recipe)}
            link={{ href: recipePath(recipe.id, bookId), onNavigate: navigate }}
            actions={variantActions(recipe)} />)}
        </List>
        : <Message kind="empty">No recipes in this group yet. {emptyHint}</Message>}
      {children}
    </>} />;
}

export function NewVariantGroup() {
  const [creating, setCreating] = useState(false);
  const { offline } = useOfflineStatus();
  return <>
    <Button kind="text" label="New variant group" disabled={offline} onClick={() => setCreating(true)} icon={<PlusIcon size="small" />}>
      <span className="whitespace-nowrap">Variant group</span>
    </Button>
    {creating && <GroupNameSheet title="New variant group" action="Create group" onSave={createVariantGroup} onClose={() => setCreating(false)} />}
  </>;
}

// Names a group, new or renamed. A name refused by the server stays in the
// sheet with the reason.
export function GroupNameSheet({ title, name = "", action, onSave, onClose }: { title: string; name?: string; action: string; onSave: (name: string) => Promise<unknown>; onClose: () => void }) {
  const queryClient = useQueryClient();
  const [typed, setTyped] = useState(name);
  const { offline } = useOfflineStatus();
  const save = useMutation({
    mutationFn: () => onSave(typed.trim()),
    onSuccess: async () => {
      // A group's name shows on its recipes too.
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: variantGroupsKey }),
        queryClient.invalidateQueries({ queryKey: recipesKey }),
        queryClient.invalidateQueries({ queryKey: ["recipe"] }),
      ]);
      onClose();
    },
  });
  useReloadHold(typed !== name || save.isPending);
  const disabled = offline || save.isPending;
  return <Popup title={title} closeLabel="Close" onClose={onClose}
    onSubmit={() => { if (!disabled && typed.trim()) save.mutate(); }}
    actions={<><Button type="submit" kind="main" disabled={disabled || !typed.trim()}>{action}</Button><Button onClick={onClose}>Cancel</Button></>}>
    <TextField label="Group name" value={typed} onChange={setTyped} disabled={disabled} />
    {offline && <Message kind="status">Editing needs the server.</Message>}
    {save.isError && <Message kind="error">{save.error.message}</Message>}
  </Popup>;
}

// The recipe's variant group, as a choice among every group or none.
export function VariantGroupField({ value, problem, disabled, onChange }: { value: number | null; problem?: string; disabled?: boolean; onChange: (id: number | null) => void }) {
  const groups = useVariantGroups();
  const known = groups.data ?? [];
  const options = [
    { value: "", label: "None" },
    ...known.map((group) => ({ value: String(group.id), label: group.name })),
  ];
  if (value !== null && !known.some((group) => group.id === value)) {
    options.push({ value: String(value), label: groups.isPending ? "Loading…" : "A group that is gone" });
  }
  return <Dropdown label="Variant group" value={value === null ? "" : String(value)} options={options} disabled={disabled}
    onChange={(picked) => onChange(picked === "" ? null : Number(picked))} error={problem}
    hint="Variants are versions of the same dish. Another group moves the recipe there. Choose None to make it stand alone." />;
}

// "Duplicate as variant" on a recipe in a group: asks for the copy's name,
// then opens the copy at pathTo.
export function DuplicateAsVariant({ recipeId, recipeName, pathTo }: { recipeId: number; recipeName: string; pathTo: (copyId: number) => string }) {
  const [open, setOpen] = useState(false);
  const { offline } = useOfflineStatus();
  return <>
    <Button disabled={offline} onClick={() => setOpen(true)}>Duplicate as variant</Button>
    {open && <DuplicateSheet recipeId={recipeId} recipeName={recipeName} pathTo={pathTo} onClose={() => setOpen(false)} />}
  </>;
}

function DuplicateSheet({ recipeId, recipeName, pathTo, onClose }: { recipeId: number; recipeName: string; pathTo: (copyId: number) => string; onClose: () => void }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [name, setName] = useState(recipeName);
  const { offline } = useOfflineStatus();
  const sendOnce = useRequestKey();
  const save = useMutation({
    mutationFn: () => duplicateAsVariant(recipeId, name.trim(), sendOnce),
    onSuccess: async (copy) => {
      await refreshLibrary(queryClient);
      onClose();
      void navigate(pathTo(copy.id));
    },
  });
  useReloadHold(name !== recipeName || save.isPending);
  const disabled = offline || save.isPending;
  return <Popup title="Duplicate as variant" closeLabel="Close" onClose={onClose}
    onSubmit={() => { if (!disabled) save.mutate(); }}
    actions={<><Button type="submit" kind="main" disabled={disabled}>Duplicate</Button><Button onClick={onClose}>Cancel</Button></>}>
    <TextField label="Recipe name" value={name} onChange={setName} disabled={disabled} />
    <p className="text-ui-small text-ui-muted">The copy keeps the ingredients, servings, description, tags and macros, and joins the same variant group.</p>
    {offline && <Message kind="status">Editing needs the server.</Message>}
    {save.isError && <Message kind="error">{save.error.message}</Message>}
  </Popup>;
}
