import { useIsMutating } from "@tanstack/react-query";
import { useEffect } from "react";
import { holdReload } from "./pwaUpdate";

// While `active`, a new frontend waits to load instead of reloading the page. Use
// it for state that is only in memory and outside a focused field, such as a draft
// behind a Save button: reloading would lose it.
export function useReloadHold(active: boolean) {
  useEffect(() => (active ? holdReload() : undefined), [active]);
}

// A save in flight (or queued behind another) would be cut off by a reload. A
// component of its own, so that each mutation re-renders only this.
export function HoldReloadWhileSaving() {
  useReloadHold(useIsMutating() > 0);
  return null;
}
