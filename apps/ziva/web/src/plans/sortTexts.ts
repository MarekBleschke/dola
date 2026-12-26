import type { SortableTexts } from "@marekbleschke/ui";

export function sortTexts(noun: string, name: (id: number) => string): SortableTexts<number> {
  const item = (id?: number) => id === undefined ? noun : name(id);
  return {
    instructions: `Press Space to lift a ${noun}. Press the arrow keys to move it, Space to drop it, or Escape to cancel.`,
    lifted: ([id]) => `Picked up ${item(id)}.`,
    over: ([id], place, count) => `${item(id)} at position ${place} of ${count}.`,
    dropped: ([id], place, count) => `${item(id)} was dropped at position ${place} of ${count}.`,
    cancelled: ([id]) => `Move cancelled for ${item(id)}.`,
  };
}
