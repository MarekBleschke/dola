import { Button, IconButton, LockIcon, Message, MonthPicker, UnlockIcon } from "@marekbleschke/ui";
import { useCallback, useLayoutEffect, useState } from "react";
import type { ReactNode } from "react";
import { displayPLN } from "../amounts/amount";
import { readMonthStatus, setMonthStatus } from "./api";
import type { MonthReview, MonthStatus } from "./api";
import { monthLabel, monthPickerTexts } from "../calendar/calendar";
import { useRead } from "../reads/reads";
import type { SaveReports } from "../saves/report-saves";

type Blocker = NonNullable<MonthStatus["blockers"]>[number];

// The ID of a blocker that is another month is that month.
const blockerTexts: Record<Blocker["kind"], (blocker: Blocker) => string> = {
  "budget-amount": ({ name }) => `Brak kwoty wykonania: ${name}`,
  "missing-balance": ({ name }) => `Brak salda: ${name}`,
  "earlier-month-open": ({ id }) => `Najpierw zamknij wcześniejszy miesiąc: ${monthLabel(id)}`,
  "later-month-finished": ({ id }) => `Najpierw otwórz ponownie późniejszy miesiąc: ${monthLabel(id)}`,
};

// The month's status without what stopped it from being finished.
const withoutObstacles = (status: MonthStatus | undefined) => status?.blockers || status?.coverageReview || status?.uncheckedBalances
  ? { ...status, blockers: undefined, coverageReview: undefined, uncheckedBalances: undefined } : status;

// What the content of a month's screen gets.
export type MonthContentProps = SaveReports & {
  month: string;
  // Nothing in a finished month can be edited.
  isFinished: boolean;
};

type Props = {
  month: string;
  // Another one each time a month is opened, so that the same one is read again too.
  visit: string;
  onMonth: (month: string) => void;
  onBusyChange: (busy: boolean) => void;
  children: (content: MonthContentProps) => ReactNode;
};

// A screen about one month, Budżet or Salda: the month picker and the lock, what stops the
// month from being finished, and the content below them. It stays while the user goes from
// one of the screens to the other, so that the messages do too.
export function MonthScreen({ month, visit, onMonth, onBusyChange, children }: Props) {
  // Another visit reads the same month again.
  const { data, isFailed, retry, refresh, update } = useRead(`status/${month}/${visit}`, (signal) => readMonthStatus(month, signal));
  // What was read before a change that failed may no longer be true.
  const status = isFailed ? undefined : data;
  // The month's status as it was read after a change that Mera didn't make.
  const [unchanged, setUnchanged] = useState<MonthStatus>();
  const [isChanging, setChanging] = useState(false);
  const [isContentBusy, setContentBusy] = useState(false);
  const [isContentHeld, setContentHeld] = useState(false);
  const isFinished = status?.status === "finished";
  const isBusy = isChanging || isContentBusy;
  const isHeld = isContentBusy || isContentHeld;

  // Before the browser goes on, as a tap on the menu first saves the open value.
  useLayoutEffect(() => {
    onBusyChange(isBusy);
    return () => onBusyChange(false);
  }, [isBusy, onBusyChange]);

  const reportContentBusy = useCallback((busy: boolean) => {
    setContentBusy(busy);
    // A change may have dealt with what stopped the month from being finished.
    if (busy) update(withoutObstacles);
  }, [update]);

  async function changeStatus(target: MonthStatus["status"], review?: MonthReview) {
    if (isChanging) return;
    setChanging(true);
    setUnchanged(undefined);
    try {
      const answer = await setMonthStatus(month, target, review);
      update(() => answer);
    } catch {
      // Mera may have changed it all the same. When that can't be read either, isFailed says so.
      const now = await refresh().catch(() => undefined);
      if (now?.status !== target) setUnchanged(now);
    }
    setChanging(false);
  }

  const shortage = status?.coverageReview;
  const unchecked = status?.uncheckedBalances ?? [];

  return (
    <>
      <div className="flex flex-wrap items-center gap-1.5">
        <MonthPicker withArrows value={month} disabled={isHeld || isChanging} onChange={onMonth} texts={monthPickerTexts} />
        {/* It isn't switched off while it changes, as it would lose the focus. */}
        {status && (
          <IconButton kind={isFinished ? "main" : "plain"} label={isFinished ? "Otwórz miesiąc ponownie" : "Zamknij miesiąc"}
            icon={isFinished ? <LockIcon size="large" /> : <UnlockIcon size="large" />} disabled={isHeld}
            onClick={() => { void changeStatus(isFinished ? "open" : "finished"); }} />
        )}
        <span role="status" className="sr-only">{status && (isFinished ? "Miesiąc zamknięty" : "Miesiąc otwarty")}</span>
      </div>
      {!status && !isFailed && <Message kind="status">Sprawdzanie stanu miesiąca…</Message>}
      {isFailed && (
        <Message kind="error" actions={<Button onClick={retry}>Sprawdź stan miesiąca</Button>}>Nie udało się sprawdzić stanu miesiąca.</Message>
      )}
      {status && status === unchanged && <Message kind="error">Nie udało się zmienić stanu miesiąca. Spróbuj ponownie.</Message>}
      {(shortage || unchecked.length > 0) && (
        // Unchecked balances block nothing by themselves.
        <Message kind={shortage ? "error" : "caution"} actions={<>
          <Button disabled={isHeld} onClick={() => {
            void changeStatus("finished", { coverageReviewToken: shortage?.token, uncheckedItemIds: unchecked.length ? unchecked.map(({ id }) => id) : undefined });
          }}>
            {shortage ? "Potwierdź niedobór i zamknij miesiąc" : "Zamknij mimo to"}
          </Button>
          <Button disabled={isChanging} onClick={() => update(withoutObstacles)}>Wróć</Button>
        </>}>
          {shortage && <p>Brakuje {displayPLN(shortage.shortageGrosz)} na skarbonki: {shortage.affectedNames?.join(", ")}.</p>}
          {unchecked.length > 0 && (
            <>
              <p>Salda niesprawdzone w tym miesiącu:</p>
              <ul className="mt-1 list-disc pl-5">{unchecked.map(({ id, name }) => <li key={id}>{name}</li>)}</ul>
              <p className="mt-1">Aby sprawdzić saldo, dotknij jego kwoty w Saldach i wybierz „Saldo się zgadza” albo wpisz właściwą przez „Ustaw kwotę”.</p>
            </>
          )}
        </Message>
      )}
      {!!status?.blockers?.length && (
        <Message kind="error">
          <p>{isFinished ? "Nie można otworzyć tego miesiąca." : "Uzupełnij dane przed zamknięciem miesiąca."}</p>
          <ul className="mt-1 list-disc pl-5">
            {status.blockers.map((blocker) => <li key={`${blocker.kind}/${blocker.id}`}>{blockerTexts[blocker.kind](blocker)}</li>)}
          </ul>
        </Message>
      )}
      {status && (
        // Another month, or the same one finished or reopened, starts again.
        <div key={`${visit}/${status.status}`} inert={isChanging} className="grid grid-cols-[minmax(0,1fr)] gap-4.5">
          {children({ month, isFinished, onBusyChange: reportContentBusy, onHeldChange: setContentHeld })}
        </div>
      )}
    </>
  );
}
