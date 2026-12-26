import { IconButton, PencilIcon, SummaryCard } from "@marekbleschke/ui";
import { useQuery } from "@tanstack/react-query";
import { formatSummaryNumber } from "../numbers";
import { fetchGoalTolerances, goalComparison, goalTolerancesKey, rangeStatus } from "./dailyGoal";
import type { IntakeDay } from "./intakeData";

type Row = NonNullable<ReturnType<typeof goalComparison>>[number];

// Only the goal range colours the totals, so a macro has no colour of its own
// here. Carbs, with no range, stay grey.
const looks = {
  below: { text: "text-warning", bar: "bg-below-range", ring: "stroke-below-range", label: "below range" },
  in: { text: "text-success", bar: "bg-success", ring: "stroke-success", label: "in range" },
  above: { text: "text-ui-danger", bar: "bg-ui-danger", ring: "stroke-ui-danger", label: "above range" },
  none: { text: "text-ui-muted", bar: "bg-ui-muted", ring: "stroke-ui-muted", label: "" },
} as const;

type Look = (typeof looks)[keyof typeof looks];

function share(row: Row) {
  return row.goal > 0 ? Math.min(row.eaten / row.goal, 1) : row.eaten > 0 ? 1 : 0;
}

// The calories eaten against the goal, as a ring with what is left or over in
// the middle.
function CalorieRing({ row, look }: { row: Row; look: Look }) {
  const radius = 42;
  const length = 2 * Math.PI * radius;
  const over = row.over > 0;
  return <div className="relative size-20 sm:size-28">
    <svg viewBox="0 0 100 100" className="size-full -rotate-90">
      <circle cx="50" cy="50" r={radius} fill="none" strokeWidth="9" className="stroke-ui-line" />
      <circle cx="50" cy="50" r={radius} fill="none" strokeWidth="9" strokeLinecap="round"
        className={look.ring} strokeDasharray={`${share(row) * length} ${length}`} />
    </svg>
    <div className="absolute inset-0 flex flex-col items-center justify-center gap-0.5">
      <span className={`text-sm leading-none font-semibold tabular-nums ${look.text}`}>{formatSummaryNumber(over ? row.over : row.left)}</span>
      <span className="text-[11px] leading-none text-ui-muted">{over ? "kcal over" : "kcal left"}</span>
    </div>
  </div>;
}

function MacroBar({ row, look }: { row: Row; look: Look }) {
  return <div>
    <div className="flex items-baseline flex-wrap justify-between gap-x-2 text-sm">
      <span className="font-medium">{row.label}</span>
      <span className={`tabular-nums ${look.text}`}>{formatSummaryNumber(row.eaten)} / {formatSummaryNumber(row.goal)} g</span>
    </div>
    <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-ui-line">
      <div className={`h-full rounded-full ${look.bar}`} style={{ width: `${share(row) * 100}%` }} />
    </div>
  </div>;
}

// Show progress against the goal in force on this date. The table gives
// screen readers the same figures, including what is left or over for each macro.
export function DayTotals({ day, offline, onSetGoal }: { day: IntakeDay; offline: boolean; onSetGoal: () => void }) {
  const { totals } = day;
  // Until they are read, every value is grey.
  const tolerances = useQuery({ queryKey: goalTolerancesKey, queryFn: fetchGoalTolerances, networkMode: "always" }).data;
  const lookOf = (row: Row) => looks[(tolerances && rangeStatus(row.key, row.eaten, row.goal, tolerances)) ?? "none"];
  const comparison = goalComparison(day);
  const calories = comparison?.find((row) => row.key === "calories");
  const goalLabel = day.goal ? "Change daily goal" : "Set daily goal";
  const editGoal = <IconButton label={goalLabel} icon={<PencilIcon />} disabled={offline} onClick={onSetGoal} />;

  if (!comparison || !calories) {
    return <SummaryCard label="Day totals" figure={`${formatSummaryNumber(totals.calories)} kcal`}
      note={`Protein ${formatSummaryNumber(totals.protein)} g · Fat ${formatSummaryNumber(totals.fat)} g · Carbs ${formatSummaryNumber(totals.carbs)} g`}
      actions={editGoal} status={<span className="text-ui-small text-ui-muted">No daily goal on this day.</span>} />;
  }

  const macros = comparison.filter((row) => row.key !== "calories");
  return <section aria-label="Day totals" className="relative rounded-xl border border-ui-line bg-ui-tint p-3.5 text-ui-content">
    <div className="absolute top-2 right-2">{editGoal}</div>
    <div aria-hidden="true" className="flex items-center gap-3 pr-9 sm:gap-4">
      <div className="flex w-20 shrink-0 flex-col items-center gap-1 text-center sm:w-28">
        <CalorieRing row={calories} look={lookOf(calories)} />
        <span className="text-ui-small text-ui-muted tabular-nums">{formatSummaryNumber(calories.eaten)} / {formatSummaryNumber(calories.goal)} kcal</span>
      </div>
      <div className="min-w-0 flex-1 space-y-2.5">
        {macros.map((row) => <MacroBar key={row.key} row={row} look={lookOf(row)} />)}
      </div>
    </div>
    {day.oneDayGoal && <p className="mt-2 text-ui-small text-ui-muted">Goal for this day only</p>}
    <table className="sr-only">
      <caption>Eaten against the daily goal</caption>
      <thead><tr><th scope="col">Macro</th><th scope="col">Eaten</th><th scope="col">Goal</th><th scope="col">Left or over</th><th scope="col">Goal range</th></tr></thead>
      <tbody>{comparison.map((row) => <tr key={row.key}>
        <th scope="row">{row.label}</th>
        <td>{formatSummaryNumber(row.eaten)} {row.unit}</td>
        <td>{formatSummaryNumber(row.goal)} {row.unit}</td>
        <td>{row.over > 0 ? `${formatSummaryNumber(row.over)} ${row.unit} over` : `${formatSummaryNumber(row.left)} ${row.unit} left`}</td>
        <td>{lookOf(row).label}</td>
      </tr>)}</tbody>
    </table>
  </section>;
}
