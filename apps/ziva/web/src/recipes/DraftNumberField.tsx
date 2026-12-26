import { NumberField, type NumberFieldProps, type NumberFormat } from "@marekbleschke/ui";

const decimal = new Intl.NumberFormat("en-US", { maximumSignificantDigits: 21 });
const format: NumberFormat = {
  read(text) {
    const trimmed = text.trim();
    if (!trimmed) return null;
    // Allow grouped thousands and scientific notation without rounding the draft.
    if (!/^[+-]?(?:\d+(?:\.\d*)?|\d{1,3}(?:,\d{3})+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i.test(trimmed)) return undefined;
    const value = Number(trimmed.replaceAll(",", ""));
    return Number.isFinite(value) ? value : undefined;
  },
  show: (value) => decimal.format(value),
};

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
