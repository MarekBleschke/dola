import {
  Button, HandIcon, IconButton, List, ListSection, LoopIcon, MonthPicker, PlusIcon, Row, SortableList, SortableRow, SummaryCard,
} from "@marekbleschke/ui";
import { useState } from "react";
import { displayPLN, groupedPLN, plnUnit } from "../amounts/amount";
import { addBill, changeBill, deleteBill, orderBills, readBills } from "./api";
import type { Bill, Bills } from "./api";
import { useSnapshot } from "../snapshot/snapshot-read";
import { accountName, dueGroups, groupings, keepGrouping, laterBills, readGrouping } from "./bill-groups";
import type { Grouping } from "./bill-groups";
import { AddBillPopup, blankDraft, EditBillPopup } from "./bill-popup";
import { nextPaymentLabel, scheduleLabel } from "./bill-schedule";
import { monthLabel, monthOfDay, monthPickerTexts, today } from "../calendar/calendar";
import { nameTaken, reorderRows } from "../editing/named-rows";
import { linkChoices, paymentMethods } from "./payment";
import type { LinkOption, PaymentMethod } from "./payment";
import { ReadContent } from "../reads/read-content";
import { useRead } from "../reads/reads";
import type { Read } from "../reads/reads";
import { useSaveReports } from "../saves/report-saves";
import type { SaveReports } from "../saves/report-saves";
import { SaveMessages } from "../saves/save-messages";
import { useSaves } from "../saves/saves";
import { sortableTexts } from "../editing/sortable-texts";

type Props = {
  month: string;
  // Moves the app's selected month.
  onMonth: (month: string) => void;
  onBusyChange: (busy: boolean) => void;
};

const duplicateName = "Taka opłata już jest na liście.";

// The Salda item kinds an opłata can link to: accounts and skarbonki.
const linkableKinds = new Set<string>(["account", "fund"]);

// Opłaty: one current list of opłaty, and what they come to in the selected month. A change
// applies to every month, so finished ones don't stop it.
export function BillsScreen({ month, onMonth, onBusyChange }: Props) {
  // A refused change, or one that Mera doesn't have yet, would be lost with the month.
  const [isHeld, setHeld] = useState(false);
  return (
    <>
      <MonthPicker withArrows value={month} disabled={isHeld} onChange={onMonth} texts={monthPickerTexts} />
      <BillsMonth key={month} month={month} onBusyChange={onBusyChange} onHeldChange={setHeld} />
    </>
  );
}

type MonthProps = SaveReports & { month: string };

function BillsMonth({ month, ...reports }: MonthProps) {
  const read = useRead(`bills/${month}`, (signal) => readBills(month, signal));
  // The Salda accounts and skarbonki an opłata can name: the ones active today, as a change applies
  // to every month and not only to the one shown. The link is for information only: without them,
  // Konto still offers "— brak —" and the opłata's current link.
  const { data: snapshot } = useSnapshot(monthOfDay(today()));
  const links = (snapshot?.entries ?? []).flatMap(({ item }) => linkableKinds.has(item.kind) ? [{ id: item.id, name: item.name }] : []);
  return (
    <ReadContent read={read} loading="Wczytywanie opłat…" failure="Nie udało się odczytać opłat.">
      {(list) => <BillsList list={list} read={read} links={links} {...reports} />}
    </ReadContent>
  );
}

function BillsList({ list, read, links, ...reports }: SaveReports & { list: Bills; read: Read<Bills>; links: LinkOption[] }) {
  const saves = useSaves(read);
  const { blocked } = saves;
  const [adding, setAdding] = useState(false);
  const [edited, setEdited] = useState<string>();
  // Kept after the popup closes, until Mera has saved it: a refused opłata can be corrected.
  const [newBill, setNewBill] = useState(blankDraft);
  const [grouping, setGrouping] = useState(readGrouping);
  const bills = reorderRows(list.bills, saves.order);
  const groups = dueGroups(bills, grouping);
  const later = laterBills(bills);
  const empty = bills.length === 0;

  useSaveReports(saves, reports);

  const editedBill = bills.find(({ id }) => id === edited);
  return (
    <>
      <SummaryCard label={`Do zapłaty · ${monthLabel(list.month)}`} figure={empty ? null : displayPLN(list.amountDueGrosz)}
        note={empty ? "Brak opłat. Dodaj pierwszą przyciskiem +"
          : `${list.manualAmountDueGrosz > 0 ? `ręcznie: ${displayPLN(list.manualAmountDueGrosz)} · ` : ""}średnio ${displayPLN(list.monthlyAverageGrosz)}/mies.`}
        actions={<IconButton kind="main" label="Dodaj opłatę" icon={<PlusIcon />} disabled={blocked} onClick={() => setAdding(true)} />} />
      {groups.length > 0 && (
        <div role="group" aria-label="Grupuj" className="flex flex-wrap gap-2">
          {(Object.keys(groupings) as Grouping[]).map((each) => (
            <Button key={each} isPressed={each === grouping} onClick={() => {
              setGrouping(each);
              keepGrouping(each);
            }}>{groupings[each]}</Button>
          ))}
        </div>
      )}
      {groups.map(({ key, title, bills: due, totalGrosz }) => (
        <ListSection key={`${grouping}/${key}`} title={title} total={displayPLN(totalGrosz)}>
          <SortableList ids={due.map(({ id }) => id)} disabled={blocked} texts={sortableTexts(due)}
            onReorder={(ids) => saves.save({
              write: (saveId) => orderBills(ids, saveId), order: ids,
              conflict: "Nie można zmienić kolejności. Odśwież stronę i sprawdź aktualne opłaty.",
            })}>
            {due.map((bill) => (
              // The charge is only text: an opłata has one for each month, set in its popup.
              <SortableRow key={bill.id} id={bill.id} gripLabel={`Przesuń: ${bill.name}`} name={bill.name} detail={<BillDetail bill={bill} />}
                openLabel={`Edytuj: ${bill.name}`} openDisabled={blocked} onOpen={() => setEdited(bill.id)}
                value={`${groupedPLN(bill.chargeGrosz)} ${plnUnit}`} />
            ))}
          </SortableList>
        </ListSection>
      ))}
      {later.length > 0 && (
        <ListSection title="Nie w tym miesiącu">
          <List>
            {later.map((bill) => (
              <Row key={bill.id} name={bill.name} detail={<BillDetail bill={bill} />}
                openLabel={`Edytuj: ${bill.name}`} openDisabled={blocked} onOpen={() => setEdited(bill.id)}
                secondValue={nextPaymentLabel(bill.nextPayment)} />
            ))}
          </List>
        </ListSection>
      )}
      <SaveMessages {...saves.messages([])} />
      {adding && (
        <AddBillPopup draft={newBill} onDraft={setNewBill} links={linkChoices(links)} duplicateName={duplicateName}
          taken={(name) => nameTaken(bills, name)} onClose={() => setAdding(false)}
          onAdd={(plan) => {
            const id = crypto.randomUUID();
            saves.save({
              write: (saveId) => addBill(id, plan, saveId),
              conflict: `Nie można dodać opłaty. ${duplicateName}`,
              afterSave: () => setNewBill(blankDraft),
            });
          }} />
      )}
      {editedBill && (
        <EditBillPopup key={editedBill.id} bill={editedBill} links={linkChoices(links, editedBill)} duplicateName={duplicateName}
          taken={(name) => nameTaken(bills, name, editedBill.id)} onClose={() => setEdited(undefined)}
          onSave={(plan) => saves.save({
            write: (saveId) => changeBill(editedBill.id, plan, saveId),
            conflict: `Nie można zapisać opłaty. ${duplicateName} Albo została usunięta.`,
          })}
          onDelete={() => saves.save({
            write: (saveId) => deleteBill(editedBill.id, saveId),
            conflict: "Nie można usunąć opłaty. Odśwież stronę i sprawdź aktualne opłaty.",
          })} />
      )}
    </>
  );
}

const paymentIcons: Record<PaymentMethod, typeof LoopIcon> = { automatic: LoopIcon, manual: HandIcon };

// How it is paid, from which account, and when.
function BillDetail({ bill }: { bill: Bill }) {
  const method = paymentMethods[bill.paymentMethod];
  const Icon = paymentIcons[bill.paymentMethod];
  return (
    <>
      <span role="img" aria-label={method} title={method} className="mr-1 inline-flex align-text-bottom"><Icon size="small" /></span>
      {[accountName(bill), scheduleLabel(bill)].filter(Boolean).join("\u00a0· ")}
    </>
  );
}
