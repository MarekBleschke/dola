// Line icons in the current text colour. Each is decorative: the control it sits
// in carries the name.

// Beside small text, on its own in an icon button, or large.
const sizes = { small: "size-4", medium: "size-4.5", large: "size-5" };

export type IconProps = { size?: keyof typeof sizes };

function icon(path: string, width = 2) {
  return function Icon({ size = "medium" }: IconProps) {
    return (
      <svg aria-hidden="true" viewBox="0 0 24 24" className={`${sizes[size]} shrink-0`} fill="none" stroke="currentColor" strokeWidth={width} strokeLinecap="round" strokeLinejoin="round">
        <path d={path} />
      </svg>
    );
  };
}

export const PlusIcon = icon("M12 5v14M5 12h14", 2.5);
export const PencilIcon = icon("M4 20h4L19 9l-4-4L4 16v4zM13.5 6.5l4 4");
export const TrashIcon = icon("M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3");
export const CheckIcon = icon("M5 12.5l4.5 4.5L19 7.5");
export const CloseIcon = icon("M6 6l12 12M18 6L6 18");
export const UndoIcon = icon("M9 14L4 9l5-5M4 9h10a6 6 0 0 1 0 12h-3");
export const CopyIcon = icon("M11 9h7a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2h-7a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2M5 15V6a2 2 0 0 1 2-2h8");
export const GripIcon = icon("M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01", 3);
export const ChevronDownIcon = icon("M6 9l6 6 6-6");
export const ChevronLeftIcon = icon("M15 6l-6 6 6 6");
export const ChevronRightIcon = icon("M9 6l6 6-6 6");
export const MoreIcon = icon("M5 12h.01M12 12h.01M19 12h.01", 3);
export const CalendarIcon = icon("M6 5h12a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2M4 10h16M8 3v4M16 3v4");
// Fills in a list's blanks.
export const FillIcon = icon("M4 6h10M4 12h10M4 18h6M14 17l2.5 2.5L21 15");
// Money that goes to savings or another balance.
export const WalletIcon = icon("M18 7V5a1 1 0 0 0-1-1H5a2 2 0 0 0 0 4h14a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H5a2 2 0 0 1-2-2V6M16 14h.01");
// What comes from a spreadsheet.
export const SheetIcon = icon("M6 4h12a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2M4 10h16M4 15h16M10 10v10");
// Done by itself.
export const LoopIcon = icon("M17 2l3 3-3 3M20 5H8a4 4 0 0 0-4 4v1M7 22l-3-3 3-3M4 19h12a4 4 0 0 0 4-4v-1");
// Done by hand.
export const HandIcon = icon("M8 13V5a1.5 1.5 0 0 1 3 0v6M11 11V3.5a1.5 1.5 0 0 1 3 0V11M14 11V5a1.5 1.5 0 0 1 3 0v8M8 13l-1.5-2a1.5 1.5 0 0 0-2.4 1.8L7 18a6 6 0 0 0 5 3h1a5 5 0 0 0 5-5v-3");
export const WarningIcon = icon("M12 3L2 20h20L12 3zM12 10v4M12 17h.01");
// Closed, and nothing in it can change.
export const LockIcon = icon("M6 11h12a2 2 0 0 1 2 2v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-6a2 2 0 0 1 2-2M8 11V7a4 4 0 0 1 8 0v4");
export const UnlockIcon = icon("M6 11h12a2 2 0 0 1 2 2v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-6a2 2 0 0 1 2-2M8 11V7a4 4 0 0 1 7.75-1.4");
// Compares two amounts.
export const ScaleIcon = icon("M12 4v16M7 20h10M5 7h14M5 7l-3 7a3 3 0 0 0 6 0zM19 7l-3 7a3 3 0 0 0 6 0z");

export const BarcodeIcon = icon("M3 5v14M7 5v14M10.5 5v14M14 5v14M17.5 5v14M21 5v14");
// A recipe, or the page it is on.
export const RecipeIcon = icon("M6 3h12a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1M9 8h6M9 12h6M9 16h3");
export const CartIcon = icon("M2 4h3l3 12h11l3-9H6M9 21h.01M18 21h.01");
export const SelectIcon = icon("M9 7h12M9 12h12M9 17h12M3 7l1 1 2-2M3 12l1 1 2-2M3 17l1 1 2-2");
