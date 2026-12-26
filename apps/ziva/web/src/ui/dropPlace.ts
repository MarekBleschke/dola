// Where a block of rows goes in a reorderable list: the start, the end, or right
// after one row (a drop lands after the visible row above the drop spot).
export type BlockPlace<Id> = "top" | "bottom" | { after: Id };

// Where a block lands when its held row is dropped over another shown row. As
// with a single row, the held row goes below that row when dragged down and
// above it when dragged up; the block then goes right after the shown row above
// that spot, skipping its own rows, which move with it. Only shown rows count,
// so hidden ones keep their place.
export function dropPlace<Id>(shown: readonly Id[], selected: Iterable<Id>, held: Id, over: Id): BlockPlace<Id> {
  const picked = new Set(selected);
  const from = shown.indexOf(held);
  const to = shown.indexOf(over);
  const rest = shown.filter((_, index) => index !== from);
  const above = rest.slice(0, to).findLast(id => !picked.has(id) && id !== held);
  return above === undefined ? "top" : { after: above };
}
