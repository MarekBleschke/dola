import type { Bill } from "./api";

// How an opłata is paid, and from which Salda account or skarbonka.

export type PaymentMethod = Bill["paymentMethod"];

// In the order the popup offers them.
export const paymentMethods: Record<PaymentMethod, string> = {
  automatic: "Płatność automatyczna",
  manual: "Przelew ręczny",
};

export type LinkOption = { id: string; name: string };

export const closedNote = " (zamknięte)";

// The accounts and skarbonki an opłata can name: the active ones, and the one it links to when
// they lack it, because it is retired or Salda couldn't be read.
export function linkChoices(links: LinkOption[], bill?: Bill): LinkOption[] {
  if (!bill?.linkedItemId || !bill.linkedItemName || links.some(({ id }) => id === bill.linkedItemId)) return links;
  return [...links, { id: bill.linkedItemId, name: `${bill.linkedItemName}${bill.linkedItemRetired ? closedNote : ""}` }];
}
