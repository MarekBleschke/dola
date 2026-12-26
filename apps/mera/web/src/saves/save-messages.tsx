import { Button, Message } from "@marekbleschke/ui";
import type { ReactNode } from "react";
import type { useSaveRecoveries } from "./save-recovery";

type Recovery = ReturnType<ReturnType<typeof useSaveRecoveries>["of"]>;

export type SaveState = Pick<Recovery, "check" | "retry" | "reset"> & {
  // waiting is a change that can't be sent before an amount that is stuck in its row.
  status: Recovery["status"] | "rejected" | "waiting";
  // Why Mera refused it, and what to do.
  conflict?: ReactNode;
};

// How a save is going, and what the user can do about one that wasn't confirmed or was
// refused. Keep it on the screen while there is nothing to say, so that a screen reader
// announces what comes next.
export function SaveMessages({ recovery, onReturn = recovery.reset, onGiveUp }: {
  recovery: SaveState;
  // Goes back to editing after a refused save. It has to reset the recovery too.
  onReturn?: () => void;
  // Forgets the change. Offered once it is known that Mera doesn't have it.
  onGiveUp?: () => void;
}) {
  const { status, conflict } = recovery;
  const giveUp = onGiveUp && <Button onClick={onGiveUp}>Porzuć zmianę</Button>;
  return (
    <div>
      <Message kind="status" actions={status === "retry" && <><Button onClick={recovery.retry}>Ponów zapis</Button>{giveUp}</>}>
        {status === "saving" ? "Zapisywanie…"
          : status === "checking" ? "Sprawdzanie stanu zapisu…"
            : status === "retry" ? "Sprawdzono stan zapisu. Zmiana nadal czeka na zapis."
              : status === "waiting" ? "Zmiana czeka na niezapisaną kwotę. Najpierw dokończ zapis tej kwoty albo ją porzuć."
                : undefined}
      </Message>
      {status === "unconfirmed" && (
        <Message kind="error" actions={<Button onClick={recovery.check}>Sprawdź zapis</Button>}>
          Zapis niepotwierdzony. Sprawdź połączenie z Merą.
        </Message>
      )}
      {status === "rejected" && (
        <Message kind="error" actions={giveUp ?? <Button onClick={onReturn}>Wróć do edycji</Button>}>
          {conflict ?? "Nie można zapisać zmiany. Sprawdź aktualne dane."}
        </Message>
      )}
    </div>
  );
}
