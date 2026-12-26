import { FieldTexts, labelLook, shellLook, useFieldIds, type FieldProps } from "./fieldShell";

export type ChipOption<Value extends string | number> = {
  value: Value;
  // Short, as several chips share a line.
  label: string;
  // Spoken in place of a shortened label, such as "January" for "Jan".
  spokenLabel?: string;
};

export type ChipGroupProps<Value extends string | number> = FieldProps & {
  // In the order they were chosen. One that isn't among the options stays.
  values: readonly Value[];
  onChange: (values: Value[]) => void;
  options: ChipOption<Value>[];
  // Puts the chips in this many equal columns, for labels of one short word. Without it
  // each is as wide as its label.
  columns?: number;
};

// Chooses any number of items from a short list. To choose one, use a Dropdown.
export function ChipGroup<Value extends string | number>({ label, values, onChange, options, columns, disabled, ...texts }: ChipGroupProps<Value>) {
  const { ids, described } = useFieldIds(texts);
  return (
    <div role="group" aria-labelledby={ids.field} className={shellLook}>
      <span id={ids.field} className={labelLook}>{label}</span>
      <div className={columns ? "grid gap-1.5" : "flex flex-wrap gap-1.5"} style={columns ? { gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` } : undefined}>
        {options.map((option) => (
            <label key={option.value} className={`flex min-h-ui-control min-w-0 items-center gap-1.5 rounded-2xl border border-ui-line-strong px-2.5 py-1 text-ui-label has-checked:border-ui-main has-checked:bg-ui-main-tint has-aria-invalid:border-ui-danger has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-ui-content ${columns ? "justify-center" : ""} ${disabled ? "opacity-50" : "cursor-pointer"}`}>
              <input type="checkbox" aria-label={option.spokenLabel} checked={values.includes(option.value)} disabled={disabled} {...described} className="size-4 shrink-0 accent-ui-main outline-none"
                onChange={(event) => onChange(event.currentTarget.checked ? [...values, option.value] : values.filter((value) => value !== option.value))} />
              <span className="min-w-0 wrap-anywhere">{option.label}</span>
            </label>
        ))}
      </div>
      <FieldTexts ids={ids} {...texts} />
    </div>
  );
}
