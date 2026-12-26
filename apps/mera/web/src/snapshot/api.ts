import { client } from "../api/client";
import type { components } from "../api/schema.d";
import { SaveRejected } from "../saves/api";
import { rejectionOf } from "../saves/refusal";

type Schemas = components["schemas"];
export type Snapshot = Schemas["SnapshotOutputBody"];
export type SnapshotEntry = Schemas["SnapshotEntry"];
export type NewSnapshotItem = Schemas["CreateSnapshotItemInputBody"];
/** What the owner changed in what a skarbonka is saved for. Mera keeps the rest as it holds it. */
export type SkarbonkaTargetEdit = Schemas["TargetEditInputBody"];
export type Transaction = Schemas["SnapshotTransaction"];
export type NewTransaction = Schemas["TransactionInputBody"];
export type SetAmount = Schemas["SetAmountInputBody"];
/** What the owner changed in a transaction. Mera keeps the rest as it holds it. */
export type TransactionEdit = Schemas["TransactionEditInputBody"];

const timeout = () => AbortSignal.timeout(8_000);

export async function readSnapshot(month: string, signal: AbortSignal): Promise<Snapshot> {
  const { data } = await client.GET("/months/{month}/snapshot", {
    params: { path: { month } },
    signal: AbortSignal.any([signal, timeout()]),
  });
  if (!data) throw new Error("Could not read the snapshot");
  return data;
}

export type RetirementBlocker = {
  kind: "finished-month" | "balance" | "transaction" | "recorded-contribution" | "contribution-link" | "skarbonka";
  name?: string;
  month: string;
};

export class RetirementBlocked extends SaveRejected {
  constructor(readonly itemId: string, readonly blockers: RetirementBlocker[]) {
    super();
  }
}

function isRetirementBlocker(value: unknown): value is RetirementBlocker {
  return typeof value === "object" && value !== null && "kind" in value && "month" in value;
}

function requireSaved({ response, error }: { response: Response; error?: Schemas["ErrorModel"] }) {
  if (response.status === 409 || response.status === 422) throw rejectionOf(error);
  if (!response.ok) throw new Error("Could not save the snapshot change");
}

export async function addItem(itemId: string, body: NewSnapshotItem, saveId: string) {
  const answer = await client.PUT("/snapshot-items/{itemId}", {
    params: { path: { itemId }, header: { "Idempotency-Key": saveId } }, body, signal: timeout(),
  });
  requireSaved(answer);
}

export async function retireItem(itemId: string, retiredFrom: string, saveId: string) {
  const answer = await client.PUT("/snapshot-items/{itemId}/retirement", {
    params: { path: { itemId }, header: { "Idempotency-Key": saveId } }, body: { retiredFrom }, signal: timeout(),
  });
  const { response, error } = answer;
  const blockers = (error?.errors ?? []).flatMap(({ value }) => isRetirementBlocker(value) ? [value] : []);
  if (response.status === 409 && blockers.length) throw new RetirementBlocked(itemId, blockers);
  requireSaved(answer);
}

export async function setSkarbonkaHoldings(month: string, itemId: string, holdingIds: string[], saveId: string) {
  const answer = await client.PUT("/months/{month}/snapshot/{itemId}/holdings", {
    params: { path: { month, itemId }, header: { "Idempotency-Key": saveId } },
    body: { holdingIds }, signal: timeout(),
  });
  requireSaved(answer);
}

export async function setAmount(month: string, itemId: string, body: SetAmount, saveId: string) {
  const answer = await client.PUT("/months/{month}/snapshot/{itemId}/set-amount", {
    params: { path: { month, itemId }, header: { "Idempotency-Key": saveId } }, body, signal: timeout(),
  });
  requireSaved(answer);
}

export async function addTransaction(itemId: string, transactionId: string, body: NewTransaction, saveId: string) {
  const answer = await client.PUT("/snapshot-items/{itemId}/transactions/{transactionId}", {
    params: { path: { itemId, transactionId }, header: { "Idempotency-Key": saveId } }, body, signal: timeout(),
  });
  requireSaved(answer);
}

export async function editTransaction(itemId: string, transactionId: string, body: TransactionEdit, saveId: string) {
  const answer = await client.PATCH("/snapshot-items/{itemId}/transactions/{transactionId}", {
    params: { path: { itemId, transactionId }, header: { "Idempotency-Key": saveId } }, body, signal: timeout(),
  });
  requireSaved(answer);
}

export async function editContribution(month: string, itemId: string, entryId: string, body: TransactionEdit, saveId: string) {
  const answer = await client.PATCH("/months/{month}/snapshot/{itemId}/contributions/{entryId}", {
    params: { path: { month, itemId, entryId }, header: { "Idempotency-Key": saveId } }, body, signal: timeout(),
  });
  requireSaved(answer);
}

export async function deleteTransaction(itemId: string, transactionId: string, saveId: string) {
  const answer = await client.DELETE("/snapshot-items/{itemId}/transactions/{transactionId}", {
    params: { path: { itemId, transactionId }, header: { "Idempotency-Key": saveId } }, signal: timeout(),
  });
  requireSaved(answer);
}

export async function orderItems(itemIds: string[], saveId: string) {
  const answer = await client.PUT("/snapshot-item-order", {
    params: { header: { "Idempotency-Key": saveId } }, body: { itemIds }, signal: timeout(),
  });
  requireSaved(answer);
}

export async function editSkarbonkaTarget(itemId: string, body: SkarbonkaTargetEdit, saveId: string) {
  const answer = await client.PATCH("/snapshot-items/{itemId}/target", {
    params: { path: { itemId }, header: { "Idempotency-Key": saveId } }, body, signal: timeout(),
  });
  requireSaved(answer);
}

export async function renameItem(itemId: string, name: string, saveId: string) {
  const answer = await client.PUT("/snapshot-items/{itemId}/name", {
    params: { path: { itemId }, header: { "Idempotency-Key": saveId } }, body: { name }, signal: timeout(),
  });
  requireSaved(answer);
}
