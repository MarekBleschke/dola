import { useState, type ReactNode, type Ref } from "react";
import { FieldShell, useFieldIds, type FieldProps } from "./fieldShell";
import { dash, NumberInput } from "./numberInput";

// The number in a typed text: null when it is blank, undefined when it can't be read.
export type TypedNumber = number | null | undefined;

// How an app reads and writes a kind of number, such as an amount in its language.
export type NumberFormat = {
  // It has to read whatever show returns.
  read: (text: string) => TypedNumber;
  // Without the unit.
  show: (value: number) => string;
};

export type NumberFieldProps = FieldProps & {
  // The field keeps a text that can't be read, and the app sets the error.
  value: TypedNumber;
  onChange: (value: TypedNumber) => void;
  format: NumberFormat;
  // Shown in the field after the number, such as "zł" or "g".
  unit?: string;
  ref?: Ref<HTMLInputElement>;
  // Icon buttons beside the field, such as one that copies its number elsewhere.
  actions?: ReactNode;
  // Runs on Enter, in place of sending the form that the field is in.
  onEnter?: () => void;
  // Pass both to keep the typed text where the field is unmounted, such as in a popup that
  // closes: the text, or undefined while the field shows the value. Without them the field
  // keeps it itself.
  typed?: string;
  onTyped?: (text: string | undefined) => void;
};

export function NumberField({ value, onChange, format, unit, ref, actions, onEnter, typed: appTyped, onTyped, disabled, ...texts }: NumberFieldProps) {
  const { ids, described } = useFieldIds({ unit, ...texts });
  // Kept until the field is left, and shown only while it stands for the app's value.
  const [ownTyped, setOwnTyped] = useState<string>();
  const typed = onTyped ? appTyped : ownTyped;
  const setTyped = onTyped ?? setOwnTyped;
  const isCurrent = typed !== undefined && Object.is(format.read(typed), value);
  const formatted = typeof value === "number" ? format.show(value) : "";
  return (
    <FieldShell ids={ids} {...texts}>
      <div className="flex items-center gap-1">
        <NumberInput ref={ref} ids={ids} unit={unit} value={isCurrent ? typed : formatted} placeholder={dash} disabled={disabled} {...described}
          onType={(text) => { setTyped(text); onChange(format.read(text)); }}
          onKeyDown={(event) => {
            if (!onEnter || event.key !== "Enter" || event.nativeEvent.isComposing) return;
            event.preventDefault();
            onEnter();
          }}
          onBlur={() => { if (value !== undefined) setTyped(undefined); }} />
        {actions}
      </div>
    </FieldShell>
  );
}
