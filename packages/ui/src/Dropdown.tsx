import { Select } from "@base-ui/react/select";
import { FieldTexts, labelLook, lineFieldLook, shellLook, useFieldIds, type FieldProps } from "./fieldShell";
import { CheckIcon, ChevronDownIcon } from "./icons";
import { listItemLook, listLook } from "./looks";

export type DropdownOption<Value extends string | number> = { value: Value; label: string; disabled?: boolean };

export type DropdownProps<Value extends string | number> = FieldProps & {
  // null is nothing chosen yet.
  value: Value | null;
  onChange: (value: Value) => void;
  options: DropdownOption<Value>[];
  // Shown while nothing is chosen.
  placeholder?: string;
};

export function Dropdown<Value extends string | number>({ label, value, onChange, options, placeholder, disabled, ...texts }: DropdownProps<Value>) {
  const { ids, described } = useFieldIds(texts);
  return (
    <div className={shellLook}>
      <Select.Root items={options} value={value} disabled={disabled} onValueChange={(next) => { if (next !== null) onChange(next); }}>
        <Select.Label className={labelLook}>{label}</Select.Label>
        <Select.Trigger id={ids.field} {...described} className={`${lineFieldLook} flex items-center justify-between gap-2 text-left enabled:cursor-pointer`}>
          <Select.Value placeholder={placeholder} className="min-w-0 data-placeholder:text-ui-muted" />
          <Select.Icon className="text-ui-muted"><ChevronDownIcon /></Select.Icon>
        </Select.Trigger>
        <Select.Portal data-ui-popup>
          <Select.Positioner alignItemWithTrigger={false} sideOffset={4} className="outline-none">
            <Select.Popup className={`${listLook} min-w-(--anchor-width)`}>
              <Select.List>
                {options.map((option) => (
                  <Select.Item key={option.value} value={option.value} disabled={option.disabled} className={`${listItemLook} justify-between`}>
                    <Select.ItemText>{option.label}</Select.ItemText>
                    <Select.ItemIndicator className="text-ui-main"><CheckIcon /></Select.ItemIndicator>
                  </Select.Item>
                ))}
              </Select.List>
            </Select.Popup>
          </Select.Positioner>
        </Select.Portal>
      </Select.Root>
      <FieldTexts ids={ids} {...texts} />
    </div>
  );
}
