import {
  Button, CalendarIcon, ChipGroup, Dropdown, FillIcon, IconButton, InlineDelete, Message, NumberField, Popup, TextField,
} from "@marekbleschke/ui";
import type { TypedNumber } from "@marekbleschke/ui";
import { useState } from "react";
import type { Dispatch, ReactNode, SetStateAction } from "react";
import { invalidAmount, isAmount, plnFormat, plnUnit } from "../amounts/amount";
import type { Bill, BillPlan, WeeklySchedule } from "./api";
import { weeklySum } from "./bill-schedule";
import { monthNames } from "../calendar/calendar";
import { weekdays } from "../calendar/weekdays";
import type { Weekday } from "../calendar/weekdays";
import { paymentMethods } from "./payment";
import type { LinkOption, PaymentMethod } from "./payment";
import { typingIn } from "../editing/typed-texts";
import type { TypedTexts } from "../editing/typed-texts";

type Repeat = "monthly" | "weekly";

const repeats: { value: Repeat; label: string }[] = [
  { value: "monthly", label: "W wybranych miesiącach" },
  { value: "weekly", label: "Co tydzień" },
];

// "— brak —" among the days of the month.
const noDay = 0;
const paymentDays = [{ value: noDay, label: "— brak —" }, ...Array.from({ length: 31 }, (_, index) => ({ value: index + 1, label: String(index + 1) }))];
// The days that every month has.
const shortestMonth = 28;

// What the popup holds. Months are 1–12, and their amounts are in the same order as monthNames. The
// months belong to both kinds of schedule, the day and amounts to a monthly one, and the weekday and
// weekly amount to a weekly one.
export type BillDraft = {
  name: string; linkedId: string; method: PaymentMethod; repeat: Repeat;
  months: number[]; day: number; amounts: TypedNumber[]; every: TypedNumber; weekday: Weekday; weekly: TypedNumber;
  // What was typed in each amount field that isn't showing its value, by field: "every", "weekly" or the month's number.
  typed: TypedTexts;
};

export const blankDraft: BillDraft = {
  name: "", linkedId: "", method: "automatic", repeat: "monthly",
  months: monthNames.map((_, index) => index + 1), day: noDay, amounts: monthNames.map(() => null), every: null,
  weekday: "monday", weekly: null, typed: {},
};

function draftFrom(bill: Bill): BillDraft {
  const shared = { ...blankDraft, name: bill.name, linkedId: bill.linkedItemId ?? "", method: bill.paymentMethod };
  if (bill.weekly) return { ...shared, repeat: "weekly", months: bill.weekly.months, weekday: bill.weekly.weekday, weekly: bill.weekly.amountGrosz };
  const [only, ...others] = new Set(bill.charges.map(({ amountGrosz }) => amountGrosz));
  return {
    ...shared, day: bill.paymentDay ?? noDay,
    months: bill.charges.map(({ month }) => month),
    amounts: monthNames.map((_, index) => bill.charges.find(({ month }) => month === index + 1)?.amountGrosz ?? null),
    // One amount in every charged month shows as the shared amount.
    every: only !== undefined && others.length === 0 ? only : null,
  };
}

// What the draft says about the opłata, or undefined while something in it is missing or wrong.
function planFrom(draft: BillDraft): BillPlan | undefined {
  const name = draft.name.trim();
  if (name === "" || draft.months.length === 0) return undefined;
  const shared = { name, paymentMethod: draft.method, linkedItemId: draft.linkedId || undefined };
  if (draft.repeat === "weekly") {
    const months = draft.months.toSorted((a, b) => a - b);
    return isAmount(draft.weekly) ? { ...shared, weekly: { weekday: draft.weekday, amountGrosz: draft.weekly, months } } : undefined;
  }
  const charges = monthNames.flatMap((_, index) => {
    const amountGrosz = draft.amounts[index];
    return draft.months.includes(index + 1) && isAmount(amountGrosz) ? [{ month: index + 1, amountGrosz }] : [];
  });
  return charges.length === draft.months.length
    ? { ...shared, charges, paymentDay: draft.day === noDay ? undefined : draft.day } : undefined;
}

const sameCharges = (a: Bill["charges"], b: Bill["charges"]) =>
  a.length === b.length && a.every((charge, index) => charge.month === b[index]?.month && charge.amountGrosz === b[index]?.amountGrosz);

const sameWeekly = (a: WeeklySchedule | undefined, b: WeeklySchedule | undefined) =>
  a?.weekday === b?.weekday && a?.amountGrosz === b?.amountGrosz && a?.months.join() === b?.months.join();

const changes = (plan: BillPlan, bill: Bill) => plan.name !== bill.name || plan.paymentMethod !== bill.paymentMethod
  || (plan.linkedItemId ?? null) !== bill.linkedItemId
  || (plan.paymentDay ?? null) !== bill.paymentDay
  || !sameCharges(plan.charges ?? [], bill.charges) || !sameWeekly(plan.weekly, bill.weekly);

type SharedProps = {
  links: LinkOption[];
  // Whether another opłata has the name, and what to say then.
  taken: (name: string) => boolean;
  duplicateName: string;
  onClose: () => void;
};

// The draft is the screen's, so that it outlives the popup.
export function AddBillPopup({ onAdd, ...props }: SharedProps & {
  draft: BillDraft;
  onDraft: Dispatch<SetStateAction<BillDraft>>;
  onAdd: (plan: BillPlan) => void;
}) {
  return <BillPopup {...props} title="Dodaj opłatę" submitLabel="Dodaj" onSubmit={onAdd} />;
}

// Edits overwrite the opłata: Opłaty keeps no history.
export function EditBillPopup({ bill, onSave, onDelete, ...props }: SharedProps & {
  bill: Bill;
  onSave: (plan: BillPlan) => void;
  onDelete: () => void;
}) {
  const [draft, setDraft] = useState(() => draftFrom(bill));
  return (
    <BillPopup {...props} title={`Edytuj: ${bill.name}`} submitLabel="Zapisz" draft={draft} onDraft={setDraft}
      isUnchanged={(plan) => !changes(plan, bill)} onSubmit={onSave}
      monthSum={(plan) => sameWeekly(plan.weekly, bill.weekly) ? weeklySum(bill) : undefined}
      deletion={<InlineDelete label="Usuń" question="Usunąć?" confirmLabel={`Tak, usuń: ${bill.name}`} cancelLabel={`Nie usuwaj: ${bill.name}`}
        onDelete={() => {
          props.onClose();
          onDelete();
        }} />} />
  );
}

function BillPopup({ title, submitLabel, draft, onDraft, links, taken, duplicateName, isUnchanged, monthSum, onSubmit, onClose, deletion }: SharedProps & {
  title: string;
  submitLabel: string;
  draft: BillDraft;
  onDraft: Dispatch<SetStateAction<BillDraft>>;
  isUnchanged?: (plan: BillPlan) => boolean;
  // How the plan's weekly amount adds up in the month shown, while that is known.
  monthSum?: (plan: BillPlan) => string | undefined;
  onSubmit: (plan: BillPlan) => void;
  deletion?: ReactNode;
}) {
  // Whether the user tried to save, after which the popup says what is missing.
  const [checked, setChecked] = useState(false);
  // Whether the month chips are open. A save with no month opens them.
  const [picking, setPicking] = useState(false);
  const duplicate = draft.name.trim() !== "" && taken(draft.name);
  const plan = duplicate ? undefined : planFrom(draft);
  const unchanged = plan !== undefined && isUnchanged?.(plan) === true;
  // A field reports its text and its number one after the other, so each builds on the latest draft.
  const change = (part: Partial<BillDraft>) => onDraft((current) => ({ ...current, ...part }));
  const typing = typingIn(draft, onDraft);
  const sum = plan && monthSum?.(plan);
  const months: MonthsProps = { draft, change, typing, checked, picking, onPicking: setPicking };

  return (
    <Popup title={title} closeLabel="Zamknij" onClose={onClose}
      onSubmit={() => {
        setChecked(true);
        if (draft.months.length === 0) setPicking(true);
        if (!plan || unchanged) return;
        onClose();
        onSubmit(plan);
      }}
      actions={<>
        <Button kind="main" type="submit" disabled={duplicate || unchanged}>{submitLabel}</Button>
        <Button onClick={onClose}>Anuluj</Button>
        {deletion}
      </>}>
      <TextField label="Nazwa" value={draft.name} maxLength={100} onChange={(name) => change({ name })}
        error={duplicate ? duplicateName : checked && draft.name.trim() === "" ? "Podaj nazwę opłaty." : undefined} />
      <Dropdown label="Konto" value={draft.linkedId} onChange={(linkedId) => change({ linkedId })}
        options={[{ value: "", label: "— brak —" }, ...links.map(({ id, name }) => ({ value: id, label: name }))]} />
      <Dropdown label="Sposób płatności" value={draft.method} onChange={(method) => change({ method })}
        options={(Object.keys(paymentMethods) as PaymentMethod[]).map((method) => ({ value: method, label: paymentMethods[method] }))} />
      <Dropdown label="Powtarzanie" value={draft.repeat} options={repeats} onChange={(repeat) => change({ repeat })} />
      {draft.repeat === "weekly" ? (
        <WeeklyAmount {...months} hint={sum && `W tym miesiącu: ${sum}`} />
      ) : (
        <>
          <Dropdown label="Dzień miesiąca" value={draft.day} options={paymentDays} onChange={(day) => change({ day })}
            hint={draft.day > shortestMonth ? "W krótszym miesiącu jest to jego ostatni dzień." : undefined} />
          <MonthAmounts {...months} />
        </>
      )}
    </Popup>
  );
}

// What was typed, less what was typed in these months' fields.
const withoutMonths = (typed: TypedTexts, months: number[]) =>
  Object.fromEntries(Object.entries(typed).filter(([field]) => !months.includes(Number(field))));

type MonthsProps = {
  draft: BillDraft; change: (part: Partial<BillDraft>) => void; typing: ReturnType<typeof typingIn>;
  checked: boolean; picking: boolean; onPicking: (picking: boolean) => void;
};

// The weekday, the weekly amount and the months it runs in.
function WeeklyAmount({ hint, ...months }: MonthsProps & { hint: string | undefined }) {
  const { draft, change, typing, checked } = months;
  return (
    <>
      <Dropdown label="Dzień tygodnia" value={draft.weekday} options={weekdays} onChange={(weekday) => change({ weekday })} />
      <NumberField label="Kwota tygodniowa" value={draft.weekly} onChange={(weekly) => change({ weekly })} {...typing("weekly")} format={plnFormat} unit={plnUnit}
        hint={hint} error={checked && !isAmount(draft.weekly) ? invalidAmount : undefined} actions={<PickMonths {...months} />} />
      <MonthChips {...months} />
    </>
  );
}

function PickMonths({ picking, onPicking }: MonthsProps) {
  return <IconButton label="Wybierz miesiące płatności" icon={<CalendarIcon />} isExpanded={picking} onClick={() => onPicking(!picking)} />;
}

function MonthChips({ draft, change, checked, picking }: MonthsProps) {
  const { months, amounts, typed } = draft;
  return picking && (
    <ChipGroup label="Miesiące płatności" columns={4} values={months}
      options={monthNames.map((name, index) => ({ value: index + 1, label: name.slice(0, 3).toLowerCase(), spokenLabel: name }))}
      // A month that is no longer picked loses its amount.
      onChange={(picked) => change({
        months: picked, amounts: amounts.map((amount, index) => picked.includes(index + 1) ? amount : null),
        typed: withoutMonths(typed, months.filter((month) => !picked.includes(month))),
      })}
      error={checked && months.length === 0 ? "Wybierz co najmniej jeden miesiąc." : undefined} />
  );
}

// The months it is paid in, an amount for each, and one amount that fills them all.
function MonthAmounts(props: MonthsProps) {
  const { draft, change, typing, checked } = props;
  // Whether the user tried to fill the months from an amount that is wrong.
  const [filled, setFilled] = useState(false);
  const { months, amounts, every } = draft;
  const isEveryWrong = every !== null && !isAmount(every);
  const isMissing = (month: number) => !isAmount(amounts[month - 1]);

  function fill() {
    setFilled(isEveryWrong);
    if (!isEveryWrong) change({ amounts: amounts.map((amount, index) => months.includes(index + 1) ? every : amount), typed: withoutMonths(draft.typed, months) });
  }

  return (
    <>
      <NumberField label="Kwota w każdym miesiącu" value={every} onChange={(value) => change({ every: value })} {...typing("every")} format={plnFormat} unit={plnUnit}
        error={filled && isEveryWrong ? invalidAmount : undefined} onEnter={fill}
        actions={<>
          <IconButton label="Wpisz we wszystkich wybranych miesiącach" icon={<FillIcon />} onClick={fill} />
          <PickMonths {...props} />
        </>} />
      <MonthChips {...props} />
      {months.length > 0 && (
        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(9rem,100%),1fr))] gap-x-2 gap-y-3">
          {monthNames.map((name, index) => months.includes(index + 1) && (
            <NumberField key={name} label={name} value={amounts[index]} {...typing(String(index + 1))} format={plnFormat} unit={plnUnit} error={checked && isMissing(index + 1) ? true : undefined}
              onChange={(value) => change({ amounts: amounts.map((amount, slot) => slot === index ? value : amount) })} />
          ))}
        </div>
      )}
      {checked && months.some(isMissing) && <Message kind="error">Wpisz kwotę w każdym wybranym miesiącu. {invalidAmount}</Message>}
    </>
  );
}
