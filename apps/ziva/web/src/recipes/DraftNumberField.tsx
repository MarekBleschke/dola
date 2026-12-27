import { NumberField, type NumberFieldProps, type NumberFormat } from "@marekbleschke/ui";
import { readNumber } from "../numbers";

const decimal = new Intl.NumberFormat("en-US", { maximumSignificantDigits: 21 });
const format: NumberFormat = { read: readNumber, show: (value) => decimal.format(value) };

type DraftNumberFieldProps = Omit<NumberFieldProps, "format" | "value" | "onChange" | "typed" | "onTyped"> & {
  value: string;
  onChange: (value: string) => void;
};

// Drafts keep their existing string representation. NumberField retains invalid
// typed text so it can be corrected, while the draft records that it can't be saved.
export function DraftNumberField({ value, onChange, ...props }: DraftNumberFieldProps) {
  return <NumberField {...props} format={format} value={format.read(value)}
    onChange={(next) => onChange(next === null ? "" : next === undefined ? "NaN" : String(next))} />;
}
