import { FieldTexts, useFieldIds, type FieldProps } from "./fieldShell";
import { CheckIcon } from "./icons";
import { buttonLook, focusLook } from "./looks";

export type CheckboxProps = FieldProps & {
  checked: boolean;
  onChange: (checked: boolean) => void;
};

export function Checkbox({ label, checked, onChange, disabled, ...texts }: CheckboxProps) {
  const { ids, described } = useFieldIds(texts);
  return (
    <div className="grid w-full min-w-0 wrap-anywhere">
      <label className={`flex min-h-ui-control items-center gap-2.5 py-1 text-ui-body ${disabled ? "opacity-50" : "cursor-pointer"}`}>
        <input type="checkbox" checked={checked} disabled={disabled} onChange={(event) => onChange(event.currentTarget.checked)} className={`size-5 shrink-0 accent-ui-main ${focusLook}`} {...described} />
        {label}
      </label>
      <FieldTexts ids={ids} {...texts} />
    </div>
  );
}


// A compact, labelled tick circle, commonly placed at the start of a row.
export function TickCircle({ label, checked, onChange, disabled }: Pick<CheckboxProps, "label" | "checked" | "onChange" | "disabled">) {
  return (
    <button type="button" role="checkbox" aria-label={label} aria-checked={checked} disabled={disabled} onClick={() => onChange(!checked)}
      className={`${buttonLook} size-ui-control shrink-0 rounded-lg enabled:hover:bg-ui-tint`}>
      <span className="grid size-6 place-items-center rounded-full border-2 border-ui-line-strong [[aria-checked=true]_&]:border-ui-main [[aria-checked=true]_&]:bg-ui-main [[aria-checked=true]_&]:text-ui-on-main">
        {checked && <CheckIcon size="small" />}
      </span>
    </button>
  );
}
