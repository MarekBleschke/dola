import { Button, Checkbox, Dropdown, InlineDelete, List, ListSection, Message, NumberField, Popup, Row, TextField } from "@marekbleschke/ui";
import { useState } from "react";
import type { Dispatch, ReactNode, SetStateAction } from "react";
import { displayPLN, plnFormat, plnUnit } from "../amounts/amount";
import { isDay, monthLabel, monthOfDay, today } from "../calendar/calendar";
import { changing } from "../editing/drafts";
import { typingIn } from "../editing/typed-texts";
import type { SetAmount, SnapshotEntry, Transaction, TransactionEdit } from "./api";
import { asItIs, chosenOther, editDraft, editedIn, isTransfer, kindsFor, namesOf, newDraft, othersFor, problemsOf, transactionFrom, transactionTexts } from "./transactions";
import type { TransactionDraft } from "./transactions";

// How an item's balance of the month adds up. Transactions are added, edited and deleted only in
// an open month, on top of this popup, and one from Budżet is deleted only there.
export function BalancePopup({ entry, entries, month, isFinished, disabled, keptNew, keptEdits, messages, onDraft, onAdd, onConfirm, onEdit, onDelete, onClose }: {
  entry: SnapshotEntry;
  // Those of every item of the month, for the other item of a transfer.
  entries: SnapshotEntry[];
  month: string;
  isFinished: boolean;
  disabled: boolean;
  // A new transaction that Mera hasn't saved, such as one it refused, and edits of the listed ones
  // by their ID.
  keptNew?: TransactionDraft;
  keptEdits: Record<string, TransactionDraft | undefined>;
  // How the screen's saves are going: this popup stays open while a transaction is saved.
  messages: ReactNode;
  // What the form holds, to keep it until it is saved or, without isKept, to give it up.
  onDraft: (draft: TransactionDraft, isKept: boolean) => void;
  onAdd: (added: ReturnType<typeof transactionFrom>, id: string) => void;
  // Marks the balance as checked, as it is.
  onConfirm: (balance: SetAmount) => void;
  onEdit: (transaction: Transaction, edit: TransactionEdit) => void;
  onDelete: (id: string) => void;
  onClose: () => void;
}) {
  const { item, transactions, formerNote, amountGrosz } = entry;
  // Finishing a month asks about every kind but these two.
  const isToCheck = !isFinished && !entry.checked && amountGrosz !== null && item.kind !== "fund" && item.kind !== "asset";
  // What the form holds, while it is open.
  const [open, setOpen] = useState<TransactionDraft>();
  const close = (isKept: boolean) => {
    if (open) onDraft(open, isKept);
    setOpen(undefined);
  };
  const figures = [
    ["Na początku miesiąca", amountOrDash(entry.startGrosz)],
    [isFinished ? "Na koniec miesiąca" : "Teraz", amountOrDash(entry.amountGrosz)],
  ] as const;

  return (
    <Popup title={`Saldo: ${item.name}`} closeLabel="Zamknij" onClose={onClose} actions={<>
      {!isFinished && <Button kind="main" disabled={disabled} onClick={() => setOpen(keptNew ?? newDraft(entry, month, today()))}>Dodaj transakcję</Button>}
      {isToCheck && <Button disabled={disabled} onClick={() => onConfirm(asItIs(amountGrosz, month, today()))}>Saldo się zgadza</Button>}
      <Button onClick={onClose}>Zamknij</Button>
    </>}>
      <dl className="grid grid-cols-[1fr_auto] items-baseline gap-x-4 gap-y-1.5">
        {figures.map(([label, figure]) => (
          <div key={label} className="contents">
            <dt className="text-ui-label text-ui-muted">{label}</dt>
            <dd className="text-right font-semibold tabular-nums">{figure}</dd>
          </div>
        ))}
      </dl>
      {entry.checked && <p className="text-ui-small text-ui-muted">Sprawdzone w tym miesiącu.</p>}
      {transactions.length === 0 ? <Message kind="empty">Brak transakcji w tym miesiącu.</Message> : (
        <ListSection title="Transakcje w tym miesiącu">
          <List>
            {transactions.map((transaction) => {
              const { name, detail } = transactionTexts(transaction, item.kind, otherOf(transaction, entries));
              return (
                <Row key={`${transaction.contribution ? "budget" : "own"}/${transaction.id}`} name={name} detail={detail} value={displayPLN(transaction.amountGrosz)}
                  openLabel={`Edytuj: ${name}`} openDisabled={disabled}
                  onOpen={!isFinished ? () => setOpen(editDraft(transaction, keptEdits[transaction.id])) : undefined} />
              );
            })}
          </List>
        </ListSection>
      )}
      {formerNote && <p className="text-ui-small text-ui-muted">Notatka o saldzie sprzed transakcji: {formerNote}</p>}
      {messages}
      {open && (
        <TransactionPopup entry={entry} entries={entries} month={month} draft={open}
          onDraft={(next) => setOpen((current) => current && (typeof next === "function" ? next(current) : next))}
          onClose={() => close(false)}
          onSave={() => {
            close(true);
            if (open.opened) onEdit(open.opened, editedIn(open));
            else onAdd(transactionFrom(open, item.kind, chosenOther(open, entry, entries)?.item.id), open.id);
          }}
          onDelete={() => {
            close(false);
            onDelete(open.id);
          }} />
      )}
    </Popup>
  );
}

const otherOf = ({ pair }: Transaction, entries: SnapshotEntry[]) => entries.find(({ item }) => item.id === pair?.itemId)?.item;

const amountOrDash = (grosz: number | null) => grosz === null ? "–" : displayPLN(grosz);

// Records a transaction or sets the balance, or edits or deletes a listed transaction.
function TransactionPopup({ entry, entries, month, draft, onDraft, onSave, onDelete, onClose }: {
  entry: SnapshotEntry;
  entries: SnapshotEntry[];
  month: string;
  draft: TransactionDraft;
  onDraft: Dispatch<SetStateAction<TransactionDraft>>;
  onSave: () => void;
  onDelete: () => void;
  onClose: () => void;
}) {
  // Whether the user tried to save, after which the popup says what is wrong.
  const [checked, setChecked] = useState(false);
  const { item, amountGrosz } = entry;
  const { kind, amount, day, description, opened } = draft;
  const change = changing<TransactionDraft>(onDraft);
  const names = namesOf(item.kind);
  // Its amount is also Budżet's, where alone it can be removed.
  const isContribution = opened?.contribution !== undefined;
  const openedOther = opened && otherOf(opened, entries);
  // A set amount is stored as the difference, so what is edited later is that. A transfer stays one.
  const kinds = !opened ? kindsFor(entry, entries) : opened.isOpening || isContribution || isTransfer(opened, item.kind, openedOther) ? []
    : kindsFor(entry, []).filter((each) => each !== "set");
  const others = opened ? [] : othersFor(kind, entry, entries);
  const other = opened ? undefined : chosenOther(draft, entry, entries);
  const isOtherMissing = !opened && !other && (kind === "transfer" || (others.length > 0 && draft.isAlsoOnOther === true));
  const problems = problemsOf(draft, item.kind, month);
  const isUnchanged = opened !== undefined && Object.keys(editedIn(draft)).length === 0 && !problems.amount;
  const openedName = opened && transactionTexts(opened, item.kind, openedOther).name;
  const movesTo = !isContribution && isDay(day) && monthOfDay(day) !== month ? monthOfDay(day) : undefined;

  return (
    <Popup title={`${opened ? "Edytuj transakcję" : "Nowa transakcja"}: ${item.name}`} closeLabel="Zamknij" onClose={onClose}
      onSubmit={() => {
        setChecked(true);
        if (problems.amount || problems.day || isOtherMissing || isUnchanged) return;
        onSave();
      }}
      actions={<>
        <Button kind="main" type="submit" disabled={isUnchanged}>Zapisz</Button>
        <Button onClick={onClose}>Anuluj</Button>
        {opened && !isContribution && (
          <InlineDelete label="Usuń" question={opened.pair ? "Usunąć z obu pozycji?" : "Usunąć?"} confirmLabel={`Tak, usuń: ${openedName}`} cancelLabel={`Nie usuwaj: ${openedName}`} onDelete={onDelete} />
        )}
      </>}>
      {kinds.length > 1 && (
        <div role="group" aria-label="Rodzaj transakcji" className="flex flex-wrap gap-2">
          {kinds.map((each) => <Button key={each} isPressed={each === kind} onClick={() => change({ kind: each })}>{names[each]}</Button>)}
        </div>
      )}
      {kind === "transfer" && (
        <Dropdown label="Przelew na" value={other?.item.id ?? null} onChange={(value) => change({ otherId: value })} options={optionsOf(others)}
          placeholder="Wybierz pozycję" error={checked && isOtherMissing ? "Wybierz pozycję, na którą idzie przelew." : undefined}
          hint={item.kind === "liability" ? "Przelew z zobowiązania zwiększa dług. Spłatę zapisz przelewem z konta." : undefined} />
      )}
      {opened?.pair && <p className="text-ui-small text-ui-muted">Zmiany i usunięcie obejmą też pozycję: {openedOther?.name ?? "–"}.</p>}
      <NumberField label={opened?.isOpening ? "Saldo początkowe" : kind === "set" ? "Saldo" : "Kwota"} value={amount} onChange={(value) => change({ amount: value })}
        {...typingIn(draft, onDraft)("amount")} format={plnFormat} unit={plnUnit} error={checked ? problems.amount : undefined}
        hint={isContribution ? "Zmieni się też kwota wykonania w budżecie." : kind !== "set" ? undefined : amountGrosz === null ? "Będzie to saldo początkowe tej pozycji."
          : `Saldo na koniec miesiąca. Teraz: ${displayPLN(amountGrosz)}. Różnica zapisze się jako transakcja, a saldo zostanie oznaczone jako sprawdzone.`} />
      <TextField label="Dzień" type="date" value={day} onChange={(value) => change({ day: value })} error={checked ? problems.day : undefined}
        hint={movesTo && `Transakcja będzie w miesiącu: ${monthLabel(movesTo)}.`} />
      <TextField label="Opis (opcjonalnie)" value={description} maxLength={500} onChange={(value) => change({ description: value })} />
      {isContribution && <p className="text-ui-small text-ui-muted">Tę wpłatę można usunąć tylko w budżecie.</p>}
      {kind !== "transfer" && others.length > 0 && <>
        <Checkbox label="Także na koncie" checked={draft.isAlsoOnOther === true} onChange={(value) => change({ isAlsoOnOther: value })}
          hint="Ta sama kwota zapisze się też tam, gdzie skarbonka trzyma środki." />
        {draft.isAlsoOnOther && (
          <Dropdown label="Konto lub lokata" value={other?.item.id ?? null} onChange={(value) => change({ otherId: value })} options={optionsOf(others)}
            placeholder="Wybierz konto lub lokatę" error={checked && isOtherMissing ? "Wybierz konto lub lokatę." : undefined} />
        )}
      </>}
    </Popup>
  );
}

const optionsOf = (entries: SnapshotEntry[]) => entries.map(({ item }) => ({ value: item.id, label: item.name }));
