import { KeyboardCode, type ClientRect, type CollisionDetection, type KeyboardCoordinateGetter, type UniqueIdentifier } from "@dnd-kit/core";

// Which row a held one is over. dnd-kit's own ways compare the rows' middles or corners,
// so a row much taller than its neighbours would never reach an end of the list.

// The rows from top to bottom, where they are while nothing is held.
const fromTop = (rects: Map<UniqueIdentifier, ClientRect>) => [...rects].map(([id, rect]) => ({ id, rect })).sort((a, b) => a.rect.top - b.rect.top);

// The furthest row whose middle the held row's leading edge has passed, or itself.
export const passedRow: CollisionDetection = ({ active, collisionRect, droppableRects }) => {
  const rows = fromTop(droppableRects);
  const from = rows.findIndex(({ id }) => id === active.id);
  const middle = ({ rect }: { rect: ClientRect }) => rect.top + rect.height / 2;
  const over = rows.slice(0, Math.max(from, 0)).find((row) => collisionRect.top <= middle(row))
    ?? rows.slice(from + 1).findLast((row) => collisionRect.bottom >= middle(row))
    ?? rows[from];
  return over ? [{ id: over.id }] : [];
};

// Where an arrow takes the held row: one place up or down.
export const nextPlace: KeyboardCoordinateGetter = (event, { active, currentCoordinates, context: { collisionRect, droppableRects, over } }) => {
  const step = event.code === KeyboardCode.Down ? 1 : event.code === KeyboardCode.Up ? -1 : 0;
  if (!step) return undefined;
  event.preventDefault();
  const rows = fromTop(droppableRects);
  const from = rows.findIndex(({ id }) => id === active);
  const to = rows.findIndex(({ id }) => id === over?.id) + step;
  const row = rows[to];
  if (!row || !over || !collisionRect) return undefined;
  return { x: currentCoordinates.x, y: to > from ? row.rect.top + row.rect.height - collisionRect.height : row.rect.top };
};
