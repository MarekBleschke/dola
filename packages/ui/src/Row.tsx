import { useId, type ReactNode } from "react";
import { pressLink, type LinkPress } from "./link";
import { dash } from "./numberInput";
import { ChevronDownIcon, ChevronRightIcon } from "./icons";

// Every part is optional.
export type RowProps = {
  // Before the name, such as a tick circle or an amount.
  before?: ReactNode;
  name?: string;
  // Before the name, inside its action when there is one.
  nameLeading?: ReactNode;
  openPressed?: boolean;
  muted?: boolean;
  // Wraps the row content when a screen adds gestures or another presentation.
  wrapContent?: (content: ReactNode, dragging: boolean) => ReactNode;
  // Editing controls shown in place of the row’s name and detail.
  editor?: ReactNode;
  // Muted, under the name. Not a control, as it is tapped with the name.
  detail?: ReactNode;
  // Last in the detail: a small icon and a name, on one line that is cut when it is too long.
  detailMark?: { icon: ReactNode; text: string };
  // Runs when the name is tapped, which usually opens the row's popup.
  onOpen?: () => void;
  // A row that goes to another page, with the browser’s usual link actions.
  link?: LinkPress & { href: string };
  // Spoken in place of the name when it can be tapped, such as "Edit: Rent".
  openLabel?: string;
  // The name opens nothing for now, such as while a save runs, and keeps the focus.
  openDisabled?: boolean;
  // When the name expands another part of the row, whether that part is shown.
  isExpanded?: boolean;
  // Marks a match within a group of results.
  highlighted?: boolean;
  // A text, or an EditableValue. null is missing, and shows as a dash.
  value?: ReactNode;
  // Small and muted, under the value.
  secondValue?: ReactNode;
  // Icon buttons.
  actions?: ReactNode;
  // Under everything else: where a value comes from, hints and errors.
  notes?: ReactNode;
};

export const rowsLook = "w-full min-w-0 text-ui-content";

// Rows that keep their order. SortableList has rows that can be moved.
export function List({ label, children }: {
  // Spoken. A list in a ListSection doesn't need one.
  label?: string;
  // Rows.
  children: ReactNode;
}) {
  // The role is said again, because Safari drops it from a list without markers.
  return <ul role="list" aria-label={label} className={rowsLook}>{children}</ul>;
}

export function Row({ wrapContent, ...props }: RowProps) {
  const look = `${rowLook} pl-2`;
  const content = <RowParts {...props} />;
  return wrapContent ? <li className="relative">{wrapContent(<div className={look}>{content}</div>, false)}</li> : <li className={look}>{content}</li>;
}

export const rowLook = "flex min-h-ui-row flex-wrap items-center gap-x-1 border-b border-ui-line bg-ui-surface py-1";

const isShown = (part: ReactNode) => part !== undefined && part !== null && part !== false && part !== "";

// What is in a row. Shared, and not exported to apps.
export function RowParts({ before, name, nameLeading, openPressed, muted, editor, detail, detailMark, onOpen, link, openLabel, openDisabled, isExpanded, highlighted, value, secondValue, actions, notes, grip, trailingGrip }: RowProps & { grip?: ReactNode; trailingGrip?: boolean }) {
  const detailId = useId();
  const hasValue = value === null || isShown(value);
  const nameLook = `block w-full text-left text-ui-body leading-tight font-semibold ${muted ? "text-ui-muted line-through" : ""}`;
  const hasDetail = isShown(detail) || detailMark !== undefined;
  const detailLine = hasDetail && (
    <div id={detailId} className={`mt-px text-ui-small text-ui-muted tabular-nums ${detailMark ? "flex flex-wrap items-center gap-x-1" : ""}`}>
      {detailMark ? <>
        {isShown(detail) && <><span className="min-w-0">{detail} ·</span>{" "}</>}
        {/* Goes to a line of its own where less than its basis is left for it. */}
        <span data-detail-mark className="flex min-w-0 flex-[1_1_6rem] items-center gap-1">{detailMark.icon}<span className="truncate">{detailMark.text}</span></span>
      </> : detail}
    </div>
  );
  return (
    <>
      {!trailingGrip && grip}
      {before}
      <div className="relative min-w-24 flex-1 self-stretch content-center py-0.75 wrap-anywhere">
        {editor ?? (link ? <a href={link.href} aria-label={openLabel} aria-disabled={link.disabled || undefined} onClick={pressLink(link.href, link)}
          className="block rounded-lg outline-ui-content hover:underline hover:decoration-ui-line-strong hover:underline-offset-3 focus-visible:outline-2">
          <span className={nameLook}>{name}</span>{detailLine}
        </a> : onOpen
          // The button covers the detail too, which is spoken as its description.
          ? <button type="button" aria-label={openLabel} aria-describedby={hasDetail ? detailId : undefined} aria-disabled={openDisabled || undefined} aria-expanded={isExpanded} aria-pressed={openPressed} data-highlighted={highlighted ? "" : undefined}
              onClick={openDisabled ? undefined : onOpen}
              className={`${nameLook} ${openDisabled ? "cursor-default" : "cursor-pointer hover:underline hover:decoration-ui-line-strong hover:underline-offset-3"} ${highlighted ? "underline decoration-ui-main underline-offset-3" : ""} outline-none before:absolute before:inset-0 before:rounded-lg before:outline-ui-content focus-visible:before:outline-2`}>
              {isExpanded !== undefined && <span className="float-right text-ui-muted">{isExpanded ? <ChevronDownIcon /> : <ChevronRightIcon />}</span>}
              {nameLeading ? <span className="flex items-center gap-1">{nameLeading}<span>{name}</span></span> : name}
            </button>
          : name && <span className={nameLook}>{nameLeading}{name}</span>)}
        {!editor && !link && detailLine}
      </div>
      {(hasValue || isShown(secondValue)) && (
        <div className="ml-auto grid max-w-full justify-items-end text-right wrap-anywhere">
          {hasValue && (value === null || typeof value === "string" || typeof value === "number"
            // As tall and wide as an EditableValue, so that both line up.
            ? <span className="flex min-h-ui-control items-center border border-transparent px-1.5 py-1 text-ui-body font-semibold tabular-nums">{value ?? dash}</span>
            : value)}
          {/* Close to a value, but clear of the border of one that is being edited. */}
          {isShown(secondValue) && <span className={`${hasValue ? "-mt-1.5 [:has(input)+&]:mt-1" : ""} px-1.75 pb-0.5 text-ui-small text-ui-muted tabular-nums`}>{secondValue}</span>}
        </div>
      )}
      {actions && <div className="ml-auto flex shrink-0 items-center">{actions}</div>}
      {trailingGrip && grip}
      {isShown(notes) && <div className={`basis-full pr-2 pb-1 text-ui-small text-ui-muted wrap-anywhere ${grip && !trailingGrip ? "pl-8.5" : ""}`}>{notes}</div>}
    </>
  );
}
