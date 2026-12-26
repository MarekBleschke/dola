import { expect, it } from "vitest";
import { rejectionOf } from "./refusal";

it("says which month to open first", () => {
  expect(rejectionOf({ errors: [{ value: { reason: "month-finished", month: "2026-03" } }] }).message)
    .toBe("Ta zmiana dotyczy zamkniętego miesiąca. Najpierw otwórz ponownie: Marzec 2026.");
});

it("names the item that refuses when the user changes something else", () => {
  expect(rejectionOf({ errors: [{ value: { reason: "contribution-before-opening", month: "2026-03", item: "FWN" } }] }).message)
    .toMatch(/^FWN: Saldo tej pozycji zaczyna się później: Marzec 2026\./);
  expect(rejectionOf({ errors: [{ value: { reason: "deleted-with-balance", month: "2026-03" } }] }).message)
    .toMatch(/^Pozycja jest usunięta od: Marzec 2026\./);
});

it("leaves the words to the screen when Mera gives no reason, or one it doesn't know", () => {
  for (const problem of [undefined, {}, { errors: [{}] }, { errors: [{ value: { reason: "new-one" } }] }]) {
    expect(rejectionOf(problem).message).toBe("");
  }
});
