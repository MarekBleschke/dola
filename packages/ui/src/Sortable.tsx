import { DndContext, KeyboardSensor, MouseSensor, PointerSensor, TouchSensor, useSensor, useSensors, type DragEndEvent, type Modifier, type UniqueIdentifier } from "@dnd-kit/core";
import { SortableContext, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { createContext, useContext, useEffect, useRef, useState, type ReactNode, type SyntheticEvent } from "react";
import { GripIcon } from "./icons";
import { focusLook } from "./looks";
import { moveRows } from "./moveRows";
import { nextPlace, passedRow } from "./rowPlaces";
import { RowParts, rowLook, rowsLook, type RowProps } from "./Row";
import { typingFields } from "./typingFields";

type RowId = string | number;

// What a screen reader says. Moved rows are one row or a whole group, and a place
// counts from 1.
export type SortableTexts<Id extends RowId> = {
  // How to move a row with the keyboard, spoken when a grip gets the focus.
  instructions: string;
  lifted: (moved: Id[]) => string;
  // While they are held, at each new place.
  over: (moved: Id[], place: number, count: number) => string;
  dropped: (moved: Id[], place: number, count: number) => string;
  cancelled: (moved: Id[]) => string;
};

export type SortableListProps<Id extends RowId> = {
  // Spoken. A list in a ListSection doesn't need one.
  label?: string;
  // The rows shown, in order.
  ids: readonly Id[];
  // A SortableRow for each id, in the same order.
  children: ReactNode;
  // The new order, and the row or the group's rows that moved. Called only when the
  // order changed.
  onReorder: (ids: Id[], moved: Id[], drop: { held: Id; over: Id }) => void;
  // A row has been lifted, before any move. Lets a caller close what is open on it,
  // so a tall row doesn't travel with the drag.
  onLift?: (id: Id) => void;
  // A drop over another row that does not change the visible order. A caller
  // with hidden rows can still update its complete order from this drop.
  onUnchangedDrop?: (ids: Id[], moved: Id[], drop: { held: Id; over: Id }) => void;
  // Rows that move together: lifting any of them moves them all, as one block.
  group?: readonly Id[];
  // Keep the drop targets when dragging is disabled on individual rows.
  allowDropOnDisabledRows?: boolean;
  // Lets an inline row editor layer above the rest of the screen.
  isolate?: boolean;
  // Switches reordering off, such as while an order is saved. The grips stay. Where
  // nothing can ever move, such as in a locked month, use a List.
  disabled?: boolean;
  texts: SortableTexts<Id>;
};

// Moving further than the tolerance before the delay ends is a tap or a scroll.
const hold = { activationConstraint: { delay: 250, tolerance: 5 } };
const slide = { duration: 300, easing: "cubic-bezier(0.25, 1, 0.5, 1)" };

// Up and down only, and never past the list, which is the rows' parent element.
const staysInList: Modifier = ({ transform, draggingNodeRect, containerNodeRect }) => {
  if (!draggingNodeRect || !containerNodeRect) return { ...transform, x: 0 };
  const y = Math.min(Math.max(transform.y, containerNodeRect.top - draggingNodeRect.top), containerNodeRect.bottom - draggingNodeRect.bottom);
  return { ...transform, x: 0, y };
};

// The press that lifted a row isn't also a press on what is under it. dnd-kit stops only
// some of these clicks, and a stopped one would still tick a checkbox or follow a link.
function dropClick() {
  const ended = new AbortController();
  const options = { capture: true, signal: ended.signal };
  window.addEventListener("click", (event) => { event.preventDefault(); event.stopPropagation(); }, options);
  // The click comes right after the release, if at all.
  const release = () => { setTimeout(() => ended.abort(), 50); };
  window.addEventListener("pointerup", release, options);
  window.addEventListener("pointercancel", release, options);
}

const ListContext = createContext<{ disabled: boolean; allowDropOnDisabledRows: boolean; carried: readonly UniqueIdentifier[]; landed: readonly UniqueIdentifier[]; onFlashed: () => void } | null>(null);

// A list whose rows can be moved, by the grip at once, by holding a row anywhere, or
// with the keyboard on the grip.
export function SortableList<Id extends RowId>({ label, ids, children, onReorder, onLift, onUnchangedDrop, group, disabled = false, allowDropOnDisabledRows = false, isolate = true, texts }: SortableListProps<Id>) {
  // Only a grip listens for pointerdown, so only a grip lifts at once.
  const sensors = useSensors(
    useSensor(PointerSensor),
    useSensor(MouseSensor, hold),
    useSensor(TouchSensor, hold),
    useSensor(KeyboardSensor, { coordinateGetter: nextPlace }),
  );
  const [held, setHeld] = useState<Id>();
  const [landed, setLanded] = useState<readonly Id[]>([]);
  const hasMoved = useRef(false);

  // Escape only puts the row back, and doesn't close a popup around the list.
  useEffect(() => {
    if (held === undefined) return;
    const keep = (event: KeyboardEvent) => { if (event.key === "Escape") event.preventDefault(); };
    document.addEventListener("keydown", keep, true);
    return () => document.removeEventListener("keydown", keep, true);
  }, [held]);

  // dnd-kit takes an id of 0 for no id, so it gets texts.
  const keys = ids.map(String);
  const toId = (key: UniqueIdentifier) => ids[keys.indexOf(String(key))];
  const blockOf = (id: Id) => group?.includes(id) ? ids.filter((other) => group.includes(other)) : [id];

  // Where a drop now would put the rows, or undefined when the app has taken one away.
  function landing({ active, over }: Pick<DragEndEvent, "active" | "over">) {
    const from = toId(active.id);
    const to = over ? toId(over.id) : from;
    if (from === undefined || to === undefined) return undefined;
    const moved = blockOf(from);
    const order = moveRows(ids, moved, from, to);
    return { moved, order, held: from, over: to, place: order.findIndex((id) => moved.includes(id)) + 1 };
  }

  function end(event: DragEndEvent) {
    setHeld(undefined);
    const result = landing(event);
    if (!result || result.held === result.over) return;
    const drop = { held: result.held, over: result.over };
    if (result.order.every((id, index) => id === ids[index])) {
      onUnchangedDrop?.(result.order, result.moved, drop);
      return;
    }
    setLanded(result.moved);
    onReorder(result.order, result.moved, drop);
  }

  const accessibility = {
    screenReaderInstructions: { draggable: texts.instructions },
    announcements: {
      onDragStart({ active }: Pick<DragEndEvent, "active">) {
        hasMoved.current = false;
        const result = landing({ active, over: null });
        return result && texts.lifted(result.moved);
      },
      onDragOver(event: Pick<DragEndEvent, "active" | "over">) {
        // dnd-kit says at once that the row is over itself, which would hide the lift.
        if (!hasMoved.current && event.over?.id === event.active.id) return undefined;
        hasMoved.current = true;
        const result = landing(event);
        return result && texts.over(result.moved, result.place, ids.length);
      },
      onDragEnd(event: Pick<DragEndEvent, "active" | "over">) {
        const result = landing(event);
        return result && texts.dropped(result.moved, result.place, ids.length);
      },
      onDragCancel({ active }: Pick<DragEndEvent, "active">) {
        const result = landing({ active, over: null });
        return result && texts.cancelled(result.moved);
      },
    },
  };

  const context = {
    disabled,
    allowDropOnDisabledRows,
    carried: held === undefined ? [] : blockOf(held).filter((id) => id !== held).map(String),
    landed: landed.map(String),
    onFlashed: () => setLanded([]),
  };
  return (
    <DndContext sensors={sensors} accessibility={accessibility} collisionDetection={passedRow} modifiers={[staysInList]}
      onDragStart={({ active, activatorEvent }) => {
        if (!(activatorEvent instanceof KeyboardEvent)) dropClick();
        const lifted = toId(active.id);
        setHeld(lifted);
        setLanded([]);
        if (lifted !== undefined) onLift?.(lifted);
        // Tells a finger that a held row has lifted, where phones support it.
        navigator.vibrate?.(10);
      }}
      onDragEnd={end} onDragCancel={() => setHeld(undefined)}>
      <SortableContext items={keys} strategy={verticalListSortingStrategy}>
        <ListContext value={context}>
          <ul role="list" aria-label={label} className={`${rowsLook} ${isolate ? "isolate" : ""}`}>{children}</ul>
        </ListContext>
      </SortableContext>
    </DndContext>
  );
}

export type SortableRowProps = RowProps & {
  id: RowId;
  // Spoken, and names the item, such as "Move: Rent". Without it the row has no grip and
  // can't be lifted, and only makes room for others.
  gripLabel?: string;
  // Places the grip after the row’s actions.
  trailingGrip?: boolean;
  // The row can't be lifted for now, such as while it is edited. Its grip stays.
  disabled?: boolean;
};

// A press on a field selects its text, and one in a popup opened from the row isn't on it.
function isOnRow({ target, currentTarget }: SyntheticEvent) {
  return target instanceof Element && currentTarget.contains(target) && !target.closest(typingFields);
}

// A Row of a SortableList.
export function SortableRow({ id, gripLabel, disabled, trailingGrip, wrapContent, ...parts }: SortableRowProps) {
  const list = useContext(ListContext);
  if (!list) throw new Error("A SortableRow has to be in a SortableList");
  const key = String(id);
  const isOff = list.disabled || disabled || !gripLabel;
  const { attributes, listeners, setNodeRef, setActivatorNodeRef, transform, transition, isDragging } = useSortable({ id: key, disabled: list.allowDropOnDisabledRows ? { draggable: isOff, droppable: list.disabled } : isOff, transition: slide });
  // A press on the row itself goes only to the sensors that wait for a hold.
  const press = (name: "onMouseDown" | "onTouchStart") => (event: SyntheticEvent) => { if (isOnRow(event)) listeners?.[name]?.(event); };
  const landed = list.landed.includes(key);
  const carried = list.carried.includes(key);
  const look = `${rowLook} ${gripLabel && !trailingGrip ? "" : "pl-2"}`;
  const content = <RowParts {...parts} trailingGrip={trailingGrip} grip={gripLabel && (
        // Not the disabled attribute, which would take the focus away while a move is saved.
        <button type="button" data-ui-sorting-handle data-ui-sorting-grip={isDragging || undefined} ref={setActivatorNodeRef} aria-label={gripLabel} title={gripLabel} aria-disabled={isOff || undefined} aria-describedby={isOff ? undefined : attributes["aria-describedby"]} {...listeners}
          className={`inline-flex min-h-ui-icon-button w-ui-grip shrink-0 touch-none items-center justify-center self-stretch rounded-lg text-ui-muted ${focusLook} ${isOff ? "cursor-default opacity-50" : "cursor-grab hover:bg-ui-selected hover:text-ui-content active:cursor-grabbing"}`}>
          <GripIcon />
        </button>
      )} />;
  return (
    <li ref={setNodeRef} style={{ transform: transform ? `translateY(${transform.y}px)` : undefined, transition }}
      data-dragging={isDragging || undefined} data-carried={carried || undefined} data-landed={landed || undefined}
      onMouseDown={press("onMouseDown")} onTouchStart={press("onTouchStart")}
      onAnimationEnd={(event) => { if (event.animationName === "ui-landed") list.onFlashed(); }}
      className={`${wrapContent ? "relative" : look} select-none [-webkit-touch-callout:none] [&_:is(input,textarea)]:select-text data-carried:bg-ui-main-tint ${wrapContent ? "" : "data-landed:animate-ui-landed"} data-dragging:relative data-dragging:z-10 data-dragging:cursor-grabbing data-dragging:rounded-lg data-dragging:bg-ui-selected data-dragging:shadow-lg data-dragging:outline-2 data-dragging:outline-ui-main`}>
      {wrapContent ? wrapContent(<div className={`${look} ${isDragging ? "bg-ui-selected" : carried ? "bg-ui-main-tint" : ""} ${landed ? "animate-ui-landed" : ""}`}>{content}</div>, isDragging) : content}
    </li>
  );
}
