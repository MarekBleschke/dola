import { client } from "../api/client";
import type { components } from "../api/schema.d";
import { rejectionOf } from "../saves/refusal";

type Schemas = components["schemas"];
export type BudgetEntry = Schemas["BudgetEntry"];
export type BudgetRule = Schemas["BudgetRule"];
export type Budget = Schemas["BudgetOutputBody"];
export type NewBudgetEntry = Schemas["CreateBudgetEntryInputBody"];
export type BudgetSuggestion = Schemas["BudgetSuggestion"];

const timeout = () => AbortSignal.timeout(8_000);

export async function readBudget(month: string, signal?: AbortSignal): Promise<Budget> {
  const { data } = await client.GET("/months/{month}/budget", {
    params: { path: { month } },
    signal: signal ? AbortSignal.any([signal, timeout()]) : timeout(),
  });
  if (!data) throw new Error("Could not read the month");
  return data;
}

function requireSaved({ response, error }: { response: Response; error?: Schemas["ErrorModel"] }) {
  if (response.status === 409 || response.status === 422) throw rejectionOf(error);
  if (!response.ok) throw new Error("Could not save the budget change");
}

export async function addBudgetEntry(month: string, entryId: string, body: NewBudgetEntry) {
  const answer = await client.PUT("/months/{month}/budget/{entryId}", {
    params: { path: { month, entryId } }, body, signal: timeout(),
  });
  requireSaved(answer);
}

export async function retireBudgetEntry(month: string, entryId: string) {
  const answer = await client.DELETE("/months/{month}/budget/{entryId}", {
    params: { path: { month, entryId } }, signal: timeout(),
  });
  requireSaved(answer);
}

export async function changeBudgetRule(month: string, entryId: string, body: BudgetRule) {
  const answer = await client.PUT("/months/{month}/budget/{entryId}/rule", {
    params: { path: { month, entryId } }, body, signal: timeout(),
  });
  requireSaved(answer);
}

export async function saveContributionDestination(month: string, entryId: string, destinationId: string | null) {
  const answer = await client.PUT("/months/{month}/budget/{entryId}/destination", {
    params: { path: { month, entryId } }, body: { destinationId }, signal: timeout(),
  });
  requireSaved(answer);
}

export async function overridePlannedAmount(month: string, entryId: string, plannedAmountGrosz: number | null) {
  const answer = await client.PUT("/months/{month}/budget/{entryId}/planned-amount", {
    params: { path: { month, entryId } }, body: { plannedAmountGrosz }, signal: timeout(),
  });
  requireSaved(answer);
}

export async function recordBudgetAmount(month: string, entryId: string, recordedAmountGrosz: number | null, saveId: string) {
  const answer = await client.PUT("/months/{month}/budget/{entryId}/recorded-amount", {
    params: { path: { month, entryId }, header: { "Idempotency-Key": saveId } },
    body: { recordedAmountGrosz }, signal: timeout(),
  });
  requireSaved(answer);
}

export async function confirmSuggestions(month: string, suggestions: BudgetSuggestion[], saveId: string) {
  const answer = await client.PUT("/months/{month}/budget-suggestions", {
    params: { path: { month }, header: { "Idempotency-Key": saveId } }, body: { suggestions }, signal: timeout(),
  });
  requireSaved(answer);
}

export async function orderBudgetEntries(entryIds: string[], saveId: string) {
  const answer = await client.PUT("/budget-entry-order", {
    params: { header: { "Idempotency-Key": saveId } }, body: { entryIds }, signal: timeout(),
  });
  requireSaved(answer);
}

export async function renameBudgetEntry(entryId: string, name: string) {
  const answer = await client.PUT("/budget-entries/{entryId}/name", {
    params: { path: { entryId } }, body: { name }, signal: timeout(),
  });
  requireSaved(answer);
}
