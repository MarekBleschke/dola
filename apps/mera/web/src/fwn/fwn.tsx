import { CopyIcon, IconButton, ListSection, PlusIcon, SortableList, SortableRow, SummaryCard } from "@marekbleschke/ui";
import { useState } from "react";
import { displayPLN, invalidRowAmount, isAmount } from "../amounts/amount";
import { AmountMessages, AmountValue } from "../amounts/amount-value";
import {
  addFWNExpense, copyFWNRecurring, deleteFWNExpense, orderFWNExpenses, readFWN, renameFWNExpense, setFWNExpenseAmount,
} from "./api";
import type { FWNExpense, FWNKind, FWNPlan } from "./api";
import { inYear } from "../calendar/calendar";
import { AddExpensePopup, blankDraft, duplicateName, EditExpensePopup } from "./fwn-popup";
import { nameTaken, reorderRows } from "../editing/named-rows";
import { ReadContent } from "../reads/read-content";
import { useRead } from "../reads/reads";
import type { Read } from "../reads/reads";
import { useSaveReports } from "../saves/report-saves";
import type { SaveReports } from "../saves/report-saves";
import { SaveMessages } from "../saves/save-messages";
import { useSaves } from "../saves/saves";
import type { Saves } from "../saves/saves";
import { sortableTexts } from "../editing/sortable-texts";
import { YearHeading } from "./year-heading";

type Props = {
  month: string;
  // Moves the app's selected month.
  onMonth: (month: string) => void;
  onBusyChange: (busy: boolean) => void;
};

const sections = [
  { kind: "recurring", title: "Koszty cykliczne", label: "Koszt roczny" },
  { kind: "one-off", title: "Koszty jednorazowe", label: "Koszt" },
] as const satisfies readonly { kind: FWNKind; title: string; label: string }[];

// FWN: the expected recurring and one-off expenses of one calendar year.
export function FWNScreen({ month, onMonth, onBusyChange }: Props) {
  const year = Number(month.slice(0, 4));
  // The year can't change while a change of it is unsaved or refused, or a field holds a text
  // that isn't an amount: it would be lost, or its message would be shown under another year.
  const [isHeld, setHeld] = useState(false);
  return (
    <>
      <YearHeading year={year} disabled={isHeld} onYear={(next) => onMonth(inYear(month, next))} />
      {/* Another year starts again, so that nothing of this one is carried over. */}
      <FWNYear key={year} year={year} onBusyChange={onBusyChange} onHeldChange={setHeld} />
    </>
  );
}

function FWNYear({ year, ...reports }: SaveReports & { year: number }) {
  const read = useRead(`fwn/${year}`, (signal) => readFWN(year, signal));
  return (
    <ReadContent read={read} loading="Wczytywanie planu FWN…" failure="Nie udało się odczytać planu FWN.">
      {(plan) => <FWNExpenses year={year} plan={plan} read={read} {...reports} />}
    </ReadContent>
  );
}

const expensesOf = (plan: FWNPlan, kind: FWNKind) => kind === "recurring" ? plan.recurringExpenses : plan.oneOffExpenses;

function FWNExpenses({ year, plan, read, ...reports }: SaveReports & { year: number; plan: FWNPlan; read: Read<FWNPlan> }) {
  const saves = useSaves(read);
  const { blocked } = saves;
  const [adding, setAdding] = useState(false);
  const [edited, setEdited] = useState<string>();
  // Kept after the popup closes, until Mera has saved it: a refused expense can be corrected.
  const [newExpense, setNewExpense] = useState(blankDraft);

  useSaveReports(saves, reports);

  const rows = (kind: FWNKind) => reorderRows(expensesOf(plan, kind), saves.order);
  const all: FWNExpense[] = [...rows("recurring"), ...rows("one-off")];
  const empty = all.length === 0;
  const editedExpense = all.find(({ id }) => id === edited);
  const editedKind: FWNKind = plan.recurringExpenses.some(({ id }) => id === edited) ? "recurring" : "one-off";
  const copyLabel = `Skopiuj koszty cykliczne z ${year - 1}`;
  const canCopy = plan.recurringExpenses.length === 0 && plan.recurringInPreviousYear && year > 1;
  return (
    <>
      <SummaryCard label={`Sugestia miesięczna · ${year}`} figure={empty ? null : displayPLN(plan.suggestedMonthlyGrosz)}
        note={empty ? `Brak kosztów w ${year}. Dodaj pierwszy przyciskiem +` : `Koszty roczne: ${displayPLN(plan.annualCostsGrosz)}`}
        actions={<>
          {canCopy && <IconButton label={copyLabel} icon={<CopyIcon />} disabled={blocked} onClick={() => saves.save({
            write: (saveId) => copyFWNRecurring(year, year - 1, saveId),
            conflict: `Nie można skopiować kosztów cyklicznych z ${year - 1}. Odśwież stronę i sprawdź koszty w ${year}.`,
          })} />}
          <IconButton kind="main" label="Nowy koszt" icon={<PlusIcon />} disabled={blocked} onClick={() => setAdding(true)} />
        </>} />
      {sections.map(({ kind, title, label }) => {
        const list = rows(kind);
        if (list.length === 0) return null;
        return (
          <ListSection key={kind} title={title} total={displayPLN(list.reduce((sum, { amountGrosz }) => sum + amountGrosz, 0))}>
            <SortableList ids={list.map(({ id }) => id)} disabled={blocked} texts={sortableTexts(list)}
              onReorder={(ids) => saves.save({
                write: (saveId) => orderFWNExpenses(year, ids, saveId), order: ids,
                conflict: "Nie można zmienić kolejności. Odśwież stronę i sprawdź aktualne koszty.",
              })}>
              {list.map((expense) => (
                <SortableRow key={expense.id} id={expense.id} gripLabel={`Przesuń: ${expense.name}`} name={expense.name}
                  openLabel={`Edytuj: ${expense.name}`} openDisabled={blocked} onOpen={() => setEdited(expense.id)}
                  value={<Amount expense={expense} year={year} label={label} saves={saves} />}
                  notes={saves.amountMessages(expense.id) && <AmountMessages id={expense.id} saves={saves} />} />
              ))}
            </SortableList>
          </ListSection>
        );
      })}
      <SaveMessages {...saves.messages(all.map(({ id }) => id))} />
      {adding && (
        <AddExpensePopup year={year} draft={newExpense} onDraft={setNewExpense} onClose={() => setAdding(false)}
          taken={(kind, name) => nameTaken(expensesOf(plan, kind), name)}
          onAdd={(expense) => {
            const id = crypto.randomUUID();
            saves.save({
              write: (saveId) => addFWNExpense(year, id, expense, saveId),
              conflict: duplicateName(year),
              afterSave: () => setNewExpense(blankDraft),
            });
          }} />
      )}
      {editedExpense && (
        <EditExpensePopup key={editedExpense.id} year={year} expense={editedExpense} onClose={() => setEdited(undefined)}
          taken={(name) => nameTaken(expensesOf(plan, editedKind), name, editedExpense.id)}
          onSave={(name) => saves.save({
            write: (saveId) => renameFWNExpense(year, editedExpense.id, name, saveId),
            conflict: `Nie można zmienić nazwy. Taki koszt już jest w ${year} albo został usunięty.`,
          })}
          onDelete={() => saves.save({
            write: (saveId) => deleteFWNExpense(year, editedExpense.id, saveId),
            conflict: "Nie można usunąć kosztu. Odśwież stronę i sprawdź aktualne koszty.",
            afterSave: () => saves.forget(editedExpense.id),
          })} />
      )}
    </>
  );
}

// The yearly cost, or the cost, of an expense.
function Amount({ expense, year, label, saves }: { expense: FWNExpense; year: number; label: string; saves: Saves }) {
  return (
    <AmountValue id={expense.id} label={`${label}: ${expense.name}`} saved={expense.amountGrosz} saves={saves}
      // Every expense has an amount.
      check={(grosz) => isAmount(grosz) ? undefined : invalidRowAmount}
      change={(grosz) => ({
        write: (saveId) => setFWNExpenseAmount(year, expense.id, grosz ?? 0, saveId),
        conflict: "Nie można zapisać kwoty. Odśwież stronę i sprawdź aktualne koszty.",
      })} />
  );
}
