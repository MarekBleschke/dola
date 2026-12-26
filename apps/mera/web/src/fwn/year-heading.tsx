import { ChevronLeftIcon, ChevronRightIcon, IconButton } from "@marekbleschke/ui";

// The year of an annual plan, with ‹ and › stepping to the year before or after. Mera's own
// widget, as nothing else in the apps is headed by a year.
export function YearHeading({ year, disabled, onYear }: { year: number; disabled: boolean; onYear: (year: number) => void }) {
  return (
    <div className="flex items-center gap-1.5">
      <IconButton label={`Poprzedni rok, ${year - 1}`} icon={<ChevronLeftIcon size="large" />} disabled={disabled || year <= 1} onClick={() => onYear(year - 1)} />
      <h2 className="min-w-26 text-center text-ui-title font-semibold tabular-nums">Rok {year}</h2>
      <IconButton label={`Następny rok, ${year + 1}`} icon={<ChevronRightIcon size="large" />} disabled={disabled || year >= 9999} onClick={() => onYear(year + 1)} />
    </div>
  );
}
