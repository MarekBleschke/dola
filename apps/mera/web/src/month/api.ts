import { client } from "../api/client";
import type { components } from "../api/schema.d";

export type MonthStatus = components["schemas"]["MonthStatus"];

const timeout = () => AbortSignal.timeout(8_000);

export async function readMonthStatus(month: string, signal: AbortSignal): Promise<MonthStatus> {
  const { data } = await client.GET("/months/{month}/status", {
    params: { path: { month } },
    signal: AbortSignal.any([signal, timeout()]),
  });
  if (!data) throw new Error("Could not read the month status");
  return data;
}

/** What the owner saw and accepts when finishing a month. */
export type MonthReview = Pick<components["schemas"]["MonthStatusInputBody"], "coverageReviewToken" | "uncheckedItemIds">;

export async function setMonthStatus(month: string, status: MonthStatus["status"], review?: MonthReview): Promise<MonthStatus> {
  const { data, error, response } = await client.PUT("/months/{month}/status", {
    params: { path: { month } }, body: { status, ...review }, signal: timeout(),
  });
  if (data) return data;
  if (response.status === 409 && error && ("blockers" in error || "coverageReview" in error || "uncheckedBalances" in error)) return error;
  throw new Error("Could not change the month status");
}
