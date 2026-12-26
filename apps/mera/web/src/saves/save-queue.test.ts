import { describe, expect, test } from "vitest";
import { SaveRejected } from "./api";
import { addAmount, addSave, emptyQueue, finish, giveUp, refuse, sending } from "./save-queue";
import type { Save, SaveQueue } from "./save-queue";

const save = (conflict = "Refused"): Save => ({ write: () => Promise.resolve(), conflict });
const amount = (id: string, grosz: number | null) => ({ ...save(`${id} refused`), amount: { id, grosz } });

// What each row shows, and what is still to be sent.
const shown = ({ unsaved }: SaveQueue) => Object.fromEntries([...unsaved].map(([id, { grosz }]) => [id, grosz]));
const told = (saves: readonly Save[]) => saves.map((each) => each.amount ? `${each.amount.id}=${each.amount.grosz}` : each.conflict);
const sent = ({ queue }: SaveQueue) => told(queue);

test("an amount waits for the save that runs, and shows until Mera has it", () => {
  const first = amount("a", 100);
  const second = amount("b", 200);
  let queue = addAmount(addAmount(emptyQueue, first, 0), second, 0);
  expect(sent(queue)).toEqual(["a=100", "b=200"]);
  queue = finish(queue, first);
  expect(sent(queue)).toEqual(["b=200"]);
  expect(shown(queue)).toEqual({ b: 200 });
  expect(finish(queue, second)).toEqual(emptyQueue);
});

test("an amount changed again while it is sent is sent after it, even back to what Mera held", () => {
  const first = amount("a", 100);
  const back = amount("a", 0);
  let queue = addAmount(addAmount(emptyQueue, first, 0), back, 0);
  expect(sent(queue)).toEqual(["a=100", "a=0"]);
  queue = finish(queue, first);
  expect(shown(queue)).toEqual({ a: 0 });
  expect(sent(queue)).toEqual(["a=0"]);
});

test("an amount changed again while it waits is sent once, as it is now", () => {
  const queue = addAmount(addAmount(addSave(emptyQueue, save("order")), amount("a", 100), 0), amount("a", 300), 0);
  expect(sent(queue)).toEqual(["order", "a=300"]);
  // Back to what Mera holds leaves nothing to send.
  expect(sent(addAmount(queue, amount("a", 0), 0))).toEqual(["order"]);
  expect(shown(addAmount(queue, amount("a", 0), 0))).toEqual({});
});

test("a refused amount stays with its reason while other saves go on, until it is corrected or given up", () => {
  const first = amount("a", 100);
  let queue = refuse(addAmount(addAmount(emptyQueue, first, 0), amount("b", 200), 0), first, new SaveRejected());
  expect(sent(queue)).toEqual(["b=200"]);
  expect(queue.unsaved.get("a")).toEqual({ grosz: 100, refusal: "a refused" });
  expect(queue.refusal).toBeUndefined();

  const corrected = addAmount(queue, amount("a", 50), 0);
  expect(corrected.unsaved.get("a")).toEqual({ grosz: 50 });
  expect(sent(corrected)).toEqual(["b=200", "a=50"]);

  queue = giveUp(queue, "a");
  expect(shown(queue)).toEqual({ b: 200 });
  expect(sent(queue)).toEqual(["b=200"]);
});

test("a refused amount shows Mera's own reason when it gives one", () => {
  const first = amount("a", 100);
  expect(refuse(addAmount(emptyQueue, first, 0), first, new SaveRejected("Zamknięty")).unsaved.get("a")).toEqual({ grosz: 100, refusal: "Zamknięty" });
});

test("a refused amount that was changed again meanwhile gives way to the newer one", () => {
  const first = amount("a", 100);
  const queue = refuse(addAmount(addAmount(emptyQueue, first, 0), amount("a", 50), 0), first, new SaveRejected());
  expect(queue.unsaved.get("a")).toEqual({ grosz: 50 });
  expect(sent(queue)).toEqual(["a=50"]);
});

test("giving up an amount drops every change of it, and leaves the others", () => {
  const queue = giveUp(addAmount(addAmount(addAmount(emptyQueue, amount("a", 1), 0), amount("b", 2), 0), amount("a", 3), 0), "a");
  expect(sent(queue)).toEqual(["b=2"]);
  expect(shown(queue)).toEqual({ b: 2 });
});

test("another refused save leaves the queue with its reason and Mera's answer, which the next save clears", () => {
  const order = save("Not reordered");
  const rejection = new SaveRejected();
  const queue = refuse(addSave(emptyQueue, order), order, rejection);
  expect(queue).toMatchObject({ queue: [], refusal: { conflict: "Not reordered" } });
  expect(queue.refusal?.rejection).toBe(rejection);
  expect(addSave(queue, save()).refusal).toBeUndefined();
});

test("a screen's changes are sent one at a time, unless its rows save side by side", () => {
  const add = (empty: SaveQueue) => addAmount(addAmount(empty, amount("a", 1), 0), amount("b", 2), 0);
  expect(told(sending(add(emptyQueue)))).toEqual(["a=1"]);
  expect(told(sending(add({ ...emptyQueue, isSideBySide: true })))).toEqual(["a=1", "b=2"]);
});

describe("rows that save side by side", () => {
  const empty: SaveQueue = { ...emptyQueue, isSideBySide: true };

  test("a row's own amounts still go one after the other, and only the newest that waits", () => {
    const first = amount("a", 1);
    let queue = addAmount(addAmount(addAmount(addAmount(empty, amount("b", 9), 0), first, 0), amount("a", 2), 0), amount("a", 0), 0);
    expect(sent(queue)).toEqual(["b=9", "a=1", "a=0"]);
    expect(told(sending(queue))).toEqual(["b=9", "a=1"]);
    queue = finish(queue, first);
    expect(told(sending(queue))).toEqual(["b=9", "a=0"]);
    expect(shown(queue)).toEqual({ a: 0, b: 9 });
  });

  test("a change of another kind waits for every amount before it, and is sent alone", () => {
    const [a, b, order] = [amount("a", 1), amount("b", 2), save("order")];
    let queue = addAmount(addSave(addAmount(addAmount(empty, a, 0), b, 0), order), amount("c", 3), 0);
    expect(told(sending(queue))).toEqual(["a=1", "b=2"]);
    queue = finish(queue, a);
    expect(told(sending(queue))).toEqual(["b=2"]);
    queue = refuse(queue, b, new SaveRejected());
    expect(told(sending(queue))).toEqual(["order"]);
    expect(told(sending(finish(queue, order)))).toEqual(["c=3"]);
  });
});
