import { Button, Dropdown, InlineDelete, Message, NumberField, Popup, TextField } from "@marekbleschke/ui";
import type { TypedNumber } from "@marekbleschke/ui";
import { useState } from "react";
import type { Dispatch, SetStateAction } from "react";
import { displayPLN, plnFormat, plnUnit, unreadableAmount } from "../amounts/amount";
import type { BudgetEntry, BudgetRule, NewBudgetEntry } from "./api";
import type { SnapshotEntry } from "../snapshot/api";
import { weeklyCalculation } from "./cadence";
import { weekdays } from "../calendar/weekdays";
import type { Weekday } from "../calendar/weekdays";
import { typingIn } from "../editing/typed-texts";
import type { TypedTexts } from "../editing/typed-texts";

type EntryType = BudgetEntry["type"];
type Kind = BudgetRule["kind"];
type Cadence = "monthly" | "weekly";
type Destination = Pick<SnapshotEntry["item"], "id" | "name" | "kind">;
// The balances an amount can go to: undefined while they are read, null when that failed.
export type Destinations = Destination[] | null | undefined;

const types: { value: EntryType; label: string }[] = [
  { value: "income", label: "Wpływ" },
  { value: "expense", label: "Wydatek" },
  { value: "contribution", label: "Wpłata na saldo" },
];

const kinds: { value: Kind; label: string }[] = [
  { value: "fixed", label: "Stała" },
  { value: "variable", label: "Zmienna" },
];

const cadences: { value: Cadence; label: string }[] = [
  { value: "monthly", label: "Miesięcznie" },
  { value: "weekly", label: "Co tydzień" },
];

// What the popup holds. A monthly amount is no weekly rate, nor the reverse, so each has its
// own field and text.
export type EntryDraft = {
  name: string; type: EntryType; kind: Kind; cadence: Cadence; payday: Weekday; monthly: TypedNumber; weekly: TypedNumber; typed: TypedTexts;
  // The balance of a contribution, or null while none is chosen. It stays chosen while the type changes.
  destinationId: string | null;
};

export const blankDraft: EntryDraft = {
  name: "", type: "expense", kind: "fixed", cadence: "monthly", payday: "monday", monthly: null, weekly: null, typed: {}, destinationId: null,
};

const missingName = "Podaj nazwę pozycji.";

// Where the draft's amounts go: null for an income or an expense, and undefined while a
// contribution has no balance.
const chosenDestination = ({ type, destinationId }: EntryDraft) => type === "contribution" ? destinationId ?? undefined : null;

// What the draft says about the plan, or undefined while a fixed entry's amount is missing or wrong.
function ruleFrom({ kind, cadence, payday, ...amounts }: EntryDraft): BudgetRule | undefined {
  if (kind !== "fixed") return { kind, defaultAmountGrosz: null };
  const amount = amounts[cadence];
  if (typeof amount !== "number") return undefined;
  return { kind, defaultAmountGrosz: amount, ...cadence === "weekly" && { cadence, payday } };
}

const isSameRule = (rule: BudgetRule, entry: BudgetEntry) => rule.kind === entry.kind
  && rule.defaultAmountGrosz === entry.defaultAmountGrosz && (rule.payday ?? null) === (entry.payday ?? null);

// The balance that the entry's amount of this month goes to.
const destinationOf = (entry: BudgetEntry) => entry.destination?.id ?? null;

// The draft is the screen's, so that it outlives the popup.
export function AddEntryPopup({ draft, onDraft, destinations, onRetryDestinations, onAdd, onClose }: {
  draft: EntryDraft;
  onDraft: Dispatch<SetStateAction<EntryDraft>>;
  destinations: Destinations;
  onRetryDestinations: () => void;
  onAdd: (entry: NewBudgetEntry) => void;
  onClose: () => void;
}) {
  // Whether the user tried to add, after which the popup says what is missing.
  const [checked, setChecked] = useState(false);
  // A refused entry's balance, which Salda may no longer have.
  const [openedDestination] = useState(draft.destinationId);
  const name = draft.name.trim();
  const change = (part: Partial<EntryDraft>) => onDraft((current) => ({ ...current, ...part }));

  return (
    <Popup title="Nowa pozycja budżetowa" closeLabel="Zamknij" onClose={onClose}
      onSubmit={() => {
        setChecked(true);
        const rule = ruleFrom(draft);
        const destinationId = chosenDestination(draft);
        if (name === "" || !rule || destinationId === undefined) return;
        onClose();
        onAdd({ name, direction: draft.type === "income" ? "income" : "expense", ...rule, ...destinationId !== null && { destinationId } });
      }}
      actions={<>
        <Button kind="main" type="submit">Dodaj</Button>
        <Button onClick={onClose}>Anuluj</Button>
      </>}>
      <TextField label="Nazwa pozycji" value={draft.name} maxLength={100} onChange={(value) => change({ name: value })}
        error={checked && name === "" ? missingName : undefined} />
      <Dropdown label="Typ" value={draft.type} options={types} onChange={(type) => change({ type })} />
      {draft.type === "contribution" && (
        <DestinationField value={draft.destinationId} saved={openedDestination} destinations={destinations} onRetry={onRetryDestinations}
          onChange={(destinationId) => change({ destinationId })} hint={fromThisMonth} checked={checked} />
      )}
      <RuleFields draft={draft} onDraft={onDraft} checked={checked} canRepeatWeekly />
    </Popup>
  );
}

// What changed in an entry. null brings back the default plan, or takes the balance away,
// which makes a contribution an expense.
export type EntryChange = { name?: string; rule?: BudgetRule; plannedAmountGrosz?: number | null; destinationId?: string | null };

// Whether the entry already is what the change makes it.
export function hasChange(entry: BudgetEntry, { name, rule, plannedAmountGrosz, destinationId }: EntryChange) {
  return (name === undefined || name === entry.name) && (!rule || isSameRule(rule, entry))
    && (plannedAmountGrosz === undefined || plannedAmountGrosz === entry.plannedOverrideGrosz)
    && (destinationId === undefined || destinationId === destinationOf(entry));
}

// Whether something the change is about is neither what the change makes it nor what it was in
// the entry the user changed, so that another change came in between.
export function isChangedMeanwhile(entry: BudgetEntry, { name, rule, plannedAmountGrosz, destinationId }: EntryChange, opened: BudgetEntry) {
  const isOther = (made: EntryChange, before: EntryChange) => !hasChange(entry, made) && !hasChange(entry, before);
  return isOther({ name }, { name: opened.name }) || isOther({ rule }, { rule: opened })
    || isOther({ plannedAmountGrosz }, { plannedAmountGrosz: opened.plannedOverrideGrosz })
    || isOther({ destinationId }, { destinationId: destinationOf(opened) });
}

// Edits the name, which applies in every month, and the type, plan and balance, each from the month
// its hint says. Only what changed is handed over. Deletes the entry too.
export function EditEntryPopup({ entry, destinations, onRetryDestinations, onSave, onDelete, onClose }: {
  entry: BudgetEntry;
  destinations: Destinations;
  onRetryDestinations: () => void;
  // opened is the entry as the popup opened with it.
  onSave: (change: EntryChange, opened: BudgetEntry) => void;
  onDelete: () => void;
  onClose: () => void;
}) {
  const historical = entry.historical === true;
  const isIncome = entry.direction === "income";
  // The entry can be read again meanwhile. Compared with that one, a field nobody touched would
  // look changed, and saving it would undo another device's change.
  const [opened] = useState(entry);
  const savedDestination = destinationOf(opened);
  const [draft, setDraft] = useState<EntryDraft & { override: TypedNumber }>(() => ({
    ...blankDraft, name: entry.name, type: entry.type, kind: entry.kind,
    cadence: entry.cadence === "weekly" ? "weekly" : "monthly", payday: entry.payday ?? blankDraft.payday,
    [entry.cadence === "weekly" ? "weekly" : "monthly"]: entry.defaultAmountGrosz, override: entry.plannedOverrideGrosz, destinationId: savedDestination,
  }));
  // Whether the user tried to save, after which the popup says what is missing.
  const [checked, setChecked] = useState(false);

  const name = draft.name.trim();
  const rule = ruleFrom(draft);
  // Only a fixed or an imported plan can differ in one month. One that just became fixed has no other yet.
  const isOverridable = historical || (opened.kind === "fixed" && draft.kind === "fixed");
  // Undefined is a contribution whose balance is still missing.
  const destinationId = chosenDestination(draft);
  const change: EntryChange = {
    ...name !== opened.name && { name },
    ...rule && !isSameRule(rule, opened) && { rule },
    ...isOverridable && draft.override !== opened.plannedOverrideGrosz && { plannedAmountGrosz: draft.override },
    ...destinationId !== undefined && destinationId !== savedDestination && { destinationId },
  };
  const isUnchanged = rule !== undefined && destinationId !== undefined && Object.keys(change).length === 0;
  const monthlyDefault = entry.monthlyDefaultGrosz ?? entry.defaultAmountGrosz;
  const calculation = rule && isSameRule(rule, opened) ? weeklyCalculation(opened) : undefined;

  return (
    <Popup title={`Edytuj: ${entry.name}`} closeLabel="Zamknij" onClose={onClose}
      onSubmit={() => {
        setChecked(true);
        if (name === "" || !rule || destinationId === undefined || (isOverridable && draft.override === undefined) || isUnchanged) return;
        onClose();
        onSave(change, opened);
      }}
      actions={<>
        <Button kind="main" type="submit" disabled={isUnchanged}>Zapisz</Button>
        <Button onClick={onClose}>Anuluj</Button>
        {!historical && (
          <InlineDelete label="Usuń" question="Usunąć od tego miesiąca?" confirmLabel={`Tak, usuń: ${entry.name}`} cancelLabel={`Nie usuwaj: ${entry.name}`}
            onDelete={() => {
              onClose();
              onDelete();
            }} />
        )}
      </>}>
      <TextField label="Nazwa pozycji" value={draft.name} maxLength={100} onChange={(value) => setDraft((current) => ({ ...current, name: value }))}
        hint="Zmiana nazwy dotyczy wszystkich miesięcy." error={checked && name === "" ? missingName : undefined} />
      <Dropdown label="Typ" value={draft.type} disabled={isIncome} options={types.filter(({ value }) => (value === "income") === isIncome)}
        onChange={(type) => setDraft((current) => ({ ...current, type }))}
        hint={isIncome ? "Typu wpływu nie można zmienić."
          : historical ? "Typ zmienia się tylko w tym miesiącu."
          : entry.recordedAmountGrosz !== null ? "Typ obowiązuje od tego miesiąca, także dla zapisanej kwoty." : "Typ obowiązuje od tego miesiąca."} />
      {draft.type === "contribution" && (
        <DestinationField value={draft.destinationId} saved={savedDestination} destinations={destinations} onRetry={onRetryDestinations}
          onChange={(id) => setDraft((current) => ({ ...current, destinationId: id }))} checked={checked}
          hint={historical ? "Saldo obowiązuje w tym miesiącu."
            : entry.recordedAmountGrosz !== null ? "Saldo obowiązuje od tego miesiąca, także dla zapisanej wpłaty." : fromThisMonth} />
      )}
      <RuleFields draft={draft} onDraft={setDraft} checked={checked}
        // Imported history keeps the workbook's monthly rows.
        canRepeatWeekly={!historical}
        kindHint={historical ? "Rodzaj kwoty zmienia się tylko w tym miesiącu."
          : draft.kind === "fixed" ? "Rodzaj kwoty, powtarzanie i kwota domyślna obowiązują od tego miesiąca." : "Rodzaj kwoty obowiązuje od tego miesiąca."}
        amountHint={calculation && `W tym miesiącu: ${calculation}`} />
      {isOverridable && (
        <NumberField label="Plan tylko w tym miesiącu" value={draft.override} onChange={(override) => setDraft((current) => ({ ...current, override }))}
          {...typingIn(draft, setDraft)("override")} format={plnFormat} unit={plnUnit}
          hint={monthlyDefault === null ? "Puste pole usuwa kwotę planu." : `Puste pole przywraca kwotę domyślną: ${displayPLN(monthlyDefault)}.`}
          error={checked && draft.override === undefined ? unreadableAmount : undefined} />
      )}
    </Popup>
  );
}

const fromThisMonth = "Saldo obowiązuje od tego miesiąca.";

// The balance a contribution goes to, which it can't do without. saved is the one the popup opened with.
function DestinationField({ value, saved, destinations, onRetry, onChange, hint, checked }: {
  value: string | null;
  saved: string | null;
  destinations: Destinations;
  onRetry: () => void;
  onChange: (id: string) => void;
  hint: string;
  checked: boolean;
}) {
  if (destinations === null) {
    return <Message kind="error" actions={<Button onClick={onRetry}>Ponownie odczytaj listę sald</Button>}>Nie udało się odczytać listy sald.</Message>;
  }
  if (destinations === undefined) return <Message kind="status">Odczytywanie listy sald…</Message>;
  const options = destinationOptions(destinations, saved);
  if (options.length === 0) return <Message kind="error">Nie ma jeszcze salda, na które można wpłacać. Dodaj je najpierw w Saldach.</Message>;
  return (
    <Dropdown label="Saldo" value={value} options={options} placeholder="Wybierz saldo" onChange={onChange} hint={hint}
      error={checked && value === null ? "Wybierz saldo, na które trafia wpłata." : undefined} />
  );
}

// Accounts and deposits only back skarbonki, so they aren't offered. One that is already linked
// stays listed, even when Salda no longer has it this month.
function destinationOptions(destinations: Destination[], saved: string | null) {
  const offered = destinations.filter(({ id, kind }) => id === saved || (kind !== "account" && kind !== "deposit"))
    .map(({ id, name }) => ({ value: id, label: name }));
  const isGone = saved !== null && !offered.some(({ value }) => value === saved);
  return [...offered, ...isGone ? [{ value: saved, label: "Saldo nieaktywne w tym miesiącu" }] : []];
}

// How an entry is planned: whether its amount is fixed and, if so, how often it recurs and the amount.
function RuleFields<Draft extends EntryDraft>({ draft, onDraft, checked, canRepeatWeekly, kindHint, amountHint }: {
  draft: Draft;
  onDraft: Dispatch<SetStateAction<Draft>>;
  checked: boolean;
  canRepeatWeekly: boolean;
  kindHint?: string;
  amountHint?: string;
}) {
  // A field reports its text and its number one after the other, so each builds on the latest draft.
  const change = (part: Partial<EntryDraft>) => onDraft((current) => ({ ...current, ...part }));
  const { kind, cadence } = draft;
  return (
    <>
      <Dropdown label="Kwota" value={kind} options={kinds} onChange={(value) => change({ kind: value })} hint={kindHint} />
      {kind === "fixed" && <>
        {canRepeatWeekly && <Dropdown label="Powtarzanie" value={cadence} options={cadences} onChange={(value) => change({ cadence: value })} />}
        {cadence === "weekly" && <Dropdown label="Dzień tygodnia" value={draft.payday} options={weekdays} onChange={(payday) => change({ payday })} />}
        <NumberField key={cadence} label={cadence === "weekly" ? "Kwota tygodniowa" : "Domyślna kwota"} value={draft[cadence]}
          onChange={(value) => change({ [cadence]: value })} {...typingIn(draft, onDraft)(cadence)} format={plnFormat} unit={plnUnit}
          hint={amountHint} error={checked && typeof draft[cadence] !== "number" ? unreadableAmount : undefined} />
      </>}
    </>
  );
}
