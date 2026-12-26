import {
  FillIcon, IconButton, List, ListSection, Message, PlusIcon, Row, SortableList, SortableRow, StatusPill, SummaryCard, WalletIcon,
} from "@marekbleschke/ui";
import type { RowProps } from "@marekbleschke/ui";
import { useState } from "react";
import type { ReactNode } from "react";
import { displayPLN, groupedPLN, plnUnit, unreadableRowAmount } from "../amounts/amount";
import { AmountMessages, AmountValue } from "../amounts/amount-value";
import {
  addBudgetEntry, changeBudgetRule, confirmSuggestions, orderBudgetEntries, overridePlannedAmount, readBudget, recordBudgetAmount,
  renameBudgetEntry, retireBudgetEntry, saveContributionDestination,
} from "./api";
import type { Budget, BudgetEntry, NewBudgetEntry } from "./api";
import { SaveRejected } from "../saves/api";
import { useSnapshot } from "../snapshot/snapshot-read";
import { AddEntryPopup, blankDraft, EditEntryPopup, hasChange, isChangedMeanwhile } from "./budget-popup";
import type { Destinations, EntryChange } from "./budget-popup";
import { budgetSections, budgetSummary, planFill } from "./budget-sections";
import { weeklyRateText } from "./cadence";
import { monthLabel } from "../calendar/calendar";
import { monthAddress } from "../navigation/address";
import type { MonthContentProps } from "../month/month-screen";
import { reorderRows } from "../editing/named-rows";
import { ReadContent } from "../reads/read-content";
import { useRead } from "../reads/reads";
import type { Read } from "../reads/reads";
import { useSaveReports } from "../saves/report-saves";
import { SaveMessages } from "../saves/save-messages";
import { useSaves } from "../saves/saves";
import type { Saves } from "../saves/saves";
import { sortableTexts } from "../editing/sortable-texts";
import { planFillTitle, SuggestionsPopup } from "./suggestions-popup";
import type { Suggestions } from "./suggestions-popup";

type Props = MonthContentProps & {
  // Opens a link to another screen.
  onOpen: (address: string) => void;
};

// Budżet: a month's planned and recorded income and expenses, and what is left of them.
export function BudgetScreen(props: Props) {
  const { month } = props;
  const read = useRead(`budget/${month}`, (signal) => readBudget(month, signal));
  return (
    <ReadContent read={read} loading="Wczytywanie budżetu…" failure="Nie udało się odczytać budżetu.">
      {(budget) => <Entries {...props} budget={budget} read={read} />}
    </ReadContent>
  );
}

function Entries({ month, isFinished, budget, read, onOpen, ...reports }: Props & { budget: Budget; read: Read<Budget> }) {
  const saves = useSaves(read, { isSideBySide: true });
  const { busy, blocked } = saves;
  const [adding, setAdding] = useState(false);
  const [edited, setEdited] = useState<string>();
  // Kept after the popup closes, until Mera has saved it: a refused entry can be corrected.
  const [newEntry, setNewEntry] = useState(blankDraft);
  // The same for the suggestions being reviewed.
  const [suggestions, setSuggestions] = useState<Suggestions>();
  const [reviewing, setReviewing] = useState(false);
  const [notice, setNotice] = useState("");
  const [destinations, retryDestinations] = useDestinations(month, isFinished);

  useSaveReports(saves, reports);

  const entries = reorderRows(budget.entries, saves.order);
  const summary = budgetSummary(budget);
  const editedEntry = entries.find(({ id }) => id === edited);
  // An amount on its way to Mera needs no suggestion.
  const shown = entries.map((entry) => ({ ...entry, recordedAmountGrosz: saves.amount(entry.id, entry.recordedAmountGrosz) }));

  function review(amounts: { entryId: string; amountGrosz: number }[]) {
    if (amounts.length === 0) return setNotice("Brak pustych pozycji z kwotą planowaną.");
    setNotice("");
    setReviewing(true);
    setSuggestions((before) => ({
      rows: amounts.map(({ entryId, amountGrosz }) => ({
        id: entryId, name: entries.find(({ id }) => id === entryId)?.name ?? "", offeredGrosz: amountGrosz,
        // What the user changed stays when Mera didn't save it. The rest may be newer by now.
        choice: before?.rows.find(({ id }) => id === entryId)?.choice ?? {},
      })),
    }));
  }

  const partsOf = (entry: BudgetEntry) => {
    const { plannedAmountGrosz: planned } = entry;
    return {
      // The opłaty entry has nothing to edit: its name goes to what its amount comes from.
      name: entry.name, link: entry.fromBills ? { href: monthAddress("oplaty", month), onNavigate: onOpen, disabled: busy } : undefined,
      detail: detailOf(entry),
      detailMark: entry.destination && { icon: <WalletIcon size="small" />, text: entry.destination.name },
      // Only where the recorded amount differs from it.
      secondValue: planned !== null && planned !== saves.amount(entry.id, entry.recordedAmountGrosz) && `plan ${groupedPLN(planned)} ${plnUnit}`,
    };
  };

  return (
    <>
      <div>
        <SummaryCard label={`Budżet · ${monthLabel(month)} · pozostaje`} figure={displayPLN(summary.remainingGrosz)}
          kind={summary.remainingGrosz < 0 ? "danger" : "plain"}
          status={<span aria-live="polite" className="flex min-w-0">
            <StatusPill kind={summary.status.complete ? "ok" : "danger"}>{summary.status.text}</StatusPill>
          </span>}
          actions={!isFinished && <>
            {/* A wrong text in a row would stay over the amount saved for it. */}
            <IconButton label={planFillTitle} icon={<FillIcon />} disabled={blocked || saves.hasWrong} onClick={() => review(planFill(shown))} />
            <IconButton kind="main" label="Nowa pozycja" icon={<PlusIcon />} disabled={blocked} onClick={() => {
              setNotice("");
              setAdding(true);
            }} />
          </>} />
        <Message kind="status">{notice}</Message>
      </div>
      {entries.length === 0 && <Message kind="empty">Brak pozycji w tym miesiącu.</Message>}
      {budgetSections(entries).map(({ heading, entries: list, plannedGrosz, recordedGrosz }) => (
        <ListSection key={heading} title={heading} notes={`plan ${displayPLN(plannedGrosz)}`} total={displayPLN(recordedGrosz)}>
          {isFinished ? (
            <List>
              {list.map((entry) => (
                <Row key={entry.id} {...partsOf(entry)} value={entry.recordedAmountGrosz === null ? null : `${groupedPLN(entry.recordedAmountGrosz)} ${plnUnit}`} />
              ))}
            </List>
          ) : (
            <SortableList ids={list.map(({ id }) => id)} disabled={blocked} texts={sortableTexts(list)}
              onReorder={(ids) => saves.save({
                write: (saveId) => orderBudgetEntries(ids, saveId), order: ids,
                conflict: "Nie można zmienić kolejności. Odśwież stronę i sprawdź aktualne pozycje.",
              })}>
              {list.map((entry) => (
                <OpenRow key={entry.id} {...partsOf(entry)} month={month} entry={entry} saves={saves}
                  onOpen={() => {
                    setNotice("");
                    setEdited(entry.id);
                  }} />
              ))}
            </SortableList>
          )}
        </ListSection>
      ))}
      <SaveMessages {...saves.messages(entries.map(({ id }) => id), (rejection) => rejection instanceof ChangedMeanwhile
        ? `Pozycja „${rejection.entryName}” zmieniła się w międzyczasie. Sprawdź jej aktualne dane, zanim zmienisz ją ponownie.` : undefined)} />
      {adding && (
        <AddEntryPopup draft={newEntry} onDraft={setNewEntry} destinations={destinations} onRetryDestinations={retryDestinations} onClose={() => setAdding(false)}
          onAdd={(entry) => {
            const id = crypto.randomUUID();
            saves.save({
              write: async () => {
                try {
                  await addBudgetEntry(month, id, entry);
                } catch (error) {
                  // Salda may no longer have the balance, so the corrected entry gets a new list.
                  if (error instanceof SaveRejected && entry.destinationId) retryDestinations();
                  throw error;
                }
              },
              wasApplied: async () => (await readBudget(month)).entries.some((each) => each.id === id),
              conflict: addConflict(entry),
              afterSave: () => setNewEntry(blankDraft),
            });
          }} />
      )}
      {editedEntry && (
        <EditEntryPopup key={editedEntry.id} entry={editedEntry} destinations={destinations} onRetryDestinations={retryDestinations}
          onClose={() => setEdited(undefined)}
          onSave={(change, opened) => saves.save({
            write: () => writeChange(month, editedEntry.id, change),
            wasApplied: async () => {
              const now = (await readBudget(month)).entries.find(({ id }) => id === opened.id);
              if (!now || isChangedMeanwhile(now, change, opened)) throw new ChangedMeanwhile(opened.name);
              return hasChange(now, change);
            },
            conflict: "Nie można zapisać zmian pozycji. Sprawdź zamknięte miesiące i aktywność sald.",
          })}
          onDelete={() => {
            const { id } = editedEntry;
            saves.save({
              write: () => retireBudgetEntry(month, id),
              wasApplied: async () => !(await readBudget(month)).entries.some((each) => each.id === id),
              conflict: "Nie można usunąć pozycji. Sprawdź, czy późniejsze miesiące nie mają jej kwot.",
              afterSave: () => saves.forget(id),
            });
          }} />
      )}
      {reviewing && suggestions && (
        <SuggestionsPopup suggestions={suggestions}
          onChange={(id, choice) => setSuggestions((now) => now && { ...now, rows: now.rows.map((row) => row.id === id ? { ...row, choice: { ...row.choice, ...choice } } : row) })}
          onClose={() => {
            setReviewing(false);
            setSuggestions(undefined);
          }}
          onConfirm={(amounts) => {
            setReviewing(false);
            saves.save({
              write: (saveId) => confirmSuggestions(month, amounts, saveId),
              conflict: "Nie można zapisać sugestii. Sprawdź, czy wybrane pozycje nie mają już zapisanej kwoty.",
              afterSave: () => {
                setSuggestions(undefined);
                setNotice("Zapisano zatwierdzone kwoty.");
              },
            });
          }} />
      )}
    </>
  );
}

function addConflict({ destinationId }: NewBudgetEntry) {
  return `Nie można dodać pozycji. Sprawdź, czy późniejsze miesiące nie są zamknięte${destinationId ? ` i czy wybrane saldo jest nadal aktywne` : ""}.`;
}

// Another change came after an edit whose answer was lost, or before it reached Mera.
class ChangedMeanwhile extends SaveRejected {
  constructor(readonly entryName: string) {
    super();
  }
}

// Saves what changed in turn, and stops at the first that fails. Sending it all again changes
// nothing that is already saved.
async function writeChange(month: string, id: string, { name, rule, plannedAmountGrosz, destinationId }: EntryChange) {
  if (name !== undefined) await renameBudgetEntry(id, name);
  if (rule) await changeBudgetRule(month, id, rule);
  if (plannedAmountGrosz !== undefined) await overridePlannedAmount(month, id, plannedAmountGrosz);
  if (destinationId !== undefined) await saveContributionDestination(month, id, destinationId);
}

// Salda's items that an amount can go to: undefined while they are read, and null when that
// failed. Nothing in a finished month asks for them.
function useDestinations(month: string, isFinished: boolean) {
  const { data, isFailed, retry } = useSnapshot(month, { isEnabled: !isFinished });
  const destinations: Destinations = isFailed ? null : data && (data.entries ?? []).flatMap(({ item }) => item.kind === "liability" ? [] : [item]);
  return [destinations, retry] as const;
}

// Under the name, before the balance that a contribution goes to.
const detailOf = (entry: BudgetEntry) => [
  entry.kind === "fixed" ? "Stała" : "Zmienna", weeklyRateText(entry), entry.fromBills && "z Opłat", entry.historical && "z Excela",
].filter(Boolean).join(" · ");

// A row of an open month.
function OpenRow({ month, entry, saves, name, onOpen, ...parts }: {
  month: string;
  entry: BudgetEntry;
  saves: Saves;
  name: string;
  detail: ReactNode;
  detailMark: RowProps["detailMark"];
  secondValue: ReactNode;
  link: RowProps["link"];
  onOpen: () => void;
}) {
  const { id, recordedAmountGrosz: saved } = entry;
  return (
    <SortableRow id={id} gripLabel={`Przesuń: ${name}`} name={name} {...parts} openLabel={parts.link ? undefined : `Edytuj: ${name}`} openDisabled={saves.blocked} onOpen={onOpen}
      value={entry.fromBills ? (saved === null ? null : `${groupedPLN(saved)} ${plnUnit}`) : (
        <AmountValue id={id} label={`Kwota wykonania: ${name}`} saved={saved} saves={saves}
          check={(grosz) => grosz === undefined ? unreadableRowAmount : undefined}
          change={(grosz) => ({
            write: (saveId) => recordBudgetAmount(month, id, grosz, saveId),
            conflict: "Nie można zapisać kwoty. Odśwież stronę i sprawdź aktualny budżet.",
          })} />
      )}
      notes={saves.amountMessages(id) && <AmountMessages id={id} saves={saves} />} />
  );
}
