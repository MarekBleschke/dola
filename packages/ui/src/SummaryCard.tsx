import { useId, type ReactNode } from "react";
import { captionLook } from "./looks";
import { dash } from "./numberInput";

export type SummaryCardProps = {
  // What the figure is, and when, such as "Left · March 2026".
  label: string;
  // null is missing, and shows as a dash.
  figure: string | null;
  // danger is a figure that is a problem, such as an overspent budget.
  kind?: "plain" | "danger";
  // Muted, under the figure: a second figure in words, or what to do first.
  note?: ReactNode;
  // A StatusPill.
  status?: ReactNode;
  // Icon buttons, with the round + last.
  actions?: ReactNode;
};

export function SummaryCard({ label, figure, kind = "plain", note, status, actions }: SummaryCardProps) {
  const id = useId();
  return (
    <section aria-labelledby={id} className="grid w-full gap-2 rounded-xl border border-ui-line bg-ui-tint px-3.5 py-3 text-ui-content">
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0 wrap-anywhere">
          <p id={id} className={`${captionLook} text-ui-muted`}>{label}</p>
          <p aria-live="polite" className={`text-ui-figure font-bold tabular-nums ${kind === "danger" ? "text-ui-danger" : ""}`}>{figure ?? dash}</p>
        </div>
        {actions && <div className="flex shrink-0 items-center gap-1.5">{actions}</div>}
      </div>
      {note && <p aria-live="polite" className="text-ui-small text-ui-muted tabular-nums wrap-anywhere">{note}</p>}
      {status && <div className="flex min-w-0">{status}</div>}
    </section>
  );
}
