import {
  Button, IconButton, List, ListSection, Message, PlusIcon, Row, SortableList, SortableRow, StatusPill, SummaryCard, TextLink,
  ValueButton, WarningIcon,
} from "@marekbleschke/ui";
import { useState } from "react";
import { dateLabel } from "../calendar/calendar";
import { monthAddress } from "../navigation/address";
import { displayPLN, groupedPLN, plnUnit, shortPLN } from "../amounts/amount";
import {
  addItem, addTransaction, deleteTransaction, editContribution, editSkarbonkaTarget, editTransaction, orderItems, renameItem, retireItem, RetirementBlocked,
  setAmount, setSkarbonkaHoldings,
} from "./api";
import type { RetirementBlocker, SetAmount, Snapshot, SnapshotEntry, Transaction, TransactionEdit } from "./api";
import type { MonthContentProps } from "../month/month-screen";
import { reorderRows } from "../editing/named-rows";
import { ReadContent } from "../reads/read-content";
import type { Read } from "../reads/reads";
import { useSaveReports } from "../saves/report-saves";
import { SaveMessages } from "../saves/save-messages";
import { useSaves } from "../saves/saves";
import { BalancePopup } from "./balance-popup";
import { CoveragePopup } from "./coverage-popup";
import { AddItemPopup, blankDraft, EditItemPopup, itemKinds } from "./snapshot-popup";
import type { ItemEdit, ItemEditDraft, ItemKind } from "./snapshot-popup";
import { targetText } from "./skarbonka-target";
import { useSnapshot } from "./snapshot-read";
import type { TransactionDraft, transactionFrom } from "./transactions";
import { sortableTexts } from "../editing/sortable-texts";

type Props = MonthContentProps & {
  // Opens another screen or month of the app.
  onOpen: (address: string) => void;
};

const sections: { title: string; kinds: ItemKind[] }[] = [
  { title: "Konta i lokaty", kinds: ["account", "deposit"] },
  { title: "Skarbonki", kinds: ["fund"] },
  { title: "Gotówka", kinds: ["cash"] },
  { title: "Inwestycje i emerytura", kinds: ["investment"] },
  { title: "Majątek trwały", kinds: ["asset"] },
  { title: "Zobowiązania", kinds: ["liability"] },
];

// Salda: what the household owns and owes on the last day of a month.
export function SnapshotScreen(props: Props) {
  const { month } = props;
  const read = useSnapshot(month);
  return (
    <ReadContent read={read} loading="Wczytywanie sald…" failure="Nie udało się odczytać sald.">
      {(snapshot) => <Balances {...props} snapshot={snapshot} read={read} />}
    </ReadContent>
  );
}

type SaldaRow = { id: string; name: string; entry: SnapshotEntry };

function Balances({ month, isFinished, snapshot, read, onOpen, ...reports }: Props & { snapshot: Snapshot; read: Read<Snapshot> }) {
  const saves = useSaves(read);
  const { busy, blocked } = saves;
  const [adding, setAdding] = useState(false);
  const [edited, setEdited] = useState<string>();
  const [balance, setBalance] = useState<string>();
  const [isCoverageOpen, setCoverageOpen] = useState(false);
  // Kept after the popup closes, until Mera has saved it: a refused item can be corrected.
  const [newItem, setNewItem] = useState(blankDraft);
  // The same for edits of the items, by item.
  const [typedItems, setTypedItems] = useState<Record<string, ItemEditDraft | undefined>>({});
  // The same for transactions: new ones by their item, and edits by the transaction.
  const [typedNew, setTypedNew] = useState<Record<string, TransactionDraft | undefined>>({});
  const [typedEdits, setTypedEdits] = useState<Record<string, TransactionDraft | undefined>>({});

  useSaveReports(saves, reports);

  const rows = reorderRows((snapshot.entries ?? []).map((entry): SaldaRow => ({ id: entry.item.id, name: entry.item.name, entry })), saves.order);
  const holdings = rows.filter(({ entry }) => entry.item.kind === "account" || entry.item.kind === "deposit");
  const nameOf = (id: string) => rows.find((row) => row.id === id)?.name;
  const missing = rows.filter(({ id }) => snapshot.missingItemIds?.includes(id)).map(({ name }) => name);
  const editedItem = rows.find(({ id }) => id === edited)?.entry;
  const balanceItem = rows.find(({ id }) => id === balance)?.entry;

  const keepItem = (id: string, draft: ItemEditDraft | undefined) => setTypedItems((now) => ({ ...now, [id]: draft }));
  function saveItem(id: string, { name, target, holdingIds }: ItemEdit) {
    const writes = [
      ...name !== undefined ? [(saveId: string) => renameItem(id, name, saveId)] : [],
      ...target ? [(saveId: string) => editSkarbonkaTarget(id, target, saveId)] : [],
      ...holdingIds ? [(saveId: string) => setSkarbonkaHoldings(month, id, holdingIds, saveId)] : [],
    ];
    // The last one has the ID of the whole save, which Mera then has only with all of them. The
    // others keep theirs when the save is sent again, so that Mera applies each once.
    const earlierIds = writes.slice(1).map(() => crypto.randomUUID());
    saves.save({
      write: async (saveId) => {
        for (const [at, write] of writes.entries()) await write(earlierIds[at] ?? saveId);
      },
      conflict: "Nie można zapisać zmian pozycji. Sprawdź aktywność kont i lokat, grupy płatności i zamknięte miesiące.",
      afterSave: () => keepItem(id, undefined),
    });
  }

  const keepNew = (id: string, draft: TransactionDraft | undefined) => setTypedNew((now) => ({ ...now, [id]: draft }));
  const saveNew = (id: string, transactionId: string, added: ReturnType<typeof transactionFrom>) => saves.save({
    write: (saveId) => "set" in added ? setAmount(month, id, added.set, saveId) : addTransaction(id, transactionId, added.add, saveId),
    conflict: "Nie można zapisać transakcji. Sprawdź, czy pozycja jest aktywna w tym miesiącu.",
    afterSave: () => keepNew(id, undefined),
  });
  const confirmBalance = (id: string, balance: SetAmount) => saves.save({
    write: (saveId) => setAmount(month, id, balance, saveId),
    conflict: "Nie można oznaczyć salda jako sprawdzonego. Sprawdź, czy pozycja jest aktywna w tym miesiącu.",
  });
  const keepEdit = (transactionId: string, draft: TransactionDraft | undefined) => setTypedEdits((now) => ({ ...now, [transactionId]: draft }));
  const saveEdit = (id: string, { id: transactionId, contribution }: Transaction, edit: TransactionEdit) => saves.save({
    write: (saveId) => contribution ? editContribution(month, id, contribution.entryId, edit, saveId) : editTransaction(id, transactionId, edit, saveId),
    conflict: "Nie można zapisać zmian transakcji. Sprawdź, czy nadal jest na liście, a pozycja jest aktywna w wybranym miesiącu.",
    afterSave: () => keepEdit(transactionId, undefined),
  });
  const removeTransaction = (id: string, transactionId: string) => saves.save({
    write: (saveId) => deleteTransaction(id, transactionId, saveId),
    conflict: "Nie można usunąć transakcji. Sprawdź, czy nadal jest na liście.",
  });

  // What Mera says about a target counts only in an open month.
  const partsOf = ({ id, name, entry }: SaldaRow) => ({
    name, detail: detailOf(entry, holdings, isFinished), secondValue: !isFinished && underBalance(entry),
    value: <ValueButton label={`Saldo: ${name}`} value={entry.amountGrosz === null ? null : `${groupedPLN(entry.amountGrosz)} ${plnUnit}`}
      disabled={blocked} onClick={() => setBalance(id)} />,
  });

  // In the popup that stays open while its transaction is saved, or else on the screen.
  const messages = (
    <SaveMessages {...saves.messages(rows.map(({ id }) => id), (rejection) => rejection instanceof RetirementBlocked
      ? <RetirementBlockers name={nameOf(rejection.itemId)} blockers={rejection.blockers} isLeavingOff={busy} onOpen={onOpen} />
      : undefined)} />
  );

  return (
    <>
      <SummaryCard figure={snapshot.historicalTotalsOnly ? null : displayPLN(snapshot.netWorthGrosz)}
        label={`${snapshot.complete || snapshot.historicalTotalsOnly ? "Majątek netto" : "Majątek netto (częściowo)"} · ${dateLabel(snapshot.date)}`}
        status={<span aria-live="polite" className="flex min-w-0">
          {snapshot.complete ? <StatusPill kind="ok">Kompletne</StatusPill>
            : snapshot.historicalTotalsOnly ? <StatusPill kind="caution">Tylko sumy z Excela</StatusPill>
              : <StatusPill kind="danger">{`Brakuje: ${missing.join(", ")}`}</StatusPill>}
        </span>}
        actions={!isFinished && <IconButton kind="main" label="Nowa pozycja" icon={<PlusIcon />} disabled={blocked} onClick={() => setAdding(true)} />} />
      {rows.length === 0 && <Message kind="empty">Brak aktywnych pozycji w tym miesiącu.</Message>}
      {sections.map(({ title, kinds }) => {
        const list = rows.filter(({ entry }) => kinds.includes(entry.item.kind));
        if (list.length === 0) return null;
        // A target reached during the month still counts, so that the total stays the same until the next one.
        const suggested = isFinished ? 0 : list.reduce((sum, { entry }) => sum + (entry.suggestedContributionGrosz ?? 0), 0);
        const coverage = kinds.includes("fund") && !isEven(snapshot.coverage) && snapshot.coverage;
        return (
          <ListSection key={title} title={title} total={displayPLN(list.reduce((sum, { entry }) => sum + (entry.amountGrosz ?? 0), 0))}
            notes={(suggested > 0 || coverage) && (
              <span className="flex flex-wrap items-center gap-x-2.5">
                {suggested > 0 && <span>Sugerowane wpłaty: {shortPLN(suggested)}</span>}
                {coverage && <Coverage coverage={coverage} onOpen={() => setCoverageOpen(true)} />}
              </span>
            )}>
            {isFinished ? (
              <List>
                {list.map((row) => <Row key={row.id} {...partsOf(row)} />)}
              </List>
            ) : (
              <SortableList ids={list.map(({ id }) => id)} disabled={blocked} texts={sortableTexts(list)}
                onReorder={(ids) => saves.save({
                  write: (saveId) => orderItems(ids, saveId), order: ids,
                  conflict: "Nie można zmienić kolejności. Odśwież stronę i sprawdź aktualne pozycje.",
                })}>
                {list.map((row) => (
                  <SortableRow key={row.id} id={row.id} gripLabel={`Przesuń: ${row.name}`} {...partsOf(row)}
                    openLabel={`Edytuj: ${row.name}`} openDisabled={blocked} onOpen={() => setEdited(row.id)} notes={row.entry.item.note} />
                ))}
              </SortableList>
            )}
          </ListSection>
        );
      })}
      {!balanceItem && messages}
      {isCoverageOpen && snapshot.coverage && <CoveragePopup coverage={snapshot.coverage} nameOf={nameOf} onClose={() => setCoverageOpen(false)} />}
      {adding && (
        <AddItemPopup draft={newItem} onDraft={setNewItem} holdings={holdings} onClose={() => setAdding(false)}
          onAdd={(item) => {
            const id = crypto.randomUUID();
            saves.save({
              write: (saveId) => addItem(id, { ...item, activeFrom: month }, saveId),
              conflict: "Nie można dodać pozycji. Sprawdź, czy wybrane konta i lokaty są nadal aktywne.",
              afterSave: () => setNewItem((current) => ({ ...blankDraft, kind: current.kind })),
            });
          }} />
      )}
      {editedItem && (
        <EditItemPopup key={editedItem.item.id} item={editedItem.item} kept={typedItems[editedItem.item.id]} holdings={holdings}
          onClose={() => {
            setEdited(undefined);
            keepItem(editedItem.item.id, undefined);
          }}
          onSave={(edit, draft) => {
            setEdited(undefined);
            keepItem(editedItem.item.id, draft);
            saveItem(editedItem.item.id, edit);
          }}
          onDelete={() => {
            const { id } = editedItem.item;
            saves.save({
              write: (saveId) => retireItem(id, month, saveId),
              conflict: "Nie można usunąć tej pozycji. Odśwież stronę i sprawdź aktualne dane.",
            });
          }} />
      )}
      {balanceItem && (
        <BalancePopup key={balanceItem.item.id} entry={balanceItem} entries={rows.map(({ entry }) => entry)} month={month} isFinished={isFinished} disabled={blocked}
          keptNew={typedNew[balanceItem.item.id]} keptEdits={typedEdits} messages={messages}
          onDraft={(draft, isKept) => {
            const kept = isKept ? draft : undefined;
            if (draft.opened) keepEdit(draft.id, kept);
            else keepNew(balanceItem.item.id, kept);
          }}
          onAdd={(added, transactionId) => saveNew(balanceItem.item.id, transactionId, added)}
          onConfirm={(confirmed) => confirmBalance(balanceItem.item.id, confirmed)}
          onEdit={(transaction, edit) => saveEdit(balanceItem.item.id, transaction, edit)}
          onDelete={(transactionId) => removeTransaction(balanceItem.item.id, transactionId)}
          onClose={() => setBalance(undefined)} />
      )}
    </>
  );
}

// Under the name: the accounts a skarbonka is kept in and what it is saved for, or whether it is an
// account or a deposit. The target is the same in every month, so a finished one doesn't show it.
function detailOf({ item, targetStatus }: SnapshotEntry, holdings: SaldaRow[], isFinished: boolean) {
  if (item.kind === "fund") {
    const places = holdings.filter(({ id }) => item.holdingIds?.includes(id)).map(({ name }) => name).join(" · ") || "Środki przechowywane osobno";
    const text = [places, !isFinished && targetText(item)].filter(Boolean).join(" · ");
    return targetStatus === "overdue" ? <>{text} · <span className="whitespace-nowrap text-ui-caution">Po terminie</span></> : text;
  }
  return item.kind === "account" || item.kind === "deposit" ? itemKinds[item.kind] : undefined;
}

// Under the balance of a skarbonka: that it has its target amount, or else how much to add to it.
const contributionText = ({ targetStatus, suggestedContributionGrosz }: SnapshotEntry) =>
  targetStatus === "reached" ? "Cel osiągnięty" : suggestedContributionGrosz ? `+${shortPLN(suggestedContributionGrosz)}/mies.` : undefined;

// Each on a line of its own, to leave the name its width on a phone.
function underBalance(entry: SnapshotEntry) {
  const contribution = contributionText(entry);
  if (!entry.checked) return contribution;
  return <>{contribution && <span className="block">{contribution}</span>}<span className="block">Sprawdzone</span></>;
}

// Whether the skarbonki take up exactly what is on their accounts and deposits, which needs no mention.
const isEven = (coverage: Snapshot["coverage"]) => coverage && !coverage.pending && coverage.shortageGrosz === 0 && coverage.unallocatedGrosz === 0;

// Whether the accounts and deposits can cover the skarbonki kept in them. A tap shows each one's part.
function Coverage({ coverage, onOpen }: { coverage: NonNullable<Snapshot["coverage"]>; onOpen: () => void }) {
  if (coverage.pending) return <span aria-live="polite">Pokrycie po uzupełnieniu sald</span>;
  return (
    <span aria-live="polite" className={coverage.shortageGrosz > 0 ? "text-ui-danger" : undefined}>
      {coverage.shortageGrosz > 0
        ? <Button kind="text" icon={<WarningIcon size="small" />} onClick={onOpen}>Brakuje {displayPLN(coverage.shortageGrosz)}</Button>
        : <Button kind="text" onClick={onOpen}>Bez przypisania {displayPLN(coverage.unallocatedGrosz)}</Button>}
    </span>
  );
}

const blockerTexts = {
  "finished-month": { screen: "budget", text: () => "Ten lub późniejszy miesiąc jest zamknięty. Najpierw otwórz ponownie ostatni zamknięty." },
  balance: { screen: "snapshot", text: () => "Pozycja kończy poprzedni miesiąc z saldem innym niż zero." },
  transaction: { screen: "snapshot", text: () => "Pozycja ma transakcje w tym lub późniejszym miesiącu." },
  "recorded-contribution": { screen: "budget", text: () => "W budżecie zapisano wpłatę na tę pozycję." },
  "contribution-link": { screen: "budget", text: (name) => `Pozycja budżetu „${name}” kieruje na nią wpłaty.` },
  skarbonka: { screen: "snapshot", text: (name) => `Skarbonka „${name}” trzyma w niej środki.` },
} satisfies Record<RetirementBlocker["kind"], { screen: "budget" | "snapshot"; text: (name?: string) => string }>;

// What still needs an item that should be deleted, with links to where each can be fixed.
function RetirementBlockers({ name, blockers, isLeavingOff, onOpen }: {
  name: string | undefined;
  blockers: RetirementBlocker[];
  // Another change of the screen isn't saved yet.
  isLeavingOff: boolean;
  onOpen: (address: string) => void;
}) {
  return (
    <>
      <p>Nie można usunąć „{name}”:</p>
      <ul className="mt-1 list-disc pl-5">
        {blockers.map((blocker) => {
          const { screen, text } = blockerTexts[blocker.kind];
          return (
            <li key={`${blocker.kind}-${blocker.name}`}>
              {text(blocker.name)}{" "}
              <TextLink href={monthAddress(screen, blocker.month)} onNavigate={onOpen} disabled={isLeavingOff}>
                {`${screen === "budget" ? "Budżet" : "Salda"} · ${blocker.month}`}
              </TextLink>
            </li>
          );
        })}
      </ul>
    </>
  );
}
