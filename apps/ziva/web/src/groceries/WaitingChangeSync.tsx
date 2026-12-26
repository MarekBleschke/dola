import { useCallback, useEffect, useRef } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { storeWaitingCheck, useGroceryOffline } from "./groceryOffline";
import type { ListId } from "./waitingChanges";
import { askAgainIn, onAskNow, serverReachable } from "../offline/reachability";
import { replayWaitingChanges } from "./waitingChangeReplay";

// Persist before attempting a request. A crash or lost response cannot lose a check.
export function useGroceryChecks(id: ListId) {
  return useMutation({ networkMode: "always", mutationFn: async ({ itemID, checked }: { itemID: number; checked: boolean }) => storeWaitingCheck(id, itemID, checked) });
}

export function WaitingChangeSync() {
  const client = useQueryClient();
  const { changes } = useGroceryOffline();
  const busy = useRef(false);
  const replay = useCallback(async () => {
    if (!navigator.onLine || busy.current) return;
    busy.current = true;
    try { await replayWaitingChanges(client); } finally { busy.current = false; }
  }, [client]);
  useEffect(() => {
    let timer: number | undefined;
    let stopped = false;
    // One chain of attempts: each waits for the one before, then for the interval.
    function next() {
      clearTimeout(timer);
      if (!stopped) timer = window.setTimeout(attempt, askAgainIn());
    }
    function attempt() {
      clearTimeout(timer);
      void replay().finally(next);
    }
    function returned() { if (document.visibilityState === "visible") attempt(); }
    next();
    window.addEventListener("online", attempt);
    document.addEventListener("visibilitychange", returned);
    const unsubscribe = onAskNow(attempt);
    return () => {
      stopped = true;
      clearTimeout(timer);
      window.removeEventListener("online", attempt);
      document.removeEventListener("visibilitychange", returned);
      unsubscribe();
    };
  }, [replay]);
  useEffect(() => { if (serverReachable()) void replay(); }, [changes, replay]);
  return null;
}
