import type { BlockPlace } from "../ui/dropPlace";

// The custom order with several items moved together. They land one after
// another, keeping their order among themselves rather than the order they were
// picked in, and every other item, shown or moved to the cart, keeps its place
// relative to the rest. Placed after one of the block's own items, the block
// goes after the nearest unselected item above it, or at the top.
export function moveBlock<Id>(order: readonly Id[], selected: Iterable<Id>, place: BlockPlace<Id>): Id[] {
  const picked = new Set(selected);
  const block = order.filter(id => picked.has(id));
  const rest = order.filter(id => !picked.has(id));
  if (place === "top") return [...block, ...rest];
  if (place === "bottom") return [...rest, ...block];
  const anchor = order.slice(0, order.indexOf(place.after) + 1).findLast(id => !picked.has(id));
  const at = anchor === undefined ? 0 : rest.indexOf(anchor) + 1;
  return [...rest.slice(0, at), ...block, ...rest.slice(at)];
}

// A relative move as the server applies it (the move-grocery-items operation):
// the moved items land in the order given, items no longer in the order are
// skipped, and every other item keeps its place. Placed after an item that is
// no longer there, the block goes where its earliest item is.
export function applyMove<Id>(order: readonly Id[], moved: readonly Id[], place: BlockPlace<Id>): Id[] {
  const block = [...new Set(moved)].filter(id => order.includes(id));
  if (block.length === 0) return [...order];
  const earliest = order.find(id => block.includes(id));
  const fallback = typeof place === "object" && !order.includes(place.after) && earliest !== undefined ? { after: earliest } : place;
  const rest = order.filter(id => !block.includes(id));
  const at = moveBlock(order, block, fallback).findIndex(id => block.includes(id));
  return [...rest.slice(0, at), ...block, ...rest.slice(at)];
}

// moveBlock for a screen about to save the result: undefined when the block is
// already in that place, so there is nothing to save.
export function moveBlockIfChanged<Id>(order: readonly Id[], selected: Iterable<Id>, place: BlockPlace<Id>): Id[] | undefined {
  const next = moveBlock(order, selected, place);
  return next.some((id, index) => id !== order[index]) ? next : undefined;
}
