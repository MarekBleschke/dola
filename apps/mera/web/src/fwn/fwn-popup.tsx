import { Button, Dropdown, InlineDelete, NumberField, Popup, TextField } from "@marekbleschke/ui";
import type { TypedNumber } from "@marekbleschke/ui";
import { useState } from "react";
import type { Dispatch, SetStateAction } from "react";
import { invalidAmount, isAmount, plnFormat, plnUnit } from "../amounts/amount";
import type { FWNExpense, FWNKind, NewFWNExpense } from "./api";
import { typingIn } from "../editing/typed-texts";
import type { TypedTexts } from "../editing/typed-texts";

type SharedProps = {
  year: number;
  onClose: () => void;
};

const kinds: { value: FWNKind; label: string }[] = [
  { value: "recurring", label: "Cykliczny" },
  { value: "one-off", label: "Jednorazowy" },
];

// What the popup holds.
export type ExpenseDraft = { kind: FWNKind; name: string; amount: TypedNumber; typed: TypedTexts };

export const blankDraft: ExpenseDraft = { kind: "recurring", name: "", amount: null, typed: {} };

export const duplicateName = (year: number) => `Taki koszt już jest w ${year}.`;

// The draft is the screen's, so that it outlives the popup.
export function AddExpensePopup({ year, draft, onDraft, taken, onAdd, onClose }: SharedProps & {
  draft: ExpenseDraft;
  onDraft: Dispatch<SetStateAction<ExpenseDraft>>;
  // Whether another expense of the kind already has the name.
  taken: (kind: FWNKind, name: string) => boolean;
  onAdd: (expense: NewFWNExpense) => void;
}) {
  // Whether the user tried to add, after which the popup says what is missing.
  const [checked, setChecked] = useState(false);
  const name = draft.name.trim();
  const duplicate = name !== "" && taken(draft.kind, name);
  // A field reports its text and its number one after the other, so each builds on the latest draft.
  const change = (part: Partial<ExpenseDraft>) => onDraft((current) => ({ ...current, ...part }));
  const { amount } = draft;

  return (
    <Popup title={`Nowy koszt · ${year}`} closeLabel="Zamknij" onClose={onClose}
      onSubmit={() => {
        setChecked(true);
        if (name === "" || duplicate || !isAmount(amount)) return;
        onClose();
        onAdd({ kind: draft.kind, name, amountGrosz: amount });
      }}
      actions={<>
        <Button kind="main" type="submit" disabled={duplicate}>Dodaj</Button>
        <Button onClick={onClose}>Anuluj</Button>
      </>}>
      <Dropdown label="Rodzaj kosztu" value={draft.kind} options={kinds} onChange={(kind) => change({ kind })} />
      <TextField label="Nazwa" value={draft.name} maxLength={100} onChange={(value) => change({ name: value })}
        error={duplicate ? duplicateName(year) : checked && name === "" ? "Podaj nazwę kosztu." : undefined} />
      <NumberField label={draft.kind === "recurring" ? "Koszt roczny" : "Koszt"} value={amount} onChange={(value) => change({ amount: value })}
        {...typingIn(draft, onDraft)("amount")} format={plnFormat} unit={plnUnit}
        error={checked && !isAmount(amount) ? invalidAmount : undefined} />
    </Popup>
  );
}

// Renames the expense in this year's plan, and deletes it. Its kind is fixed once it is added.
export function EditExpensePopup({ year, expense, taken, onSave, onDelete, onClose }: SharedProps & {
  expense: FWNExpense;
  taken: (name: string) => boolean;
  onSave: (name: string) => void;
  onDelete: () => void;
}) {
  // The expense can be read again meanwhile: another device's name isn't the user's change.
  const [opened] = useState(expense);
  const [name, setName] = useState(opened.name);
  // Whether the user tried to save, after which the popup says what is missing.
  const [checked, setChecked] = useState(false);
  const trimmed = name.trim();
  const duplicate = trimmed !== "" && taken(trimmed);
  const isUnchanged = trimmed === opened.name;

  return (
    <Popup title={`Edytuj: ${expense.name}`} closeLabel="Zamknij" onClose={onClose}
      onSubmit={() => {
        setChecked(true);
        if (trimmed === "" || duplicate || isUnchanged) return;
        onClose();
        onSave(trimmed);
      }}
      actions={<>
        <Button kind="main" type="submit" disabled={duplicate || isUnchanged}>Zapisz</Button>
        <Button onClick={onClose}>Anuluj</Button>
        <InlineDelete label="Usuń" question="Usunąć?" confirmLabel={`Tak, usuń: ${expense.name}`} cancelLabel={`Nie usuwaj: ${expense.name}`}
          onDelete={() => {
            onClose();
            onDelete();
          }} />
      </>}>
      <TextField label="Nazwa" value={name} maxLength={100} onChange={setName} hint={`Zmiana nazwy dotyczy tylko roku ${year}.`}
        error={duplicate ? duplicateName(year) : checked && trimmed === "" ? "Podaj nazwę kosztu." : undefined} />
    </Popup>
  );
}
