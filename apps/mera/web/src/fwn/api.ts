import { client } from "../api/client";
import type { components } from "../api/schema.d";
import { SaveRejected } from "../saves/api";

type Schemas = components["schemas"];
export type FWNPlan = Schemas["FwnOutputBody"];
export type FWNExpense = Schemas["FwnExpense"];
export type NewFWNExpense = Schemas["AddFWNExpenseInputBody"];
export type FWNKind = NewFWNExpense["kind"];

const timeout = () => AbortSignal.timeout(8_000);

export async function readFWN(year: number, signal: AbortSignal): Promise<FWNPlan> {
  const { data } = await client.GET("/fwn/{year}", {
    params: { path: { year } }, signal: AbortSignal.any([signal, timeout()]),
  });
  if (!data) throw new Error("Nie udało się odczytać planu FWN");
  return data;
}

// Throws unless Mera saved the change: SaveRejected when it refused it.
function requireSaved({ response }: { response: Response }, failure = "Nie udało się zapisać planu FWN") {
  if (response.status === 409 || response.status === 422) throw new SaveRejected();
  if (!response.ok) throw new Error(failure);
}

const expensePath = (year: number, expenseId: string, saveId: string) =>
  ({ path: { year, expenseId }, header: { "Idempotency-Key": saveId } });

export async function addFWNExpense(year: number, expenseId: string, expense: NewFWNExpense, saveId: string) {
  requireSaved(await client.PUT("/fwn/{year}/expenses/{expenseId}", {
    params: expensePath(year, expenseId, saveId), body: expense, signal: timeout(),
  }));
}

export async function renameFWNExpense(year: number, expenseId: string, name: string, saveId: string) {
  requireSaved(await client.PUT("/fwn/{year}/expenses/{expenseId}/name", {
    params: expensePath(year, expenseId, saveId), body: { name }, signal: timeout(),
  }));
}

export async function setFWNExpenseAmount(year: number, expenseId: string, amountGrosz: number, saveId: string) {
  requireSaved(await client.PUT("/fwn/{year}/expenses/{expenseId}/amount", {
    params: expensePath(year, expenseId, saveId), body: { amountGrosz }, signal: timeout(),
  }));
}

export async function deleteFWNExpense(year: number, expenseId: string, saveId: string) {
  requireSaved(await client.DELETE("/fwn/{year}/expenses/{expenseId}", {
    params: expensePath(year, expenseId, saveId), signal: timeout(),
  }));
}

export async function orderFWNExpenses(year: number, expenseIds: string[], saveId: string) {
  requireSaved(await client.PUT("/fwn/{year}/expense-order", {
    params: { path: { year }, header: { "Idempotency-Key": saveId } }, body: { expenseIds }, signal: timeout(),
  }));
}

export async function copyFWNRecurring(year: number, sourceYear: number, saveId: string) {
  requireSaved(await client.POST("/fwn/{year}/copy-recurring/{sourceYear}", {
    params: { path: { year, sourceYear }, header: { "Idempotency-Key": saveId } }, signal: timeout(),
  }), "Nie udało się skopiować kosztów cyklicznych");
}
