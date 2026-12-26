import { useEffect, useEffectEvent, useRef, useState } from "react";
import type { ReactNode } from "react";
import type { Read } from "../reads/reads";
import type { SaveRejected } from "./api";
import { addAmount, addSave, drop, emptyQueue, finish, giveUp, refuse, sending } from "./save-queue";
import type { Save, SaveQueue } from "./save-queue";
import type { SaveState } from "./save-messages";
import { useSaveRecoveries } from "./save-recovery";

// Saves a screen's changes one after the other. An amount edited in its row can be changed
// while another one saves: it waits for its turn, and nothing typed is lost. A screen has
// one useSaves for all its rows. read is what the screen shows. It is read again after each
// save, by a read that starts after it.
// With isSideBySide, amounts of different rows are sent at the same time, and one that is
// stuck leaves the other rows' amounts alone. Every other change still waits for them all.
export function useSaves(read: Pick<Read<unknown>, "refresh">, { isSideBySide = false } = {}) {
  const recoveries = useSaveRecoveries<Save>();
  const [state, setState] = useState<SaveQueue>({ ...emptyQueue, isSideBySide });
  const { queue, unsaved } = state;
  // The rows whose open field holds a text that isn't an amount, so there is nothing to save.
  const [wrong, setWrong] = useState<ReadonlySet<string>>(new Set());
  const sent = sending(state);
  const amountBeingSent = (id: string) => sent.find(({ amount }) => amount?.id === id);
  // It may need the user, or has to be checked first.
  const isStuck = (save: Save) => !["saving", undefined].includes(recoveries.of(save).status);
  const hasStuck = sent.some(isStuck);
  const hasOther = queue.some(({ amount }) => !amount);

  // Each is started once, whatever React has rendered by then. Only the user sends it again.
  const started = useRef(new WeakSet<Save>());
  const send = useEffectEvent((saves: readonly Save[]) => {
    for (const save of saves) {
      if (started.current.has(save)) continue;
      started.current.add(save);
      recoveries.start(save, {
        write: save.write,
        refresh: async () => {
          await read.refresh();
          setState((now) => finish(now, save));
          save.afterSave?.();
        },
        refreshAfterRejection: async () => { await read.refresh(); },
        onRejected: (rejection) => setState((now) => refuse(now, save, rejection)),
        verifyAfterFailure: true,
        wasApplied: save.wasApplied,
      });
    }
  });
  useEffect(() => {
    send(sending(state));
  }, [state]);

  // Mera doesn't have every change yet, so leaving the screen could lose one. A refused
  // amount counts until it is corrected or given up.
  const busy = queue.length > 0 || unsaved.size > 0;
  // Apart from a save, so a failure shows nothing.
  const readAgain = () => { void read.refresh().catch(() => undefined); };
  const forget = (id: string) => setState((now) => giveUp(now, id));

  // For an amount that isn't being sent: refused, or known not to have reached Mera.
  const onGiveUp = (id: string) => () => {
    const save = amountBeingSent(id);
    if (save) recoveries.of(save).reset();
    forget(id);
    // Mera may hold something else by now.
    readAgain();
  };

  // For another change that is known not to have reached Mera. Its draft is the screen's, and stays.
  const onDrop = (save: Save) => () => {
    recoveries.of(save).reset();
    setState((now) => drop(now, save));
    readAgain();
  };

  // How the save of a row's amount is going, while the row has to say something about it.
  function amountMessages(id: string): { recovery: SaveState; onGiveUp: () => void } | undefined {
    const save = amountBeingSent(id);
    if (save && isStuck(save)) return { recovery: recoveries.of(save), onGiveUp: onGiveUp(id) };
    const refusal = unsaved.get(id)?.refusal;
    return refusal === undefined ? undefined : { recovery: { ...settled, status: "rejected", conflict: refusal }, onGiveUp: onGiveUp(id) };
  }

  return {
    busy,
    // What shows the screen's rows for another month or year has to wait: it would throw away
    // a change, a wrong text, or the message about a change that Mera refused.
    held: busy || state.refusal !== undefined || wrong.size > 0,
    // No other change can start: one waits for the user, or will change the rows. An amount
    // that is being saved blocks nothing.
    blocked: hasStuck || hasOther,
    // The same for the amount of a row: side by side, one that waits for the user stops only its own.
    isAmountBlocked: (id: string) => {
      const save = amountBeingSent(id);
      return hasOther || (isSideBySide ? save !== undefined && isStuck(save) : hasStuck);
    },
    save: (save: Save) => setState((now) => addSave(now, save)),
    // Saves an amount edited in its row, where Mera holds saved. The same amount is skipped.
    saveAmount: (id: string, grosz: number | null, saved: number | null, save: Pick<Save, "write" | "conflict">) =>
      setState((now) => addAmount(now, { ...save, amount: { id, grosz } }, saved)),
    // What a row shows: the amount as the user left it, until Mera has it.
    amount: (id: string, saved: number | null) => {
      const change = unsaved.get(id);
      return change ? change.grosz : saved;
    },
    // Drops a row's amount, for a change that takes the row away.
    forget,
    // The order the user left the rows in, until Mera has it.
    order: queue.findLast(({ order }) => order)?.order ?? [],
    // Whether a row's open field holds a wrong text. AmountValue reports it.
    hasWrong: wrong.size > 0,
    reportWrong: (id: string, isWrong: boolean) => setWrong((now) => {
      const next = new Set(now);
      if (isWrong) next.add(id);
      else next.delete(id);
      return next;
    }),
    amountMessages,
    // The same for the screen: every other save, and the amounts whose row is gone. explain
    // can say more about a refused change than its conflict does, from Mera's answer.
    messages(rowIds: string[], explain?: (rejection: SaveRejected) => ReactNode): { recovery: SaveState; onGiveUp?: () => void } {
      const gone = [...sent.map(({ amount }) => amount?.id), ...unsaved.keys()].find((id) => id !== undefined && !rowIds.includes(id) && amountMessages(id));
      const lost = gone === undefined ? undefined : amountMessages(gone);
      if (lost) return lost;
      // A row says itself what its amount needs, but not that another change waits for it.
      const isWaiting = hasStuck && hasOther && sent.every(({ amount }) => amount);
      if (isWaiting) return { recovery: { ...settled, status: "waiting" } };
      const save = sent.find((each) => !each.amount || !isStuck(each));
      if (save) return { recovery: recoveries.of(save), onGiveUp: save.amount ? undefined : onDrop(save) };
      if (sent.length === 0 && state.refusal !== undefined) {
        const { conflict, rejection } = state.refusal;
        return { recovery: { ...settled, status: "rejected", conflict: explain?.(rejection) ?? (rejection.message || conflict), reset: () => setState((now) => ({ ...now, refusal: undefined })) } };
      }
      return { recovery: settled };
    },
  };
}

// Nothing is being sent, and there is nothing to check or to send again.
const settled: SaveState = { status: undefined, check: () => undefined, retry: () => undefined, reset: () => undefined };

export type Saves = ReturnType<typeof useSaves>;
