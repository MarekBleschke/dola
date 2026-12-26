import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import type { NumberFormat, TypedNumber } from "./NumberField";
import { OpenValue } from "./openValue";
import { ValueButton } from "./ValueButton";

export type EditableValueProps = {
  // Spoken before the value, such as "Rent".
  label: string;
  // null is missing, and shows as a dash.
  value: number | null;
  format: NumberFormat;
  // Shown after the number, such as "zł" or "g".
  unit?: string;
  // What is wrong with a typed value, or undefined when it can be saved. A text that
  // can't be read is never saved, so it needs a message too.
  check: (value: TypedNumber) => string | undefined;
  // Called only with a value the user changed, and once for each. A field left as it was
  // opened saves nothing, even when a newer value came in meanwhile. Show that value at once, before it
  // is saved, or the old one comes back.
  onSave: (value: number | null) => void;
  // It doesn't open for now, such as while something else saves, and keeps the focus. A
  // field that is open already stays open, so that nothing typed is lost. A value that
  // can never change here, such as in a locked month, is a text.
  disabled?: boolean;
  // Whether the open field holds a wrong text: true once its error shows, and false when it
  // is corrected, undone or gone. Nothing saves it, so hold what would throw it away.
  onWrong?: (isWrong: boolean) => void;
};

// A number that reads as text until it is tapped. Enter or leaving the field saves,
// Escape undoes the edit, and a wrong value keeps the field open. A press elsewhere leaves the
// field only as it ends: closing it, its error and what the app shows for the change all move
// what is around it, and the press would miss what it started on.
export function EditableValue({ label, value, format, unit, check, onSave, disabled, onWrong }: EditableValueProps) {
  // The text of the open field, and what it opened with: the value may change meanwhile.
  // The text is checked once the user tries to save it.
  const [draft, setDraft] = useState<{ text: string; checked: boolean; opened: { text: string; value: number | null } }>();
  const button = useRef<HTMLButtonElement>(null);
  const focusButton = useRef(false);
  const isPressed = useRef(false);
  const leavesOnRelease = useRef(false);

  const read = draft && format.read(draft.text);
  const shown = value === null ? "" : format.show(value);
  const isOpen = draft !== undefined;
  const isWrong = draft?.checked === true && (read === undefined || check(read) !== undefined);

  useEffect(() => {
    if (!draft && focusButton.current) button.current?.focus({ preventScroll: true });
    focusButton.current = false;
  }, [draft]);

  const reportWrong = useEffectEvent((wrong: boolean) => onWrong?.(wrong));
  // Before the browser goes on, as the click of the press that left the field follows at once.
  useLayoutEffect(() => {
    if (!isWrong) return;
    reportWrong(true);
    return () => reportWrong(false);
  }, [isWrong]);

  const onRelease = useEffectEvent(() => {
    isPressed.current = false;
    if (!leavesOnRelease.current) return;
    leavesOnRelease.current = false;
    save(false);
  });
  useEffect(() => {
    if (!isOpen) return;
    const closed = new AbortController();
    const options = { capture: true, signal: closed.signal };
    // A finger's press is told as a mouse's too, once it is lifted.
    window.addEventListener("mousedown", ({ button }) => { isPressed.current = button === 0; }, options);
    // A dragged link or an opened context menu ends a press without a mouseup. A key is for
    // one whose end never came.
    for (const end of ["mouseup", "dragend", "contextmenu", "keydown"]) window.addEventListener(end, () => onRelease(), options);
    return () => {
      closed.abort();
      isPressed.current = false;
      leavesOnRelease.current = false;
    };
  }, [isOpen]);

  function close(byKey: boolean) {
    focusButton.current = byKey;
    setDraft(undefined);
  }
  function save(byKey: boolean) {
    if (!draft) return;
    // Text that wasn't touched saves nothing, even where it shows fewer decimals.
    if (draft.text !== draft.opened.text) {
      if (read === undefined || check(read) !== undefined) return setDraft({ ...draft, checked: true });
      if (read !== draft.opened.value && read !== value) onSave(read);
    }
    close(byKey);
  }
  function leave() {
    if (isPressed.current) leavesOnRelease.current = true;
    else save(false);
  }

  if (!draft) {
    return (
      <ValueButton ref={button} label={label} value={value === null ? null : unit ? `${shown} ${unit}` : shown} disabled={disabled}
        onClick={() => setDraft({ text: shown, checked: false, opened: { text: shown, value } })} />
    );
  }
  return (
    <OpenValue label={label} unit={unit} text={draft.text} isWrong={isWrong} error={draft.checked ? check(read) : undefined}
      autoFocus onType={(text) => setDraft({ ...draft, text })} onLeave={leave} onEnter={() => save(true)} onEscape={() => close(true)} />
  );
}
