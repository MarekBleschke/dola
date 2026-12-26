import { Button, ChipGroup, Dropdown, InlineDelete, NumberField, Popup, TextField } from "@marekbleschke/ui";
import type { TypedNumber } from "@marekbleschke/ui";
import { useState } from "react";
import type { Dispatch, SetStateAction } from "react";
import { negativeDebt, plnFormat, plnUnit, unreadableAmount } from "../amounts/amount";
import { changing } from "../editing/drafts";
import { typingIn } from "../editing/typed-texts";
import type { NewSnapshotItem, SkarbonkaTargetEdit, SnapshotEntry } from "./api";
import { editedTarget, isTargetWrong, targetDraft, targetDraftWith, TargetFields, targetFrom } from "./skarbonka-target";
import type { TargetDraft } from "./skarbonka-target";

type Item = SnapshotEntry["item"];
export type ItemKind = NewSnapshotItem["kind"];

export const itemKinds: Record<ItemKind, string> = {
  account: "Konto",
  deposit: "Lokata",
  fund: "Skarbonka",
  cash: "Gotówka",
  asset: "Majątek trwały",
  investment: "Inwestycje lub konto emerytalne",
  liability: "Zobowiązanie",
};

type SharedProps = {
  // The accounts and deposits a skarbonka can be kept in.
  holdings: { id: string; name: string }[];
  onClose: () => void;
};

const missingName = "Podaj nazwę pozycji.";

// What the popup holds. Only a skarbonka is kept in accounts and deposits, and saved for something.
export type ItemDraft = { name: string; kind: ItemKind; balance: TypedNumber; holdingIds: string[] } & TargetDraft;

export const blankDraft: ItemDraft = { name: "", kind: "account", balance: 0, holdingIds: [], ...targetDraft({}) };

// The draft is the screen's, so that it outlives the popup.
export function AddItemPopup({ draft, onDraft, holdings, onAdd, onClose }: SharedProps & {
  draft: ItemDraft;
  onDraft: Dispatch<SetStateAction<ItemDraft>>;
  onAdd: (item: Omit<NewSnapshotItem, "activeFrom" | "accountId">) => void;
}) {
  // Whether the user tried to add, after which the popup says what is missing.
  const [checked, setChecked] = useState(false);
  const { kind } = draft;
  const name = draft.name.trim();
  // One chosen before it was refused may be gone by now.
  const holdingIds = draft.holdingIds.filter((id) => holdings.some((holding) => holding.id === id));
  const isFund = kind === "fund";
  const change = changing<ItemDraft>(onDraft);
  // A blank one is zero.
  const balanceGrosz = draft.balance === null ? 0 : draft.balance;
  const balanceError = balanceGrosz === undefined ? unreadableAmount : kind === "liability" && balanceGrosz < 0 ? negativeDebt : undefined;

  return (
    <Popup title="Nowa pozycja zestawienia" closeLabel="Zamknij" onClose={onClose}
      onSubmit={() => {
        setChecked(true);
        if (name === "" || balanceGrosz === undefined || balanceError || (isFund && (holdingIds.length === 0 || isTargetWrong(draft)))) return;
        onClose();
        onAdd({ name, kind, balanceGrosz, ...isFund && { holdingIds, ...targetFrom(draft) } });
      }}
      actions={<>
        <Button kind="main" type="submit">Dodaj</Button>
        <Button onClick={onClose}>Anuluj</Button>
      </>}>
      <TextField label={kind === "account" ? "Nazwa konta" : "Nazwa pozycji"} value={draft.name} maxLength={100}
        onChange={(value) => change({ name: value })} hint={kind === "account" ? "Na przykład: LipaBank · konto oszczędnościowe" : undefined}
        error={checked && name === "" ? missingName : undefined} />
      <Dropdown label="Rodzaj pozycji" value={kind} onChange={(value) => change({ kind: value })}
        options={(Object.keys(itemKinds) as ItemKind[]).map((value) => ({ value, label: itemKinds[value] }))} />
      <NumberField label="Saldo początkowe" value={draft.balance} onChange={(balance) => change({ balance })} {...typingIn(draft, onDraft)("balance")}
        format={plnFormat} unit={plnUnit} hint="Od pierwszego dnia tego miesiąca." error={checked ? balanceError : undefined} />
      {isFund && <>
        <Holdings holdings={holdings} values={holdingIds} isMissing={checked && holdingIds.length === 0} onChange={(values) => change({ holdingIds: values })} />
        <TargetFields draft={draft} onDraft={onDraft} checked={checked} />
      </>}
    </Popup>
  );
}

// What the popup of an item holds, with the item as the popup opened with it: it can be read again
// meanwhile, and what another device changed isn't the user's change.
export type ItemEditDraft = { opened: Item; name: string; holdingIds: string[] } & TargetDraft;

// What the user changed in an item.
export type ItemEdit = { name?: string; holdingIds?: string[]; target?: SkarbonkaTargetEdit };

function editedIn(draft: ItemEditDraft): ItemEdit {
  const { opened, holdingIds } = draft;
  const name = draft.name.trim();
  const saved = opened.holdingIds ?? [];
  if (opened.kind !== "fund") return name === opened.name ? {} : { name };
  const target = editedTarget(draft, opened);
  return {
    ...name !== opened.name && { name },
    ...(holdingIds.length !== saved.length || holdingIds.some((id) => !saved.includes(id))) && { holdingIds },
    ...Object.keys(target).length > 0 && { target },
  };
}

// kept is an edit that Mera hasn't saved: what the user changed in it stays, over what Mera holds now.
function editDraft(item: Item, kept?: ItemEditDraft): ItemEditDraft {
  const { name = item.name, holdingIds = item.holdingIds ?? [], target } = kept ? editedIn(kept) : {};
  return { opened: item, name, holdingIds, ...targetDraftWith(item, target ?? {}) };
}

// Edits the name and, for a skarbonka, its accounts and deposits and what it is saved for, and
// deletes the item. Only what changed is handed over.
export function EditItemPopup({ item, kept, holdings, onSave, onDelete, onClose }: SharedProps & {
  item: Item;
  // An edit that Mera hasn't saved, such as one it refused.
  kept?: ItemEditDraft;
  // draft is what to keep until the edit is saved.
  onSave: (edit: ItemEdit, draft: ItemEditDraft) => void;
  onDelete: () => void;
}) {
  const [draft, setDraft] = useState(() => editDraft(item, kept));
  const change = changing<ItemEditDraft>(setDraft);
  // Whether the user tried to save, after which the popup says what is missing.
  const [checked, setChecked] = useState(false);
  const isFund = item.kind === "fund";
  const isUnnamed = draft.name.trim() === "";
  const edit = editedIn(draft);
  // One that is kept apart from the accounts can stay so.
  const isHoldingMissing = edit.holdingIds?.length === 0;
  const isUnchanged = Object.keys(edit).length === 0;

  return (
    <Popup title={`Edytuj: ${item.name}`} closeLabel="Zamknij" onClose={onClose}
      onSubmit={() => {
        setChecked(true);
        if (isUnnamed || isHoldingMissing || (isFund && isTargetWrong(draft)) || isUnchanged) return;
        onSave(edit, draft);
      }}
      actions={<>
        <Button kind="main" type="submit" disabled={isUnchanged}>Zapisz</Button>
        <Button onClick={onClose}>Anuluj</Button>
        <InlineDelete label="Usuń" question="Usunąć od tego miesiąca?" confirmLabel={`Tak, usuń: ${item.name}`} cancelLabel={`Nie usuwaj: ${item.name}`}
          onDelete={() => {
            onClose();
            onDelete();
          }} />
      </>}>
      <TextField label="Nazwa pozycji" value={draft.name} maxLength={100} onChange={(name) => change({ name })}
        hint="Zmiana nazwy dotyczy wszystkich miesięcy." error={checked && isUnnamed ? missingName : undefined} />
      {isFund && <>
        <Holdings holdings={holdings} values={draft.holdingIds} isMissing={checked && isHoldingMissing}
          onChange={(holdingIds) => change({ holdingIds })} hint="Zmiana kont i lokat obowiązuje od tego miesiąca." />
        <TargetFields draft={draft} onDraft={setDraft} checked={checked} />
      </>}
    </Popup>
  );
}

// The accounts and deposits a skarbonka is kept in.
function Holdings({ holdings, values, isMissing, hint, onChange }: Pick<SharedProps, "holdings"> & {
  values: string[];
  isMissing: boolean;
  hint?: string;
  onChange: (values: string[]) => void;
}) {
  return (
    <ChipGroup label="Gdzie są środki?" values={values} onChange={onChange} options={holdings.map(({ id, name }) => ({ value: id, label: name }))}
      hint={holdings.length === 0 ? "Dodaj konto lub lokatę, aby przypisać skarbonkę." : hint}
      error={isMissing ? "Wybierz co najmniej jedno konto lub lokatę." : undefined} />
  );
}
