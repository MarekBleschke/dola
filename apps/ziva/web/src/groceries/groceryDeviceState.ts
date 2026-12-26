import { useState } from "react";
import type { GroceryViewMode } from "./groceryViews";

// These keys predate the shared module: keep saved shopping state on this device.
export function useGroceryDeviceState(id: number | string) {
  const [viewMode, updateViewMode] = useState<GroceryViewMode>(() => {
    try { const saved = localStorage.getItem("grocery-view-mode"); return saved === "recipe" || saved === "custom" ? saved : "az"; } catch { return "az"; }
  });
  function setViewMode(mode: GroceryViewMode) {
    updateViewMode(mode);
    try { localStorage.setItem("grocery-view-mode", mode); } catch { /* Storage may be unavailable. */ }
  }
  // Newly checked items stay in the list until the next explicit cart move.
  const [cartMoves, setCartMoves] = useState<Record<string, number[]>>(() => {
    try { return JSON.parse(localStorage.getItem("grocery-cart-moves") ?? "{}") as Record<string, number[]>; } catch { return {}; }
  });
  function saveMoved(ids: number[]) {
    const next = { ...cartMoves, [id]: ids };
    setCartMoves(next);
    try { localStorage.setItem("grocery-cart-moves", JSON.stringify(next)); } catch { /* Storage may be unavailable. */ }
  }
  return { viewMode, setViewMode, moved: new Set(cartMoves[id] ?? []), saveMoved };
}
