import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { Button, IconButton } from "./Button";
import { CheckIcon, CloseIcon } from "./icons";

export type InlineConfirmProps = {
  // Names the item too when it isn't clear from around it, such as "Undo the purchase: Lamp".
  label: string;
  // Shown in place of the label, which is then only spoken.
  icon?: ReactNode;
  // Asked in place of the button, such as "Undo?".
  question: string;
  // The spoken labels of the check and the ×.
  confirmLabel: string;
  cancelLabel: string;
  onConfirm: () => void;
  // danger removes something.
  kind?: "plain" | "danger";
  disabled?: boolean;
};

// Runs after asking on the spot, for an action that is easy to press by mistake. To delete
// something, use InlineDelete.
export function InlineConfirm({ label, icon, question, confirmLabel, cancelLabel, onConfirm, kind = "plain", disabled }: InlineConfirmProps) {
  const [asking, setAsking] = useState(false);
  const questionId = useId();
  const root = useRef<HTMLSpanElement>(null);
  const wasAsking = useRef(false);

  // The button and the question take each other's place, so the focus moves along: to
  // the ×, which is the last button, or back to the one that asks.
  useEffect(() => {
    if (wasAsking.current !== asking) root.current?.querySelector<HTMLElement>("button:last-of-type")?.focus({ preventScroll: true });
    wasAsking.current = asking;
  }, [asking]);

  if (!asking) {
    const ask = { disabled, onClick: () => setAsking(true) };
    return (
      <span ref={root} data-ui-inline-confirm className="inline-flex">
        {icon ? <IconButton kind={kind} label={label} icon={icon} {...ask} /> : <Button kind={kind} {...ask}>{label}</Button>}
      </span>
    );
  }
  return (
    <span ref={root} data-ui-inline-confirm role="group" aria-labelledby={questionId} className={`inline-flex items-center text-ui-label ${kind === "danger" ? "text-ui-danger" : "text-ui-content"}`}
      onKeyDown={(event) => {
        if (event.key !== "Escape") return;
        // The key is used here, so it doesn't close a popup.
        event.preventDefault();
        setAsking(false);
      }}>
      <span id={questionId} className="mr-1 min-w-0 wrap-anywhere">{question}</span>
      <IconButton kind={kind} label={confirmLabel} icon={<CheckIcon />} onClick={() => { setAsking(false); onConfirm(); }} />
      <IconButton label={cancelLabel} icon={<CloseIcon />} onClick={() => setAsking(false)} />
    </span>
  );
}
