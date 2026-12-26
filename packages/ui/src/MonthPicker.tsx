import { useRef, useState } from "react";
import { Button, IconButton } from "./Button";
import { FieldTexts, labelLook, lineFieldLook, shellLook, useFieldIds, type FieldProps } from "./fieldShell";
import { ChevronDownIcon, ChevronLeftIcon, ChevronRightIcon } from "./icons";
import { NumberField, type NumberFormat, type TypedNumber } from "./NumberField";
import { Popup } from "./Popup";

const english = {
  choose: "Choose a month",
  close: "Close",
  year: "Year",
  previousYear: "Previous year",
  nextYear: "Next year",
  invalidYear: "Enter a year from 1 to 9999.",
  // Of the arrows, before the month they open.
  previousMonth: "Previous month",
  nextMonth: "Next month",
  month: "Month",
  months: ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"],
};

const yearFormat: NumberFormat = {
  read: (text) => {
    if (text.trim() === "") return null;
    const year = /^\s*[0-9]+\s*$/.test(text) ? Number(text) : 0;
    return year >= 1 && year <= 9999 ? year : undefined;
  },
  show: String,
};

const monthOf = (year: number, index: number) => `${String(year).padStart(4, "0")}-${String(index + 1).padStart(2, "0")}`;

// The month before or after, or undefined past the first or last one and without a month.
function stepped(month: string, step: -1 | 1) {
  if (!month) return undefined;
  const months = Number(month.slice(0, 4)) * 12 + Number(month.slice(5)) - 1 + step;
  const year = Math.floor(months / 12);
  return year >= 1 && year <= 9999 ? monthOf(year, months % 12) : undefined;
}

// Every month of the year takes up its width, unseen and unspoken.
const steadyLook = "grid justify-items-center tabular-nums after:invisible after:h-0 after:overflow-hidden after:whitespace-pre after:content-[attr(data-widths)]";

type CommonProps = {
  // YYYY-MM, or an empty string when no month has been selected.
  value: string;
  // Also called when the selected month is chosen again.
  onChange: (month: string) => void;
  disabled?: boolean;
  texts?: typeof english;
};

type HeadingProps = {
  // Puts the month between ‹ and ›, which open the month before and after. The month is then
  // an h2 by itself, so the app adds none.
  withArrows?: boolean;
  field?: undefined;
};

type FormFieldProps = {
  withArrows?: undefined;
  // A full-width labelled button when used in a form.
  field: Omit<FieldProps, "disabled"> & {
    // For a month that may be left out: the text of a button under a selected month that
    // clears it, which calls onChange with an empty string.
    clearLabel?: string;
  };
};

export type MonthPickerProps = CommonProps & (HeadingProps | FormFieldProps);

export function MonthPicker({ value, onChange, disabled, withArrows, field, texts = english }: MonthPickerProps) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const { ids, described } = useFieldIds(field ?? {});
  const year = Number(value.slice(0, 4));
  const nameOf = (month: string) => `${texts.months[Number(month.slice(5)) - 1]} ${Number(month.slice(0, 4))}`;
  const selection = value ? nameOf(value) : texts.choose;
  const labelId = `${ids.field}-label`;
  const selectionId = `${ids.field}-selection`;

  const formField = field && (
    <div className={shellLook}>
      <span id={labelId} className={labelLook}>{field.label}</span>
      <button ref={trigger} type="button" aria-labelledby={`${labelId} ${selectionId}`} aria-haspopup="dialog"
        disabled={disabled} onClick={(event) => {
          event.currentTarget.focus({ preventScroll: true });
          setOpen(true);
        }} {...described}
        className={`${lineFieldLook} flex items-center justify-between gap-2 text-left enabled:cursor-pointer`}>
        <span id={selectionId} className={value ? undefined : "text-ui-muted"}>{selection}</span>
        <ChevronDownIcon />
      </button>
      <FieldTexts ids={ids} hint={field.hint} error={field.error} />
    </div>
  );

  const button = (
    <Button disabled={disabled} onClick={() => setOpen(true)}>
      {value && <span className="sr-only">{texts.choose}, </span>}
      {withArrows && value
        // As wide as its widest month, so that the arrows stay under the finger.
        ? <span data-widths={texts.months.map((month) => `${month} ${year}`).join("\n")} className={steadyLook}>{selection}</span>
        : selection}
      <ChevronDownIcon />
    </Button>
  );

  const arrow = (step: -1 | 1) => {
    const month = stepped(value, step);
    const label = step < 0 ? texts.previousMonth : texts.nextMonth;
    return (
      <IconButton label={month ? `${label}, ${nameOf(month)}` : label} disabled={disabled || !month}
        icon={step < 0 ? <ChevronLeftIcon size="large" /> : <ChevronRightIcon size="large" />}
        onClick={() => { if (month) onChange(month); }} />
    );
  };

  return (
    <>
      {field?.clearLabel ? (
        <div className="flex w-full min-w-0 flex-col items-start gap-1 wrap-anywhere">
          {formField}
          {value !== "" && (
            <Button kind="text" disabled={disabled} onClick={() => {
              // This button goes once the month is blank.
              trigger.current?.focus();
              onChange("");
            }}>{field.clearLabel}</Button>
          )}
        </div>
      ) : formField ?? (withArrows ? <div className="flex items-center gap-1.5">{arrow(-1)}<h2>{button}</h2>{arrow(1)}</div> : button)}
      {open && <MonthPopup value={value} year={year || new Date().getFullYear()} texts={texts} onClose={() => setOpen(false)} onChange={onChange} />}
    </>
  );
}

function MonthPopup({ value, year: initialYear, texts, onClose, onChange }: {
  value: string;
  year: number;
  texts: typeof english;
  onClose: () => void;
  onChange: (month: string) => void;
}) {
  const [year, setYear] = useState<TypedNumber>(initialYear);
  const isYear = typeof year === "number";

  return (
    <Popup title={texts.choose} closeLabel={texts.close} onClose={onClose}>
      <div className="grid grid-cols-[auto_minmax(0,5.5rem)_auto] items-end justify-center gap-1">
        <IconButton label={texts.previousYear} icon={<ChevronLeftIcon size="large" />} disabled={!isYear || year <= 1} onClick={() => setYear(Number(year) - 1)} />
        <NumberField label={texts.year} value={year} onChange={setYear} format={yearFormat}
          error={year === undefined ? texts.invalidYear : undefined} />
        <IconButton label={texts.nextYear} icon={<ChevronRightIcon size="large" />} disabled={!isYear || year >= 9999} onClick={() => setYear(Number(year) + 1)} />
      </div>
      <div role="group" aria-label={texts.month} className="grid grid-cols-[repeat(3,minmax(0,1fr))] gap-1.5">
        {texts.months.map((name, index) => {
          const month = isYear ? monthOf(year, index) : undefined;
          return (
            <Button key={name} isPressed={month === value} disabled={!month} onClick={() => {
              if (!month) return;
              onClose();
              onChange(month);
            }}><span className="min-w-0 wrap-anywhere">{name}</span></Button>
          );
        })}
      </div>
    </Popup>
  );
}
