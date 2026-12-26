import type { TypedNumber } from "@marekbleschke/ui";
import { defaultDay, isDay, monthLabel, monthOfDay } from "../calendar/calendar";
import { invalidPositiveAmount, isAmount, negativeDebt, unreadableAmount } from "../amounts/amount";
import type { TypedTexts } from "../editing/typed-texts";
import type { ItemKind } from "./snapshot-popup";
import type { NewTransaction, SetAmount, SnapshotEntry, Transaction, TransactionEdit } from "./api";

export type TransactionKind = "deposit" | "withdrawal" | "transfer" | "set";

const kindNames = { deposit: "Wpłata", withdrawal: "Wypłata", transfer: "Przelew", set: "Ustaw kwotę" };
const debtKindNames = { deposit: "Zwiększenie długu", withdrawal: "Spłata", transfer: "Przelew", set: "Ustaw kwotę" };

export const namesOf = (kind: ItemKind): Record<TransactionKind, string> => kind === "liability" ? debtKindNames : kindNames;

// What the form offers for a new transaction, its first choice first. What has a valuation starts
// with setting it, and nothing else can be recorded for an item without a balance. A transfer needs
// another item, of the entries of the month.
export function kindsFor(entry: SnapshotEntry, entries: SnapshotEntry[]): TransactionKind[] {
  const { item, amountGrosz } = entry;
  if (amountGrosz === null) return ["set"];
  const transfer: TransactionKind[] = othersFor("transfer", entry, entries).length > 0 ? ["transfer"] : [];
  if (item.kind === "investment" || item.kind === "asset") return ["set", "deposit", "withdrawal", ...transfer];
  return [...item.kind === "liability" ? ["withdrawal", "deposit"] as const : ["deposit", "withdrawal"] as const, ...transfer, "set"];
}

const isBacked = ({ item }: SnapshotEntry) => (item.holdingIds ?? []).length > 0;

// The items that a new transaction of this kind can be recorded on too: where a transfer can go,
// or what backs a skarbonka. A backed skarbonka doesn't count in net worth, so money goes from it
// only to another one.
export function othersFor(kind: TransactionKind, entry: SnapshotEntry, entries: SnapshotEntry[]): SnapshotEntry[] {
  return entries.filter((other) => other.item.id !== entry.item.id && other.amountGrosz !== null && (
    kind === "transfer" ? isBacked(other) === isBacked(entry) : kind !== "set" && (entry.item.holdingIds ?? []).includes(other.item.id)));
}

// The other item that the form of a new transaction holds, if any. The only one there is needs no choice.
export function chosenOther({ kind, otherId, isAlsoOnOther }: TransactionDraft, entry: SnapshotEntry, entries: SnapshotEntry[]): SnapshotEntry | undefined {
  if (kind !== "transfer" && !isAlsoOnOther) return undefined;
  const others = othersFor(kind, entry, entries);
  return others.find(({ item }) => item.id === otherId) ?? (others.length === 1 ? others[0] : undefined);
}

// The other item of a pair.
type OtherItem = { name: string; kind: ItemKind };

// Whether a pair moves money between its items. Otherwise it is a skarbonka's transaction that is
// recorded on what backs it too, by the same amount, which a transfer does only with a debt.
export const isTransfer = ({ amountGrosz, pair }: Transaction, kind: ItemKind, other: OtherItem | undefined) =>
  pair !== undefined && (pair.amountGrosz !== amountGrosz || kind === "liability" || other?.kind === "liability");

// What the list calls a transaction, and what it says under it.
export function transactionTexts(transaction: Transaction, kind: ItemKind, other?: OtherItem): { name: string; detail: string } {
  const { day, amountGrosz, description, isOpening, contribution } = transaction;
  const isMoved = isTransfer(transaction, kind, other);
  // Money that leaves a debt makes it larger.
  const isOut = amountGrosz < 0 !== (kind === "liability");
  const type = isOpening ? "Saldo początkowe" : contribution ? "Budżet"
    : isMoved ? `Przelew ${isOut ? "na" : "z"}: ${other?.name ?? "–"}` : namesOf(kind)[amountGrosz < 0 ? "withdrawal" : "deposit"];
  const name = description || contribution?.entryName || type;
  return { name, detail: [dayFormat.format(new Date(day)), name !== type && type, other && !isMoved && `także: ${other.name}`].filter(Boolean).join(" · ") };
}

const dayFormat = new Intl.DateTimeFormat("pl-PL", { day: "numeric", month: "long", timeZone: "UTC" });

// What the form of a transaction holds. The amount of a deposit or a withdrawal has no sign.
export type TransactionDraft = {
  id: string; kind: TransactionKind; amount: TypedNumber; day: string; description: string;
  // For a new one, the chosen item of a transfer or of what backs a skarbonka, and whether a
  // skarbonka's transaction is recorded there too.
  otherId?: string; isAlsoOnOther?: boolean;
  // By field: "amount".
  typed: TypedTexts;
  // The transaction being edited, as the form opened with it. A new one has none.
  opened?: Transaction;
};

// It keeps its ID when it is sent again, so that Mera never counts it twice.
export const newDraft = (entry: SnapshotEntry, month: string, today: string): TransactionDraft => ({
  id: crypto.randomUUID(), kind: kindsFor(entry, [])[0] ?? "set", amount: null, day: defaultDay(month, today), description: "", typed: {},
});

// Sets the balance to what it is already, which only marks it as checked.
export const asItIs = (balanceGrosz: number, month: string, today: string): SetAmount => ({
  transactionId: crypto.randomUUID(), balanceGrosz, day: defaultDay(month, today), description: "",
});

// Whether the amount is typed with its sign, and can be zero: an opening transaction, and a
// contribution, as Budżet takes any amount.
const hasSign = (opened?: Transaction) => opened !== undefined && (opened.isOpening || opened.contribution !== undefined);

const signed = ({ kind, amount, opened }: TransactionDraft) =>
  typeof amount !== "number" ? undefined : !hasSign(opened) && kind === "withdrawal" ? -amount : amount;

// What the user changed in the transaction being edited. The rest isn't sent, or it would undo
// what another device changed meanwhile.
export function editedIn(draft: TransactionDraft): TransactionEdit {
  const { opened, day } = draft;
  if (!opened) return {};
  const amountGrosz = signed(draft);
  const description = draft.description.trim();
  return {
    ...amountGrosz !== undefined && amountGrosz !== opened.amountGrosz && { amountGrosz },
    ...day !== opened.day && { day },
    ...description !== opened.description && { description },
  };
}

// The form of a transaction in the list. kept is an edit of it that Mera hasn't saved: what the
// user changed in it stays, over what Mera holds now.
export function editDraft(transaction: Transaction, kept?: TransactionDraft): TransactionDraft {
  const { amountGrosz, day, description } = { ...transaction, ...kept && editedIn(kept) };
  return {
    id: transaction.id, typed: {}, opened: transaction, day, description, kind: amountGrosz < 0 ? "withdrawal" : "deposit",
    amount: hasSign(transaction) ? amountGrosz : Math.abs(amountGrosz),
  };
}

// What is wrong with each field, if anything.
export function problemsOf({ kind, amount, day, opened }: TransactionDraft, itemKind: ItemKind, month: string): { amount?: string; day?: string } {
  const problems: { amount?: string; day?: string } = {};
  if (kind === "set" || hasSign(opened)) {
    if (typeof amount !== "number") problems.amount = unreadableAmount;
    else if (itemKind === "liability" && amount < 0) problems.amount = negativeDebt;
  } else if (!isAmount(amount) || amount === 0) problems.amount = invalidPositiveAmount;
  if (!isDay(day)) problems.day = "Podaj dzień.";
  else if (opened?.contribution && monthOfDay(day) !== month) problems.day = `Podaj dzień w miesiącu: ${monthLabel(month)}.`;
  else if (kind === "set" && monthOfDay(day) > month) problems.day = `Podaj dzień nie późniejszy niż ${monthLabel(month)}.`;
  return problems;
}

// What to send for a new transaction without problems, of an item of the kind. otherItemId is the
// item that it is recorded on too.
export function transactionFrom(draft: TransactionDraft, itemKind: ItemKind, otherItemId?: string): { set: SetAmount } | { add: NewTransaction } {
  const { id, kind, day } = draft;
  const amount = signed(draft) ?? 0;
  // Money that leaves a debt makes it larger.
  const grosz = kind === "transfer" && itemKind !== "liability" ? -amount : amount;
  const description = draft.description.trim();
  return kind === "set" ? { set: { transactionId: id, balanceGrosz: grosz, day, description } } : { add: { amountGrosz: grosz, day, description, ...otherItemId !== undefined && { otherItemId } } };
}
