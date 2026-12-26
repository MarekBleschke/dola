import { replaceEqualDeep, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect } from "react";
import type { Middleware } from "openapi-fetch";
import { serviceWorkerReady } from "../pwa";
import { noteGroceryRead, groceryUnavailable, useGroceryOffline } from "./groceryOffline";
import type { components } from "../api/schema";
import { api } from "../api/client";
import { askAgainIn } from "../offline/reachability";
import { ApiError } from "../api/errors";
import { fetchPlans, fetchPlanView, plansKey, planViewKey } from "../plans/planData";
import { recipeGroceriesQuery } from "../recipes/recipeGroceries";
import { shownGroceryLists } from "./shownGroceryList";
import type { ListId } from "./waitingChanges";

export const groceryListsKey = ["grocery-lists"];
export const groceryListKey = (id: ListId) => ["grocery-list", id];

export type GroceryRead<T> = {
  data: T;
  source: "server" | "offline";
  savedAt?: string;
};

// A list version is an RFC 3339 time with up to nine fraction digits. The server
// can advance it by a single nanosecond, which a Date cannot hold, so the whole
// seconds and the nanoseconds are compared apart.
function versionParts(version: string): [number, number] {
  const match = /^([^.]*T\d\d:\d\d:\d\d)(?:\.(\d+))?(.*)$/.exec(version);
  if (!match) return [Date.parse(version), 0];
  const [, whole = "", fraction = "", zone = ""] = match;
  return [Date.parse(whole + zone), Number(fraction.padEnd(9, "0").slice(0, 9))];
}
export function isOlderVersion(version: string, than: string) {
  const [seconds, nanos] = versionParts(version);
  const [otherSeconds, otherNanos] = versionParts(than);
  return seconds < otherSeconds || (seconds === otherSeconds && nanos < otherNanos);
}
// The version only ever increases, so a read older than the list already held is
// a late answer or an older offline copy and is ignored, wherever it came from.
export function keepNewerGroceryList(held: unknown, next: unknown) {
  const previous = held as GroceryRead<GroceryList> | undefined;
  const incoming = next as GroceryRead<GroceryList>;
  const heldVersion = previous?.data.version;
  const nextVersion = incoming.data.version;
  if (typeof heldVersion === "string" && typeof nextVersion === "string") {
    if (isOlderVersion(nextVersion, heldVersion)) return held;
    // Two copies of the same version can have been saved at different times.
    // Keep the most recent saved time for the version already on the device.
    if (previous?.savedAt
      && !isOlderVersion(heldVersion, nextVersion)
      && (!incoming.savedAt || incoming.savedAt < previous.savedAt)) return held;
  }
  return replaceEqualDeep(held, next);
}

type ReadResponse<T> = { data?: T; error?: components["schemas"]["ErrorModel"]; response: Response };

async function readGroceries<T>(request: (middleware: Middleware[]) => Promise<ReadResponse<T>>): Promise<GroceryRead<T>> {
  await serviceWorkerReady;
  let arrivedAt: string | undefined;
  const { data, error, response } = await request([{
    onResponse: () => { arrivedAt = new Date().toISOString(); },
  }]).catch((error: unknown) => { groceryUnavailable(); throw error; });
  const stampedAt = response.headers.get("X-Ziva-Fetched-At") ?? undefined;
  const fromOfflineCopy = noteGroceryRead(response, stampedAt);
  if (!response.ok && !fromOfflineCopy) {
    if (response.status >= 500) groceryUnavailable();
    throw new ApiError(response.status, error ?? {});
  }
  if (!response.ok || data === undefined) throw new Error("The grocery read returned no data.");
  return { data, source: fromOfflineCopy ? "offline" : "server", savedAt: stampedAt ?? (fromOfflineCopy ? undefined : arrivedAt) };
}

type MissingList = { id: ListId; serverId: ListId };
const missingListsStorageKey = "grocery-missing-lists-v1";

function restoreMissingLists(): MissingList[] {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(missingListsStorageKey) ?? "[]");
    return Array.isArray(stored) ? stored.filter((entry: unknown): entry is MissingList =>
      typeof entry === "object" && entry !== null && "id" in entry && "serverId" in entry
      && (typeof entry.id === "number" || typeof entry.id === "string")
      && (typeof entry.serverId === "number" || typeof entry.serverId === "string")) : [];
  } catch { return []; }
}

let missingLists = restoreMissingLists();

function saveMissingLists(lists: MissingList[]) {
  missingLists = lists;
  try { localStorage.setItem(missingListsStorageKey, JSON.stringify(lists)); }
  catch { /* The device can still hide these lists until it reloads. */ }
}

function matchesMissingList(list: GroceryListSummary, missing: MissingList) {
  return list.id === missing.serverId || list.key === missing.id;
}

export function withoutMissingGroceryLists(summaries: GroceryListSummary[] | null) {
  return summaries && missingLists.length
    ? summaries.filter((list) => !missingLists.some((missing) => matchesMissingList(list, missing)))
    : summaries;
}

// Apply this when the picker accepts a read, in case replay confirmed a 404
// after the read returned but before the picker could use it.
export function acceptGroceryLists(held: unknown, next: unknown) {
  // Query observers also share selected values, which are already filtered.
  if (typeof next !== "object" || next === null || !("data" in next)) return replaceEqualDeep(held, next);
  const read = next as GroceryRead<GroceryListSummary[] | null>;
  return replaceEqualDeep(held, { ...read, data: withoutMissingGroceryLists(read.data) });
}

export function markGroceryListMissing(id: ListId, serverId: ListId) {
  // Keep the 404 across launches, independently of the worker and saved reads.
  saveMissingLists([...missingLists.filter((missing) => missing.serverId !== serverId), { id, serverId }]);
}

export async function readGroceryLists(signal?: AbortSignal) {
  const missingBeforeRead = missingLists;
  const read = await readGroceries<GroceryListSummary[] | null>((middleware) => api.GET("/grocery-lists", { signal, middleware }));
  const summaries = read.data;
  if (read.source === "server" && summaries && missingBeforeRead.length) {
    // A read already in flight when the 404 arrived cannot restore that list.
    const stillMissing = missingLists.filter((missing) => !missingBeforeRead.includes(missing)
      || !summaries.some((list) => matchesMissingList(list, missing)));
    if (stillMissing.length !== missingLists.length) saveMissingLists(stillMissing);
  }
  return read;
}

// The device overlays its waiting changes on this copy (see shownGroceryList.ts).
export async function readGroceryList(id: ListId, signal?: AbortSignal) {
  const read = await readGroceries<GroceryList>((middleware) => api.GET("/grocery-lists/{id}", { params: { path: { id: String(id) } }, signal, middleware }));
  if (!read.data) throw new Error("The grocery list read returned no list.");
  return read;
}

// The lists show as soon as they arrive, as the device shows them: with waiting
// renames and without lists deleted on the device. Every document is then read
// behind them, so unopened lists open at once and remain available offline. So
// is every plan's view, and every recipe's groceries, so that any plan or recipe
// can later be added to a list offline.
export function useGroceryLists() {
  const client = useQueryClient();
  const { unavailable, changes } = useGroceryOffline();
  const select = useCallback((read: GroceryRead<GroceryListSummary[] | null>) => shownGroceryLists(read.data ?? [], changes), [changes]);
  const lists = useQuery({ queryKey: groceryListsKey, queryFn: () => readGroceryLists(), select, networkMode: "always", refetchOnReconnect: "always", refetchInterval: unavailable ? askAgainIn : false });
  const plans = useQuery({ queryKey: plansKey, queryFn: fetchPlans });
  useEffect(() => { void client.prefetchQuery(recipeGroceriesQuery); }, [client]);
  useEffect(() => {
    // A list created on the device and not saved yet has no server copy to read.
    for (const list of lists.data ?? []) {
      if (list.notSavedYet) continue;
      void client.prefetchQuery({ queryKey: groceryListKey(list.id), queryFn: () => readGroceryList(list.id), retry: false, networkMode: "always" });
    }
  }, [client, lists.data]);
  useEffect(() => {
    for (const plan of plans.data ?? []) {
      // Read through the worker, so that it keeps a copy, and offline too: the
      // worker answers from that copy, and a paused read would hold up the plan picker.
      void client.prefetchQuery({ queryKey: planViewKey(plan.id), queryFn: async () => { await serviceWorkerReady; return fetchPlanView(plan.id); }, retry: false, networkMode: "always" });
    }
  }, [client, plans.data]);
  return lists;
}
export async function createGroceryList(input: { name?: string; planId?: number; key?: string } = {}, signal?: AbortSignal) {
  const { data, error, response } = await api.POST("/grocery-lists", { body: input, signal });
  if (error || !response.ok) throw new ApiError(response.status, error ?? {});
  return data;
}
// With a key, sending the same rename again leaves the list as it is.
export async function renameGroceryList(id: ListId, name: string, key?: string, signal?: AbortSignal) {
  const { data, error, response } = await api.PATCH("/grocery-lists/{id}", { params: { path: { id: String(id) } }, body: { name, ...(key ? { key } : {}) }, signal });
  if (error || !response.ok) throw new ApiError(response.status, error ?? {});
  return data;
}
// With a key, deleting a list that is already gone succeeds.
export async function deleteGroceryList(id: ListId, key?: string, signal?: AbortSignal) {
  const { error, response } = await api.DELETE("/grocery-lists/{id}", { params: { path: { id: String(id) }, ...(key ? { query: { key } } : {}) }, signal });
  if (error || !response.ok) throw new ApiError(response.status, error ?? {});
}

export type GroceryList = components["schemas"]["GroceryList"];
export type GroceryListSummary = components["schemas"]["GroceryListSummary"];
// A check with checkedAt is placed in the cart by that time; without it the
// server's time is used.
export async function setGroceryChecks(id: ListId, checks: components["schemas"]["GroceryCheck"][], signal?: AbortSignal) {
  const { data, error, response } = await api.PUT("/grocery-lists/{id}/checks", { params: { path: { id: String(id) } }, body: { checks }, signal });
  if (error || !response.ok) throw new ApiError(response.status, error ?? {});
  return data;
}

// The name, amount and unit of a grocery item as the row editor saves them.
export type GroceryItemEdit = { name: string; amount?: number; unit?: string };
export type GroceryAdd = components["schemas"]["GroceryAdd"];
// With a key, sending the same add again never adds it twice. Checked creates
// the items already in the cart.
export async function addGroceryItems(id: ListId, add: GroceryAdd, signal?: AbortSignal) {
  const { data, error, response } = await api.POST("/grocery-lists/{id}/items", { params: { path: { id: String(id) } }, body: add, signal });
  if (error || !response.ok) throw new ApiError(response.status, error ?? {});
  return data;
}
// A keyed partial edit, as the device sends a waiting edit.
export async function changeGroceryItem(id: ListId, body: components["schemas"]["GroceryItemChange"], signal?: AbortSignal) {
  const { data, error, response } = await api.POST("/grocery-lists/{id}/item-changes", { params: { path: { id: String(id) } }, body, signal });
  if (error || !response.ok) throw new ApiError(response.status, error ?? {});
  return data;
}
// With a key, sending the same removal again removes nothing more, and an item
// already gone is no error.
// With an add key, the item is the one the add with that key brought in, and
// its id is ignored.
export async function removeGroceryItem(id: ListId, item: components["schemas"]["GroceryItemRef"], key?: string, signal?: AbortSignal) {
  const { addKey } = item;
  const { data, error, response } = await api.DELETE("/grocery-lists/{id}/items/{itemId}", { params: { path: { id: String(id), itemId: item.id ?? 0 }, query: { ...(key ? { key } : {}), ...(addKey ? { addKey } : {}) } }, signal });
  if (error || !response.ok) throw new ApiError(response.status, error ?? {});
  return data;
}
// Undoes a removal by its undo token or, for a waiting removal, by its key.
export async function undoGroceryRemoval(id: ListId, undo: components["schemas"]["GroceryUndo"], signal?: AbortSignal) {
  const { data, error, response } = await api.POST("/grocery-lists/{id}/undo", { params: { path: { id: String(id) } }, body: undo, signal });
  if (error || !response.ok) throw new ApiError(response.status, error ?? {});
  return data;
}

// Sends a plan or recipe added on the device as the items it showed (see waitingPlanAdd.ts).
export async function addPlanItemsToGroceryList(id: ListId, add: components["schemas"]["GroceryPlanItems"], signal?: AbortSignal) {
  const { data, error, response } = await api.POST("/grocery-lists/{id}/plan-items", { params: { path: { id: String(id) } }, body: add, signal });
  if (error || !response.ok) throw new ApiError(response.status, error ?? {});
  return data;
}

export async function moveGroceryItems(id: ListId, move: components["schemas"]["GroceryMove"], signal?: AbortSignal) {
  const { data, error, response } = await api.POST("/grocery-lists/{id}/moves", { params: { path: { id: String(id) } }, body: move, signal });
  if (error || !response.ok) throw new ApiError(response.status, error ?? {});
  return data;
}
export async function previewGroceryItems(id: ListId, text: string) {
  const { data, error, response } = await api.POST("/grocery-lists/{id}/items/preview", { params: { path: { id: String(id) } }, body: { text } });
  if (error) throw new ApiError(response.status, error);
  return data ?? [];
}
