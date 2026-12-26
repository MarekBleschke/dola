import { EditableValue } from "@marekbleschke/ui";
import type { TypedNumber } from "@marekbleschke/ui";
import { useEffect, useRef } from "react";
import { plnFormat, plnUnit } from "./amount";
import { SaveMessages } from "../saves/save-messages";
import type { Saves } from "../saves/saves";

// An amount edited in its row: Enter or leaving the field saves it once, and Escape undoes
// the edit. The row shows it at once, and keeps it until Mera has it or the user gives it
// up. Put an AmountMessages with the same id in the row's notes.
export function AmountValue({ id, label, saved, check, change, saves }: {
  id: string;
  // Spoken before the amount. Names the row too.
  label: string;
  // The amount Mera holds, as the screen last read it.
  saved: number | null;
  // What is wrong with a typed amount.
  check: (value: TypedNumber) => string | undefined;
  // How to save it, called only with an amount that check lets through.
  change: (grosz: number | null) => { write: (saveId: string) => Promise<void>; conflict: string };
  saves: Saves;
}) {
  const root = useRef<HTMLSpanElement>(null);
  const isAsking = saves.amountMessages(id) !== undefined;
  const wasAsking = useRef(false);

  // The button that settled the save goes with its message, so the focus comes back here.
  useEffect(() => {
    if (wasAsking.current && !isAsking && document.activeElement === document.body) {
      root.current?.querySelector("button")?.focus({ preventScroll: true });
    }
    wasAsking.current = isAsking;
  }, [isAsking]);

  return (
    <span ref={root} className="contents">
      <EditableValue label={label} value={saves.amount(id, saved)} format={plnFormat} unit={plnUnit} check={check} disabled={saves.isAmountBlocked(id)}
        onSave={(grosz) => saves.saveAmount(id, grosz, saved, change(grosz))}
        onWrong={(isWrong) => saves.reportWrong(id, isWrong)} />
    </span>
  );
}

// What went wrong with saving a row's amount, and what the user can do about it.
export function AmountMessages({ id, saves }: { id: string; saves: Saves }) {
  const messages = saves.amountMessages(id);
  return messages && <SaveMessages {...messages} />;
}
