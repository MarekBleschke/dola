import { Message } from "@marekbleschke/ui";
import { formatMacroWhole } from "../numbers";
import { IncompleteMark } from "./IncompleteMark";
import { isSummaryDayIncomplete, type PlanView } from "./planData";

type Summary = PlanView["summary"];

const columns = [["calories", "kcal", ""], ["protein", "Protein", "g"], ["fat", "Fat", "g"], ["carbs", "Carbs", "g"]] as const;

function MacrosRow({ label, macros, incomplete }: { label: string; macros: Summary["averagePerDay"]; incomplete: boolean }) {
  return <tr>
    <th scope="row" className="py-3 pr-2 text-left font-semibold wrap-anywhere">{label}{incomplete && <> <IncompleteMark /></>}</th>
    {columns.map(([key]) => <td key={key} className="py-3 text-right tabular-nums">{formatMacroWhole(macros[key])}</td>)}
  </tr>;
}

// The saved plan's macros for each day, and their average as the server counts it:
// over every day, those with no meals too.
export function PlanMacros({ summary }: { summary: Summary }) {
  const days = summary.days.map((day) => ({ ...day, incomplete: isSummaryDayIncomplete(day) }));
  if (!days.length) return <Message kind="empty">No days in this plan.</Message>;
  return <table aria-label="Macros per day" className="w-full table-fixed text-ui-small sm:text-ui-body">
    <thead><tr className="border-b border-ui-line align-bottom text-xs text-ui-muted sm:text-sm">
      <th scope="col" className="py-2 text-left font-medium">Day</th>
      {columns.map(([key, name, unit]) => <th key={key} scope="col" className="w-12 py-2 text-right font-medium sm:w-24">{name}{unit && <span className="block font-normal"> {unit}</span>}</th>)}
    </tr></thead>
    <tbody className="divide-y divide-ui-line">{days.map((day, index) => <MacrosRow key={index} label={day.label} macros={day.macros} incomplete={day.incomplete} />)}</tbody>
    <tfoot className="border-t-2 border-ui-line-strong font-semibold"><MacrosRow label="Average" macros={summary.averagePerDay} incomplete={days.some((day) => day.incomplete)} /></tfoot>
  </table>;
}
