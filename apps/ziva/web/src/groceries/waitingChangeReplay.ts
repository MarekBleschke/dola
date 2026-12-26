import type { QueryClient } from "@tanstack/react-query";
import { ApiError, isApiError } from "../api/errors";
import { acknowledgeWaitingChanges, discardWaitingChanges, groceryUnavailable, noteSending, refuseWaitingChange, sendingKeys, waitingChanges } from "./groceryOffline";
import { addGroceryItems, addPlanItemsToGroceryList, changeGroceryItem, createGroceryList, deleteGroceryList, groceryListKey, groceryListsKey, markGroceryListMissing, moveGroceryItems, readGroceryList, removeGroceryItem, renameGroceryList, undoGroceryRemoval, setGroceryChecks, withoutMissingGroceryLists, type GroceryListSummary, type GroceryRead } from "./groceryLists";
import { listIdOf, sendingSteps, type ListId, type SendingStep, type WaitingChange } from "./waitingChanges";

export async function replayWaitingChanges(client: QueryClient) {
  for (const key of Object.keys(waitingChanges())) {
    if (!(await replayList(client, listIdOf(key)))) return;
  }
}

const emptyQueue: WaitingChange[] = [];

async function replayList(client: QueryClient, id: ListId) {
  let queue = waitingChanges()[id] ?? emptyQueue;
  let steps = sendingSteps(queue, sendingKeys());
  const [first] = steps;
  if (!first) return true;
  const remainingKeys = new Set(steps.flatMap((step) => step.changes.map((change) => change.key)));
  const sent: WaitingChange[] = [];
  let savedAs: number | undefined;
  try {
    // A list created on the device has no server copy until creation is sent.
    if (first.kind !== "create") {
      const before = await readForReplay(id);
      if (before.source !== "server") return false;
    }
    while (steps.length > 0) {
      const current = waitingChanges()[id] ?? emptyQueue;
      if (current !== queue) {
        const before = queue.filter((change) => remainingKeys.has(change.key));
        const after = current.filter((change) => remainingKeys.has(change.key));
        if (before.length !== after.length || before.some((change, index) => change !== after[index])) {
          // Rebuild in queue order, with add references from the entire queue
          // including adds already sent. New keys wait for the next attempt.
          steps = sendingSteps(current, sendingKeys(), remainingKeys);
        }
        queue = current;
      }
      const step = steps.shift();
      if (!step) break;
      const keys = step.changes.map((change) => change.key);
      for (const key of keys) remainingKeys.delete(key);
      // No async work may come between revalidation, persistence and dispatch.
      // Once the keys are durable, Undo must send a keyed undo.
      noteSending(keys);
      try {
        if (step.kind === "create") {
          const created = await withReplayTimeout((signal) => createGroceryList(step.create, signal));
          savedAs = created.id;
        } else {
          await withReplayTimeout((signal) => send(id, step, signal));
        }
        sent.push(...step.changes);
      } catch (failure) {
        if (!(failure instanceof ApiError && failure.status === 422)) throw failure;
        for (const key of keys) refuseWaitingChange(id, key, failure.message);
        if (step.kind === "create") return true;
      }
    }
    // Snapshotted writes use the list key through creation. Read by the
    // server's id so the worker keeps a copy, then hand off what still waits.
    const confirmation = await readForReplay(savedAs ?? id);
    // Only this response can confirm the writes that preceded it. Shared
    // reachability still drives retries and can change while the read is held.
    if (confirmation.source !== "server") return false;
    client.setQueryData(groceryListKey(confirmation.data.id), confirmation);
    acknowledgeWaitingChanges(id, sent, confirmation.data);
    void client.invalidateQueries({ queryKey: groceryListsKey });
  } catch (failure) {
    if (!isApiError(failure, 404)) {
      groceryUnavailable();
      return false;
    }
    // A confirmed missing list can have a keyed queue and a numeric summary.
    const serverId = savedAs ?? id;
    markGroceryListMissing(id, serverId);
    client.setQueryData<GroceryRead<GroceryListSummary[] | null>>(groceryListsKey, (read) => read
      ? { ...read, data: withoutMissingGroceryLists(read.data) }
      : undefined);
    discardWaitingChanges(id);
    if (serverId !== id) discardWaitingChanges(serverId);
    void client.invalidateQueries({ queryKey: groceryListKey(id) });
    if (serverId !== id) void client.invalidateQueries({ queryKey: groceryListKey(serverId) });
    void client.invalidateQueries({ queryKey: groceryListsKey });
  }
  return true;
}

function readForReplay(id: ListId) {
  return withReplayTimeout((signal) => readGroceryList(id, signal));
}

// A stalled request must not hold up later changes. The service worker falls
// back to its offline copy of a read sooner.
const timeLimitMs = 10_000;
async function withReplayTimeout<T>(request: (signal: AbortSignal) => Promise<T>) {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), timeLimitMs);
  try { return await request(controller.signal); } finally { clearTimeout(timer); }
}

function send(id: ListId, step: Exclude<SendingStep, { kind: "create" }>, signal: AbortSignal): Promise<unknown> {
  switch (step.kind) {
    case "checks": return setGroceryChecks(id, step.checks, signal);
    case "add": return addGroceryItems(id, step.add, signal);
    case "edit": return changeGroceryItem(id, step.edit, signal);
    case "plan": return addPlanItemsToGroceryList(id, step.add, signal);
    case "move": return moveGroceryItems(id, step.move, signal);
    case "remove": return removeGroceryItem(id, step.item, step.key, signal);
    case "undo": return undoGroceryRemoval(id, step.undo, signal);
    case "rename": return renameGroceryList(id, step.name, step.key, signal);
    case "delete": return deleteGroceryList(id, step.key, signal);
  }
}
