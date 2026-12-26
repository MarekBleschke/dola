import type { Ref } from "react";
import { dash } from "./numberInput";
import { press } from "./press";

export type ValueButtonProps = {
  // Spoken before the value, such as "Balance: Savings".
  label: string;
  // null is missing, and shows as a dash.
  value: string | null;
  // It does nothing for now, such as while something else saves, and keeps the focus.
  disabled?: boolean;
  onClick: () => void;
  ref?: Ref<HTMLButtonElement>;
};

// A value of a row that reads as text until it is tapped, and then opens a popup. For a
// number that is edited in its row, use EditableValue.
export function ValueButton({ label, value, disabled, onClick, ref }: ValueButtonProps) {
  // The focus ring is inside, as a row's second value comes close under it.
  return (
    <button ref={ref} type="button" aria-disabled={disabled || undefined} onClick={press(disabled ? undefined : onClick)}
      className={`min-h-ui-control rounded-lg border border-transparent px-1.5 py-1 text-right text-ui-body font-semibold tabular-nums ${disabled ? "cursor-default" : "cursor-pointer hover:border-ui-line hover:bg-ui-tint"} focus-visible:outline-2 focus-visible:-outline-offset-5 focus-visible:outline-ui-content`}>
      <span className="sr-only">{label}</span>{" "}{value ?? dash}
    </button>
  );
}
