import { useId, type ReactNode } from "react";
import { focusLook } from "./looks";

// Shared by the fields, and not exported to apps.

export type FieldProps = {
  label: string;
  // Shown under the field: what to enter, or when a change applies.
  hint?: string;
  // What is wrong and what to do next. Marks the field as invalid. true only marks it,
  // for when one message covers several fields.
  error?: string | true;
  disabled?: boolean;
};

// The text is at least 16px, or iOS zooms in on a focused field.
const look = "w-full min-w-0 rounded-lg border border-ui-line-strong bg-ui-surface text-ui-field text-ui-content aria-invalid:border-ui-danger disabled:opacity-50";
export const fieldLook = `${look} ${focusLook} px-2.5 py-1.5 placeholder:text-ui-muted`;
// Every field but the one of several lines.
export const lineFieldLook = `${fieldLook} min-h-ui-control`;

// The spoken link between a field and the texts around it.
export function useFieldIds({ unit, hint, error }: { unit?: string; hint?: string; error?: string | true }) {
  const id = useId();
  const ids = { field: id, unit: `${id}-unit`, hint: `${id}-hint`, error: `${id}-error` };
  const describedBy = [unit && ids.unit, hint && ids.hint, error && error !== true && ids.error].filter(Boolean).join(" ") || undefined;
  return { ids, described: { "aria-describedby": describedBy, "aria-invalid": error ? true : undefined } as const };
}

export type FieldIds = ReturnType<typeof useFieldIds>["ids"];

export function FieldTexts({ ids, hint, error }: Pick<FieldProps, "hint" | "error"> & { ids: FieldIds }) {
  return (
    <>
      {hint && <p id={ids.hint} className="text-ui-small text-ui-muted">{hint}</p>}
      {error && error !== true && <p id={ids.error} role="alert" className="text-ui-small text-ui-danger">{error}</p>}
    </>
  );
}

export const shellLook = "grid w-full min-w-0 gap-1.5 wrap-anywhere";
export const labelLook = "text-ui-label font-semibold text-ui-muted";

export function FieldShell({ ids, label, hint, error, children, hideLabel }: Omit<FieldProps, "disabled"> & { ids: FieldIds; children: ReactNode; hideLabel?: boolean }) {
  return (
    <div className={shellLook}>
      <label htmlFor={ids.field} className={hideLabel ? "sr-only" : labelLook}>{label}</label>
      {children}
      <FieldTexts ids={ids} hint={hint} error={error} />
    </div>
  );
}
