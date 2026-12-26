import { Row, SortableRow, type RowProps } from "@marekbleschke/ui";
import { amountText } from "./GroceryRow";
import type { GroceryViewRow } from "./groceryViews";

export function SelectableGroceryRow({ item, provenance, amountLabel, selected, onToggle, sortable }: Omit<GroceryViewRow, "key"> & { selected: boolean; onToggle: () => void; sortable: boolean }) {
  const amount = amountText(item, amountLabel);
  const parts: RowProps = {
    name: item.name,
    detail: provenance,
    onOpen: onToggle,
    openLabel: `Select ${item.name}`,
    muted: item.checked,
    openDisabled: item.checked,
    openPressed: selected,
    nameLeading: <>
      <span aria-hidden="true" className="grid size-ui-control shrink-0 place-items-center"><span className={`size-5 rounded-sm border-2 ${selected ? "border-ui-main bg-ui-main" : "border-ui-line-strong"}`} /></span>
      {amount && <span className="shrink-0 rounded bg-ui-tint px-1.5 text-ui-small tabular-nums">{amount}</span>}
    </>,
  };
  return sortable
    ? <SortableRow {...parts} id={item.id} trailingGrip gripLabel={selected ? `Reorder ${item.name}` : undefined} />
    : <Row {...parts} />;
}
