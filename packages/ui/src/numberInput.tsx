import type { ComponentProps } from "react";
import { lineFieldLook, type FieldIds } from "./fieldShell";

// Stands in for a missing number.
export const dash = "–";

type NumberInputProps = Omit<ComponentProps<"input">, "id" | "onChange" | "className" | "style"> & {
  ids: FieldIds;
  unit?: string;
  onType: (text: string) => void;
};

// The input of a number, with its unit after it. Shared, and not exported to apps.
export function NumberInput({ ids, unit, onType, ...props }: NumberInputProps) {
  return (
    <div className="relative min-w-0 flex-1">
      <input {...props} id={ids.field} type="text" inputMode="decimal" autoComplete="off" onChange={(event) => onType(event.currentTarget.value)}
        className={`${lineFieldLook} text-right tabular-nums`} style={unit ? { paddingRight: `calc(${unit.length}ch + 1rem)` } : undefined} />
      {unit && <span id={ids.unit} className="pointer-events-none absolute inset-y-0 right-2.5 flex items-center text-ui-small text-ui-muted">{unit}</span>}
    </div>
  );
}
