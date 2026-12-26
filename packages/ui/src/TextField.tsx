import type { ComponentProps } from "react";
import { fieldLook, FieldShell, lineFieldLook, useFieldIds, type FieldProps } from "./fieldShell";

export type TextAreaProps = FieldProps & {
  value: string;
  onChange: (value: string) => void;
  // The most characters it takes.
  maxLength?: number;
  placeholder?: string;
};

export type TextFieldProps = TextAreaProps & {
  type?: "text" | "search" | "number" | "date";
  step?: ComponentProps<"input">["step"];
  inputMode?: ComponentProps<"input">["inputMode"];
  // Runs on Enter in place of submitting the surrounding form.
  onEnter?: () => void;
  onPaste?: ComponentProps<"input">["onPaste"];
  onBlur?: ComponentProps<"input">["onBlur"];
  ref?: ComponentProps<"input">["ref"];
  // Keeps the accessible label when a visible label would repeat the placeholder.
  hideLabel?: boolean;
  // Optional native suggestions. The field still accepts any text.
  suggestions?: readonly string[];
  enterKeyHint?: ComponentProps<"input">["enterKeyHint"];
  autoCapitalize?: ComponentProps<"input">["autoCapitalize"];
};

export function TextField({ value, onChange, maxLength, disabled, type = "text", step, inputMode, placeholder, hideLabel, onEnter, onPaste, onBlur, ref, suggestions, enterKeyHint, autoCapitalize, ...texts }: TextFieldProps) {
  const { ids, described } = useFieldIds(texts);
  return (
    <FieldShell ids={ids} hideLabel={hideLabel} {...texts}>
      <input ref={ref} id={ids.field} type={type} step={step} inputMode={inputMode} placeholder={placeholder} autoComplete="off" list={suggestions ? `${ids.field}-suggestions` : undefined} enterKeyHint={enterKeyHint} autoCapitalize={autoCapitalize} value={value} maxLength={maxLength} disabled={disabled} onChange={(event) => onChange(event.currentTarget.value)} onPaste={onPaste} onBlur={onBlur}
        onKeyDown={(event) => {
          if (!onEnter || event.key !== "Enter" || event.nativeEvent.isComposing) return;
          event.preventDefault();
          onEnter();
        }} className={lineFieldLook} {...described} />
      {suggestions && <datalist id={`${ids.field}-suggestions`}>{suggestions.map((suggestion) => <option key={suggestion} value={suggestion} />)}</datalist>}
    </FieldShell>
  );
}

// Several lines of text. It grows with what is typed.
export function TextArea({ value, onChange, maxLength, disabled, placeholder, ...texts }: TextAreaProps) {
  const { ids, described } = useFieldIds(texts);
  return (
    <FieldShell ids={ids} {...texts}>
      <textarea id={ids.field} rows={3} placeholder={placeholder} value={value} maxLength={maxLength} disabled={disabled} onChange={(event) => onChange(event.currentTarget.value)} className={`${fieldLook} field-sizing-content min-h-24 resize-y`} {...described} />
    </FieldShell>
  );
}
