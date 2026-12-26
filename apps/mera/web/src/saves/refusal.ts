import type { components } from "../api/schema.d";
import { monthLabel } from "../calendar/calendar";
import { SaveRejected } from "./api";

// Why Mera refused a change that moves a balance, and what to do. The month is the one that Mera
// names, such as the one to open first.
const reasons: Record<string, (month: string) => string> = {
  "month-finished": (month) => `Ta zmiana dotyczy zamkniętego miesiąca. Najpierw otwórz ponownie: ${month}.`,
  "debt-below-zero": (month) => `Saldo zobowiązania spadłoby poniżej zera: ${month}. Sprawdź kwotę i dzień.`,
  "no-balance": () => "Pozycja nie ma jeszcze salda. Najpierw użyj „Ustaw kwotę”.",
  "before-opening": (month) => `Saldo tej pozycji zaczyna się później: ${month}. Wybierz dzień od tego miesiąca albo przenieś wcześniej saldo początkowe.`,
  "opening-needed": (month) => `Saldo początkowe jest potrzebne innym transakcjom: ${month}. Najpierw przenieś je lub usuń.`,
  "deleted-with-balance": (month) => `Pozycja jest usunięta od: ${month}. Ta zmiana zostawiłaby w niej saldo inne niż zero. Popraw kwotę albo użyj innej pozycji.`,
  "contribution-before-opening": (month) => `Saldo tej pozycji zaczyna się później: ${month}. Najpierw przenieś w Saldach jej saldo początkowe na wcześniejszy miesiąc.`,
  "pair-not-allowed": (month) => `W tym miesiącu nie można połączyć tych pozycji jedną transakcją: ${month}. Wybierz inną pozycję lub inny dzień.`,
};

// The error for a refused change, with the reason as its message when Mera gives one.
export function rejectionOf(problem: Pick<components["schemas"]["ErrorModel"], "errors"> | undefined): SaveRejected {
  for (const { value } of problem?.errors ?? []) {
    if (typeof value !== "object" || value === null || !("reason" in value) || typeof value.reason !== "string") continue;
    const month = "month" in value && typeof value.month === "string" ? monthLabel(value.month) : "";
    const reason = reasons[value.reason]?.(month);
    // The item can be another one than what the user changes: the other one of a pair, or that of an
    // entry of Budżet.
    return new SaveRejected(reason && "item" in value && typeof value.item === "string" ? `${value.item}: ${reason}` : reason);
  }
  return new SaveRejected();
}
