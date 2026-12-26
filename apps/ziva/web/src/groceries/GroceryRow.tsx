import { useEffect, useEffectEvent, useRef, useState, type PointerEvent } from "react";
import { flushSync } from "react-dom";
import { Button, CloseIcon, IconButton, Message, Row, SortableRow, TextField, TickCircle, type RowProps } from "@marekbleschke/ui";
import { useReloadHold } from "../useReloadHold";
import type { GroceryItem } from "./groceryViews";
import { formatAmount } from "../numbers";
import type { GroceryItemEdit } from "./groceryLists";

export type GroceryField = "name" | "amount";
type Props = {
  item: GroceryItem;
  provenance?: string;
  sortable?: boolean;
  reorderDisabled?: boolean;
  amountLabel?: string;
  onCheck: (checked: boolean) => void;
  disabled?: boolean;
  // The server doesn't have this row's latest change yet.
  notSaved?: boolean;
  // The item shows as typed and is edited as its text, in one field.
  typed?: boolean;
  // Changes to this row the server refused, with its reasons, until dismissed.
  refusals?: { key: string; reason: string }[];
  onDismiss?: (key: string) => void;
  editing?: GroceryField;
  onEdit: (field?: GroceryField) => void;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSave: (change: GroceryItemEdit) => Promise<void>;
  onRemove: () => void;
};

// What a row shows as its amount: the share label in By recipe, otherwise the
// item's amount and unit. An item without an amount shows none.
export function amountText(item: GroceryItem, label?: string) {
  return label ?? (item.amount === undefined ? undefined : formatAmount(item.amount, item.unit));
}

// Keep focus inside the tap gesture so iOS opens its keyboard.
export function GroceryRow({ item, provenance, sortable, reorderDisabled, amountLabel, onCheck, disabled = false, notSaved = false, typed = false, refusals = [], onDismiss, editing, onEdit, open, onOpenChange, onSave, onRemove }: Props) {
  const nameInput = useRef<HTMLInputElement>(null);
  const amountInput = useRef<HTMLInputElement>(null);
  useReloadHold(!!editing);
  const gesture = useRef<{ x: number; y: number; width: number; base: number; offset: number; swiping: boolean; armed: boolean } | null>(null);
  const suppressClickUntil = useRef(0);
  const [drag, setDrag] = useState<number>();
  const offset = drag ?? (open ? -96 : 0);
  function tap(field: GroceryField) {
    if (open) return onOpenChange(false);
    flushSync(() => onEdit(field));
    const input = (field === "name" ? nameInput : amountInput).current;
    input?.focus();
    if (field === "amount") input?.select();
  }
  function down(event: PointerEvent<HTMLDivElement>) {
    if (disabled || editing || event.button !== 0 || (event.target as HTMLElement).closest("input, [data-no-swipe], [data-ui-sorting-handle]")) return;
    gesture.current = { x: event.clientX, y: event.clientY, width: event.currentTarget.offsetWidth, base: offset, offset, swiping: false, armed: false };
  }
  function move(event: PointerEvent<HTMLDivElement>, dragging: boolean) {
    const g = gesture.current;
    if (!g) return;
    // A held row is being reordered, so sideways movement must not swipe it.
    if (dragging) { gesture.current = null; setDrag(undefined); return; }
    const dx = event.clientX - g.x;
    const dy = event.clientY - g.y;
    if (!g.swiping) {
      if (Math.abs(dy) > 10 && Math.abs(dy) > Math.abs(dx)) { gesture.current = null; return; }
      if (Math.abs(dx) < 8 || Math.abs(dx) < Math.abs(dy)) return;
      g.swiping = true;
      event.currentTarget.setPointerCapture(event.pointerId);
    }
    g.offset = Math.max(-g.width, Math.min(g.width, g.base + dx));
    const next = g.offset < -g.width * 0.55 || g.offset > g.width * 0.3;
    if (next && !g.armed) navigator.vibrate?.(10);
    g.armed = next;
    setDrag(g.offset);
  }
  function finish(cancelled: boolean) {
    const g = gesture.current;
    gesture.current = null;
    setDrag(undefined);

    if (!g?.swiping) return;
    suppressClickUntil.current = performance.now() + 300;
    if (!cancelled && g.offset < -g.width * 0.55) { onOpenChange(false); onRemove(); }
    else if (!cancelled && g.offset > g.width * 0.3) { onOpenChange(false); onCheck(!item.checked); }
    else onOpenChange(!cancelled && g.offset < -48);
  }
  const amount = amountText(item, amountLabel);
  const props: RowProps = {
    editor: editing && <RowEditor item={item} typed={typed} nameInput={nameInput} amountInput={amountInput} onClose={() => onEdit()} onSave={onSave} onRemove={onRemove} />,
    before: !editing && <>
      <TickCircle label={`${item.name} in the cart`} checked={item.checked} disabled={disabled} onChange={onCheck} />
      {amount !== undefined && <Button kind="text" label={`Edit amount for ${item.name}`} onClick={() => tap("amount")}>
        <span className={`rounded bg-ui-tint px-1.5 py-0.5 font-bold tabular-nums ${item.checked ? "text-ui-muted line-through" : ""}`}>{amount}</span>
      </Button>}
    </>,
    name: item.name,
    detail: provenance,
    muted: item.checked,
    openLabel: item.name,
    onOpen: () => tap("name"),
    actions: !editing && notSaved && <span role="img" aria-label="Not saved" title="Not saved yet" className="mr-1 size-2 rounded-full bg-ui-caution" />,
    notes: !editing && refusals.map((refusal) => <Message key={refusal.key} kind="error"
      actions={<IconButton label={`Dismiss the change to ${item.name} that was not saved`} icon={<CloseIcon />} onClick={() => onDismiss?.(refusal.key)} />}>
      Not saved: {refusal.reason}
    </Message>),
    wrapContent: (content, dragging) => <div className="relative overflow-hidden">
      {offset < 0 && <div data-no-swipe className="absolute inset-y-0 right-0 grid place-items-center bg-ui-tint" style={{ width: Math.max(96, -offset) }}>
        <Button kind="danger" onClick={() => { onOpenChange(false); onRemove(); }}>Remove</Button>
      </div>}
      {offset > 0 && <div aria-hidden="true" className="absolute inset-y-0 left-0 flex w-full items-center bg-ui-main-tint pl-4 font-semibold text-ui-main">
        {item.checked ? "Uncheck" : "In the cart"}
      </div>}
      <div className="relative"
        style={{ touchAction: "pan-y", transform: offset ? `translateX(${offset}px)` : undefined, transition: drag === undefined ? "transform 200ms ease-out" : undefined }}
        onPointerDown={down} onPointerMove={(event) => move(event, dragging)} onPointerUp={() => finish(false)} onPointerCancel={() => finish(true)} onClickCapture={(event) => {
          if (performance.now() < suppressClickUntil.current) { event.preventDefault(); event.stopPropagation(); }
        }}>
        {content}
      </div>
    </div>,
  };
  return sortable
    ? <SortableRow {...props} id={item.id} trailingGrip gripLabel={editing ? undefined : `Reorder ${item.name}`} disabled={reorderDisabled} />
    : <Row {...props} />;
}

function RowEditor({ item, typed, nameInput, amountInput, onClose, onSave, onRemove }: { item: GroceryItem; typed: boolean; nameInput: React.RefObject<HTMLInputElement | null>; amountInput: React.RefObject<HTMLInputElement | null>; onClose: () => void; onSave: Props["onSave"]; onRemove: () => void }) {
  const [name, setName] = useState(item.name);
  const initialAmount = item.amount === undefined ? "" : String(Number(item.amount.toPrecision(6)));
  const [amount, setAmount] = useState(initialAmount);
  const [unit, setUnit] = useState(item.unit ?? "");
  const [error, setError] = useState<string>();
  const [saving, setSaving] = useState(false);
  const closed = useRef(false);
  const editor = useRef<HTMLDivElement>(null);
  const outsidePress = useRef(false);
  const parsed = Number(amount.trim().replace(",", "."));
  function validation() {
    if (!name.trim()) return "Use a name for this item.";
    if (!typed && amount.trim() && (!Number.isFinite(parsed) || parsed <= 0)) return "Use an amount greater than zero.";
    if (!typed && !amount.trim() && item.shares.length) return "Recipe items need an amount.";
  }
  const pointerDown = useEffectEvent((event: globalThis.PointerEvent) => {
    if (event.button !== 0 || !(event.target instanceof Node) || editor.current?.contains(event.target)) return;
    outsidePress.current = true;
    const problem = validation();
    if (problem) {
      setError(problem);
      event.preventDefault();
      event.stopPropagation();
    }
  });
  const clickOutside = useEffectEvent((event: Event) => {
    outsidePress.current = false;
    if (!(event.target instanceof Node) || editor.current?.contains(event.target)) return;
    const problem = validation();
    if (problem) {
      setError(problem);
      event.preventDefault();
      event.stopPropagation();
      return;
    }
    void close(true);
  });
  useEffect(() => {
    const listeners = new AbortController();
    const options = { capture: true, signal: listeners.signal };
    window.addEventListener("pointerdown", (event) => pointerDown(event), options);
    // Keep the editor in place until the press has picked its click target.
    window.addEventListener("click", (event) => clickOutside(event), options);
    window.addEventListener("pointercancel", () => { outsidePress.current = false; }, options);
    window.addEventListener("keydown", () => { outsidePress.current = false; }, options);
    return () => listeners.abort();
  }, []);

  async function close(save: boolean) {
    if (closed.current) return;
    if (!save) { closed.current = true; onClose(); return; }
    const problem = validation();
    if (problem) { setError(problem); return; }
    closed.current = true;
    setSaving(true);
    try {
      await onSave(typed ? { name: name.trim() } : {
        name: name.trim(),
        amount: amount === initialAmount ? item.amount : amount.trim() ? parsed : undefined,
        unit: unit.trim() || undefined,
      });
      onClose();
    } catch (e) {
      closed.current = false;
      setError(e instanceof Error ? e.message : "Couldn't save this item.");
      setSaving(false);
    }
  }
  return <div ref={editor} className="grid gap-2 px-2 py-2" onBlur={(event) => {
    if (!outsidePress.current && !event.currentTarget.contains(event.relatedTarget)) void close(true);
  }} onKeyDown={(event) => {
    // Enter in a field saves, but on a button it presses that button.
    if (event.key === "Enter" && event.target instanceof HTMLButtonElement) return;
    if (event.key === "Enter" || event.key === "Escape") { event.preventDefault(); void close(event.key === "Enter"); }
  }}>
      <TextField ref={nameInput} label={typed ? "Item" : "Name"} hideLabel value={name} disabled={saving} onChange={setName} enterKeyHint="done" />
      <div className="flex flex-wrap items-center gap-2">
        {!typed && <div className="flex min-w-32 flex-1 gap-2">
          <TextField ref={amountInput} label="Amount" hideLabel inputMode="decimal" placeholder="Amount" value={amount} disabled={saving} onChange={setAmount} enterKeyHint="done" />
          <TextField label="Unit" hideLabel suggestions={["g", "kg", "ml", "l", "tsp", "tbsp", "pcs"]} placeholder="unit" value={unit} disabled={saving} onChange={setUnit} enterKeyHint="done" autoCapitalize="none" />
        </div>}
        <div className="ml-auto flex gap-2">
          <Button kind="danger" disabled={saving} onClick={() => { closed.current = true; onClose(); onRemove(); }}>Remove</Button>
          <Button kind="main" disabled={saving} onClick={() => void close(true)}>Done</Button>
        </div>
      </div>
      {error && <Message kind="error">{error}</Message>}
      <ul className="text-ui-small text-ui-muted">{item.shares.map((share, index) => <li key={index}>{share.recipeName}{share.planName && ` · ${share.planName}`} — {formatAmount(share.amount, item.unit)}</li>)}</ul>
    </div>
}
