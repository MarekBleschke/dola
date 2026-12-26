import type { SaveRejected } from "./api";

// The changes a screen sends to Mera, one after the other, and the amounts edited in their
// rows until Mera has them. useSaves runs it.

export type Save = {
  write: (saveId: string) => Promise<void>;
  // What to say when Mera refuses it without a reason of its own.
  conflict: string;
  afterSave?: () => void;
  // Whether Mera has it, for a change that Mera keeps no receipt of. Asked after a lost answer.
  // Throws SaveRejected when Mera holds something newer, which sending it again would undo.
  wasApplied?: () => Promise<boolean>;
  // The row and the amount it shows until Mera has it, when it saves one.
  amount?: { id: string; grosz: number | null };
  // The new order of the rows, when it saves one.
  order?: string[];
};

export type SaveQueue = {
  // In the order the user made them.
  queue: readonly Save[];
  // The amounts Mera doesn't have yet, by row, with the reason when it refused one.
  unsaved: ReadonlyMap<string, { grosz: number | null; refusal?: string }>;
  // Why Mera refused the last change of another kind, and its answer, which may say more.
  refusal?: { conflict: string; rejection: SaveRejected };
  // Whether rows save at the same time. Without it, everything is sent one after the other.
  isSideBySide?: boolean;
};

export const emptyQueue: SaveQueue = { queue: [], unsaved: new Map() };

// What is being sent: the first change. Side by side, it is the first amount of each row up to
// the first change of another kind, which waits for them all and is then sent alone. What is
// added later goes after what is here, so a change in this list stays in it until it is done.
export function sending({ queue, isSideBySide }: SaveQueue): readonly Save[] {
  const other = queue.findIndex(({ amount }) => !amount);
  if (!isSideBySide || other === 0) return queue.slice(0, 1);
  const amounts = other === -1 ? queue : queue.slice(0, other);
  return amounts.filter((save, index) => amounts.findIndex(({ amount }) => amount?.id === save.amount?.id) === index);
}

// An amount shows in its row at once, and takes the place of one of the same row that waits.
export function addSave(state: SaveQueue, save: Save): SaveQueue {
  const { amount } = save;
  const added = { ...state, refusal: undefined };
  if (!amount) return { ...added, queue: [...state.queue, save] };
  return { ...added, queue: [...withoutWaiting(state, amount.id), save], unsaved: new Map(state.unsaved).set(amount.id, { grosz: amount.grosz }) };
}

// An amount the user typed. saved is the one Mera holds, as the screen last read it.
export function addAmount(state: SaveQueue, save: Save & Required<Pick<Save, "amount">>, saved: number | null): SaveQueue {
  const { id, grosz } = save.amount;
  // What is being sent may reach Mera, so even the old amount has to follow it.
  const isSending = sending(state).some(({ amount }) => amount?.id === id);
  if (grosz !== saved || isSending) return addSave(state, save);
  return { ...state, refusal: undefined, queue: withoutWaiting(state, id), unsaved: without(state.unsaved, id) };
}

// Mera has the change, and the screen has read it back.
export function finish(state: SaveQueue, save: Save): SaveQueue {
  const queue = state.queue.filter((each) => each !== save);
  return { ...state, queue, unsaved: save.amount && !isWaiting(queue, save.amount.id) ? without(state.unsaved, save.amount.id) : state.unsaved };
}

// Mera refused the change. An amount stays in its row, to be corrected or given up.
export function refuse(state: SaveQueue, save: Save, rejection: SaveRejected): SaveQueue {
  const queue = state.queue.filter((each) => each !== save);
  if (!save.amount) return { ...state, queue, refusal: { conflict: save.conflict, rejection } };
  const { id, grosz } = save.amount;
  return { ...state, queue, unsaved: isWaiting(queue, id) ? state.unsaved : new Map(state.unsaved).set(id, { grosz, refusal: rejection.message || save.conflict }) };
}

// Forgets a row's amount, so that the row shows what Mera holds.
export function giveUp(state: SaveQueue, id: string): SaveQueue {
  return { ...state, queue: state.queue.filter(({ amount }) => amount?.id !== id), unsaved: without(state.unsaved, id) };
}

// Forgets a change of another kind, which leaves the amounts alone.
export function drop(state: SaveQueue, save: Save): SaveQueue {
  return { ...state, queue: state.queue.filter((each) => each !== save) };
}

// Only the newest of a row's amounts that still wait is worth sending.
function withoutWaiting(state: SaveQueue, id: string) {
  const sent = sending(state);
  return state.queue.filter((save) => save.amount?.id !== id || sent.includes(save));
}

const isWaiting = (queue: readonly Save[], id: string) => queue.some(({ amount }) => amount?.id === id);

const without = (unsaved: SaveQueue["unsaved"], id: string) => new Map([...unsaved].filter(([key]) => key !== id));
