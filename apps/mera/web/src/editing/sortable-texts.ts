import type { SortableTexts } from "@marekbleschke/ui";

// What a screen reader says while a row of a list moves.
export function sortableTexts(rows: { id: string; name: string }[]): SortableTexts<string> {
  const named = (ids: string[]) => ids.map((id) => rows.find((row) => row.id === id)?.name ?? "").join(", ");
  const place = (at: number, count: number) => `${at}. miejsce z ${count}`;
  return {
    instructions: "Naciśnij spację, aby podnieść pozycję. Strzałkami w górę i w dół zmień jej miejsce, "
      + "spacją ją upuść, a klawiszem Escape anuluj przenoszenie.",
    lifted: (ids) => `Podniesiono ${named(ids)}.`,
    over: (ids, at, count) => `${named(ids)}: ${place(at, count)}.`,
    dropped: (ids, at, count) => `Upuszczono ${named(ids)}: ${place(at, count)}.`,
    cancelled: (ids) => `Anulowano przenoszenie ${named(ids)}.`,
  };
}
