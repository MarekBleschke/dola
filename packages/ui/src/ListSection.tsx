import { useId, type ReactNode } from "react";
import { ChevronDownIcon, ChevronRightIcon } from "./icons";
import { captionLook, focusLook } from "./looks";

export type ListSectionProps = {
  // A noun. It shows in capitals.
  title: string;
  // When passed, the title toggles the section’s rows.
  disclosure?: { open: boolean; onToggle: () => void };
  // Muted, after the title, such as "plan £80.00".
  notes?: ReactNode;
  // Puts the notes on a line of their own, so that sections with short and long titles match.
  notesBelow?: boolean;
  // At the end of the bar, in the main colour.
  total?: ReactNode;
  // After the total, such as a button that adds a row.
  actions?: ReactNode;
  // A List or a SortableList.
  children?: ReactNode;
};

// Rows under a tinted bar. Leave out a section without rows, or put a Message in it.
export function ListSection({ title, disclosure, notes, notesBelow, total, actions, children }: ListSectionProps) {
  const id = useId();
  const bodyId = useId();
  return (
    <section aria-labelledby={id} className="w-full min-w-0 text-ui-content">
      <div className="flex min-h-8 items-center gap-2.5 rounded-sm border-l-3 border-ui-main bg-ui-main-tint px-2.5 py-1">
        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2.5 wrap-anywhere">
          <h2 id={id} className={`min-w-0 ${captionLook}`}>{disclosure
            ? <button type="button" aria-expanded={disclosure.open} aria-controls={bodyId} onClick={disclosure.onToggle}
              className={`inline-flex min-h-ui-control cursor-pointer items-center gap-1 rounded-sm text-left uppercase ${focusLook}`}>
              {title}{disclosure.open ? <ChevronDownIcon /> : <ChevronRightIcon />}
            </button>
            : title}</h2>
          {notes && <span className={`min-w-0 text-ui-small text-ui-muted tabular-nums ${notesBelow ? `basis-full ${disclosure ? "-mt-1.5 pb-1" : ""}` : ""}`}>{notes}</span>}
        </div>
        {total && <span className="max-w-1/2 text-right text-ui-label font-semibold text-ui-main tabular-nums wrap-anywhere">{total}</span>}
        {actions && <span className="-my-0.5 -mr-2 flex shrink-0 items-center">{actions}</span>}
      </div>
      {disclosure ? <div id={bodyId} hidden={!disclosure.open}>{disclosure.open && children}</div> : children}
    </section>
  );
}
