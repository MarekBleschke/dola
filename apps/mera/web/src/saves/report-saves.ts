import { useLayoutEffect } from "react";
import type { Saves } from "./saves";

// How a screen's content tells what is around it to wait for its changes.
export type SaveReports = {
  // Whether the content has a change that Mera doesn't have yet.
  onBusyChange: (busy: boolean) => void;
  // Whether another month or year, or a finished month, would lose something of the content or
  // show it in the wrong place, such as a refused change or a wrong text in an open field.
  // What is busy is held anyway.
  onHeldChange: (held: boolean) => void;
};

// Reports how the content's saves are going, before the browser goes on: a tap on the menu, the
// month, the year or the lock saves the open value first, and its click follows at once. A plain
// effect would switch them off too late to stop it.
export function useSaveReports({ busy, held }: Pick<Saves, "busy" | "held">, { onBusyChange, onHeldChange }: SaveReports) {
  useLayoutEffect(() => {
    onBusyChange(busy);
    return () => onBusyChange(false);
  }, [busy, onBusyChange]);
  useLayoutEffect(() => {
    onHeldChange(held);
    return () => onHeldChange(false);
  }, [held, onHeldChange]);
}
