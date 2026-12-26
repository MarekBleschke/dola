import { expect, test } from "vitest";
import { sendingSteps, type WaitingChange } from "./waitingChanges";

const edit = (key: string, itemId: number, fields: { name?: string; amount?: number | null; unit?: string }): WaitingChange =>
  ({ kind: "edit", key, madeAt: "2026-11-14T09:00:00Z", itemId, ...fields });

test("successive edits of one item go as one edit with each field at its last value, under the last key", () => {
  const steps = sendingSteps([edit("a", 1, { name: "Oat milk", amount: 2 }), edit("b", 1, { amount: null }), edit("c", 1, { unit: "" })]);
  expect(steps.map((step) => step.kind === "edit" ? step.edit : step.kind)).toEqual([{ key: "c", itemId: 1, name: "Oat milk", clearAmount: true, unit: "" }]);
  expect(steps[0]?.changes.map((change) => change.key)).toEqual(["a", "b", "c"]);
});

test("edits of different items, or with another change between them, go one by one in order", () => {
  const steps = sendingSteps([
    edit("a", 1, { name: "Oat milk" }),
    edit("b", 2, { amount: 3 }),
    { kind: "check", key: "k", madeAt: "2026-11-14T09:00:00Z", itemId: 2, checked: true },
    edit("c", 2, { name: "Lemons" }),
  ]);
  expect(steps.map((step) => step.kind === "edit" ? step.edit : step.kind)).toEqual([
    { key: "a", itemId: 1, name: "Oat milk" }, { key: "b", itemId: 2, amount: 3 }, "checks", { key: "c", itemId: 2, name: "Lemons" },
  ]);
});
