import { Button } from "@marekbleschke/ui";
import { useLocation } from "react-router";
import { useGroceryOffline, useWaitingCounts } from "../groceries/groceryOffline";
import { WaitingChangeSync } from "../groceries/WaitingChangeSync";
import { useIsFetching, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSyncExternalStore } from "react";
import { currentPlanViewKey, fetchCurrentPlanView } from "../plans/currentPlan";
import { askAgainIn, askNow } from "./reachability";

function subscribe(listener: () => void) {
  window.addEventListener("online", listener);
  window.addEventListener("offline", listener);
  return () => {
    window.removeEventListener("online", listener);
    window.removeEventListener("offline", listener);
  };
}

// A connected device can still be unable to reach the server (for example when
// Tailscale disconnects). A cache fallback is therefore also an offline signal.
// Such a server returns without a network event, and this read is never
// remounted by navigation, so it keeps asking until the server answers, less
// often the longer it has been unreachable.
export function useOfflineStatus() {
  const online = useSyncExternalStore(subscribe, () => navigator.onLine);
  const current = useQuery({ queryKey: currentPlanViewKey, queryFn: fetchCurrentPlanView, networkMode: "always", refetchOnReconnect: "always", refetchOnMount: false, refetchInterval: (query) => query.state.data?.fromCache || query.state.status === "error" ? askAgainIn() : false });
  const groceries = useGroceryOffline();
  const { pathname } = useLocation();
  const groceryPage = pathname === "/" || pathname.startsWith("/groceries");
  const offline = !online || (groceryPage ? groceries.unavailable : current.data?.fromCache === true || current.isError);
  return { offline, fetchedAt: groceryPage ? groceries.fetchedAt : current.data?.fetchedAt, reason: offline ? "Editing needs the server." : undefined };
}

// Shown wherever the number of waiting changes is.
export function waitingLabel(count: number) {
  return `${count} ${count === 1 ? "change" : "changes"} waiting`;
}

// A time from today shows alone; one from an earlier day also shows its date.
// Used for "Last loaded" and "Saved on this device".
export function formatRecentTime(at: string) {
  const when = new Date(at);
  const time = { hour: "2-digit", minute: "2-digit" } as const;
  if (when.toDateString() === new Date().toDateString()) return when.toLocaleTimeString(undefined, time);
  return when.toLocaleString(undefined, { day: "numeric", month: "short", ...time });
}

export function OfflineStrip() {
  const { offline, fetchedAt } = useOfflineStatus();
  const count = useWaitingCounts().waiting;
  const client = useQueryClient();
  const checking = useIsFetching() > 0;
  return <><WaitingChangeSync />{offline && <aside role="status" aria-label="Offline status" className="fixed inset-x-0 bottom-0 z-50 border-t border-warning-line bg-warning-surface py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] text-sm text-on-warning">
    <div className="mx-auto flex max-w-3xl items-center justify-between gap-4 px-4">
      <div>
      <p className="font-medium">Offline · {fetchedAt ? <>Last loaded <time dateTime={fetchedAt}>{formatRecentTime(fetchedAt)}</time></> : "No saved load time"}</p>
      <p>{waitingLabel(count)}. Other changes need the server.</p>
      </div>
      <Button disabled={checking} onClick={() => { askNow(); void client.refetchQueries({ type: "active" }); }}>{checking ? "Checking…" : "Retry"}</Button>
    </div>
  </aside>}</>;
}
