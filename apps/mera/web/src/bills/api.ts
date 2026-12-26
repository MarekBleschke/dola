import { client } from "../api/client";
import type { components } from "../api/schema.d";
import { SaveRejected } from "../saves/api";

type Schemas = components["schemas"];
export type Bills = Schemas["BillsOutputBody"];
export type Bill = Schemas["Bill"];
export type BillCharge = Schemas["BillCharge"];
export type WeeklySchedule = Schemas["WeeklySchedule"];
/** What the owner sets on an opłata. */
export type BillPlan = Omit<Schemas["AddBillInputBody"], "id">;

const timeout = () => AbortSignal.timeout(8_000);

export async function readBills(month: string, signal: AbortSignal): Promise<Bills> {
  const { data } = await client.GET("/bills", { params: { query: { month } }, signal: AbortSignal.any([signal, timeout()]) });
  if (!data) throw new Error("Nie udało się odczytać opłat");
  return data;
}

// Throws unless Mera saved the change: SaveRejected when it refused it.
function requireSaved({ response }: { response: Response }) {
  if (response.status === 409 || response.status === 422) throw new SaveRejected();
  if (!response.ok) throw new Error("Nie udało się zapisać opłat");
}

const saveHeader = (saveId: string) => ({ "Idempotency-Key": saveId });

export async function addBill(id: string, plan: BillPlan, saveId: string) {
  requireSaved(await client.POST("/bills", {
    params: { header: saveHeader(saveId) }, body: { id, ...plan }, signal: timeout(),
  }));
}

export async function deleteBill(billId: string, saveId: string) {
  requireSaved(await client.DELETE("/bills/{billId}", {
    params: { path: { billId }, header: saveHeader(saveId) }, signal: timeout(),
  }));
}

export async function changeBill(billId: string, plan: BillPlan, saveId: string) {
  requireSaved(await client.PUT("/bills/{billId}", {
    params: { path: { billId }, header: saveHeader(saveId) }, body: plan, signal: timeout(),
  }));
}

export async function orderBills(itemIds: string[], saveId: string) {
  requireSaved(await client.PUT("/bill-order", {
    params: { header: saveHeader(saveId) }, body: { itemIds }, signal: timeout(),
  }));
}
