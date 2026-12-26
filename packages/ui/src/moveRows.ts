// The order after the held row is dropped over another one, with its whole block: below
// that row when it was dragged down, above it when dragged up. The block's other rows
// come along in the order they have.
export function moveRows<Id>(ids: readonly Id[], block: readonly Id[], held: Id, over: Id): Id[] {
  const from = ids.indexOf(held);
  const to = ids.indexOf(over);
  if (from === to) return [...ids];
  const stays = (id: Id) => !block.includes(id);
  const above = ids.slice(0, from < to ? to + 1 : to).filter(stays);
  const below = ids.slice(from < to ? to + 1 : to).filter(stays);
  return [...above, ...ids.filter((id) => !stays(id)), ...below];
}
