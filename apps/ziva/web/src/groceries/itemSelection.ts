import { useCallback, useState } from "react";

// The selection: the grocery items picked for moving together in Select mode.
// Only the ids in `selectable` can be picked (checked items can't, whether in
// the list or moved to the cart); an item that stops being selectable, because it
// was removed or checked on another device, drops out for good.
export function useItemSelection(selectable: readonly number[]) {
  const [selected, setSelected] = useState<ReadonlySet<number>>(() => new Set());
  const allowed = new Set(selectable);
  if ([...selected].some(id => !allowed.has(id))) {
    // Adjusting state while rendering, so a dropped item is never shown as selected.
    setSelected(new Set([...selected].filter(id => allowed.has(id))));
  }
  // Stable, so effects can clear the selection without re-running.
  const clear = useCallback(() => setSelected(new Set()), []);
  const current = new Set([...selected].filter(id => allowed.has(id)));
  return {
    selected: current as ReadonlySet<number>,
    toggle(id: number) {
      if (!allowed.has(id)) return;
      setSelected(previous => {
        const next = new Set(previous);
        if (!next.delete(id)) next.add(id);
        return next;
      });
    },
    clear,
  };
}
