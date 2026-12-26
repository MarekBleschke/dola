import { describe, expect, it, test } from "vitest";
import { chosenOther, editDraft, editedIn, isTransfer, kindsFor, newDraft, othersFor, problemsOf, transactionFrom, transactionTexts } from "./transactions";
import type { ItemKind } from "./snapshot-popup";
import type { SnapshotEntry, Transaction } from "./api";

const entry = (kind: ItemKind, amountGrosz: number | null = 100): SnapshotEntry =>
  ({ item: { id: "item", name: "Pozycja", kind, accountId: null }, amountGrosz, startGrosz: null, transactions: [] });
const repair: Transaction = { id: "repair", day: "2026-03-10", amountGrosz: -15000, description: "Auto", isOpening: false };
const opening: Transaction = { id: "first", day: "2026-03-01", amountGrosz: 700, description: "", isOpening: true };
const contributed: Transaction = { ...repair, id: "savings", amountGrosz: 80000, description: "", contribution: { entryId: "savings", entryName: "Na wakacje" } };
// An item with an ID of its own, which holdings back when it is a skarbonka.
const named = (id: string, kind: ItemKind, holdingIds?: string[], amountGrosz: number | null = 100): SnapshotEntry => {
  const { item, ...rest } = entry(kind, amountGrosz);
  return { ...rest, item: { ...item, id, name: id, holdingIds } };
};
const household = [
  named("bank", "account"), named("lokata", "deposit"), named("portfel", "cash"), named("kredyt", "liability"), named("nowe", "cash", undefined, null),
  named("fwn", "fund", ["bank", "lokata"]), named("fwd", "fund", ["bank"]), named("osobno", "fund"),
];
const draft = (part: object) => ({ ...newDraft(entry("account"), "2026-03", "2026-03-15"), ...part });

it("offers setting the amount first for what has a valuation, and alone for an item without a balance", () => {
  expect(kindsFor(entry("account"), [])).toEqual(["deposit", "withdrawal", "set"]);
  expect(kindsFor(entry("liability"), [])).toEqual(["withdrawal", "deposit", "set"]);
  for (const kind of ["investment", "asset"] as const) expect(kindsFor(entry(kind), [])[0]).toBe("set");
  expect(kindsFor(entry("cash", null), [])).toEqual(["set"]);
});

test.each<[Transaction, ItemKind, string, string]>([
  [repair, "account", "Auto", "10 marca · Wypłata"],
  [{ ...repair, description: "" }, "account", "Wypłata", "10 marca"],
  [{ ...repair, description: "" }, "liability", "Spłata", "10 marca"],
  [{ ...repair, amountGrosz: 5 }, "liability", "Auto", "10 marca · Zwiększenie długu"],
  [opening, "liability", "Saldo początkowe", "1 marca"],
  [{ ...opening, description: "Z Excela" }, "cash", "Z Excela", "1 marca · Saldo początkowe"],
  [contributed, "fund", "Na wakacje", "10 marca · Budżet"],
])("%o of %s is called %s", (transaction, kind, name, detail) => {
  expect(transactionTexts(transaction, kind)).toEqual({ name, detail });
});

it("offers a transfer to the items that count in net worth, or from a backed skarbonka to another", () => {
  const targets = (id: string) => household.filter(({ item }) => item.id === id).flatMap((each) => othersFor("transfer", each, household)).map(({ item }) => item.id);
  expect(targets("bank")).toEqual(["lokata", "portfel", "kredyt", "osobno"]);
  expect(targets("osobno")).toEqual(["bank", "lokata", "portfel", "kredyt"]);
  expect(targets("fwn")).toEqual(["fwd"]);
  const kinds = (kind: ItemKind) => kindsFor(named("own", kind), household);
  expect(kinds("account")).toEqual(["deposit", "withdrawal", "transfer", "set"]);
  expect(kinds("liability")).toEqual(["withdrawal", "deposit", "transfer", "set"]);
  expect(kinds("asset")).toEqual(["set", "deposit", "withdrawal", "transfer"]);
  expect(kindsFor(named("own", "cash", undefined, null), household)).toEqual(["set"]);
});

it("offers a skarbonka's deposit and withdrawal also what backs it, the only one already chosen", () => {
  const fwn = named("fwn", "fund", ["bank", "lokata"]);
  const fwd = named("fwd", "fund", ["bank"]);
  expect(othersFor("deposit", fwn, household).map(({ item }) => item.id)).toEqual(["bank", "lokata"]);
  expect(othersFor("set", fwn, household)).toEqual([]);
  expect(othersFor("withdrawal", named("bank", "account"), household)).toEqual([]);
  const chosen = (part: object, of: SnapshotEntry) => chosenOther(draft(part), of, household)?.item.id;
  expect(chosen({ kind: "deposit" }, fwd)).toBeUndefined();
  expect(chosen({ kind: "deposit", isAlsoOnOther: true }, fwd)).toBe("bank");
  expect(chosen({ kind: "deposit", isAlsoOnOther: true }, fwn)).toBeUndefined();
  expect(chosen({ kind: "deposit", isAlsoOnOther: true, otherId: "lokata" }, fwn)).toBe("lokata");
  // One chosen for the other kind doesn't stay.
  expect(chosen({ kind: "transfer", otherId: "lokata" }, named("fwn", "fund", ["bank"]))).toBe("fwd");
});

test.each<[number, ItemKind, number, ItemKind, boolean, string]>([
  [-5, "account", 5, "cash", true, "Przelew na: Inne"],
  [5, "account", -5, "cash", true, "Przelew z: Inne"],
  [-5, "account", -5, "liability", true, "Przelew na: Inne"],
  [-5, "liability", -5, "account", true, "Przelew z: Inne"],
  [5, "liability", 5, "account", true, "Przelew na: Inne"],
  [-5, "fund", -5, "account", false, "Wypłata"],
  [5, "account", 5, "fund", false, "Wpłata"],
])("%i of %s with %i of %s is a transfer: %s, called %s", (amountGrosz, kind, otherGrosz, otherKind, transfer, name) => {
  const made: Transaction = { ...repair, amountGrosz, description: "", pair: { itemId: "other", amountGrosz: otherGrosz } };
  const other = { name: "Inne", kind: otherKind };
  expect(isTransfer(made, kind, other)).toBe(transfer);
  expect(transactionTexts(made, kind, other)).toEqual({ name, detail: transfer ? "10 marca" : "10 marca · także: Inne" });
  expect(transactionTexts({ ...made, description: "Auto" }, kind, other)).toEqual({ name: "Auto", detail: `10 marca · ${name}${transfer ? "" : " · także: Inne"}` });
});

describe("an edit", () => {
  it("sends only what changed", () => {
    const opened = editDraft(repair);
    expect(opened).toMatchObject({ kind: "withdrawal", amount: 15000, day: "2026-03-10", description: "Auto" });
    expect(editedIn(opened)).toEqual({});
    expect(editedIn({ ...opened, kind: "deposit" })).toEqual({ amountGrosz: 15000 });
    expect(editedIn({ ...opened, amount: 200 })).toEqual({ amountGrosz: -200 });
    expect(editedIn({ ...opened, day: "2026-04-01", description: " " })).toEqual({ day: "2026-04-01", description: "" });
  });

  it("keeps what the user changed over what Mera holds now", () => {
    const refused = { ...editDraft(repair), amount: 200 };
    const reopened = editDraft({ ...repair, description: "Rower" }, refused);
    expect(reopened).toMatchObject({ amount: 200, description: "Rower" });
    expect(editedIn(reopened)).toEqual({ amountGrosz: -200 });
  });

  it("of an opening transaction can make it negative or zero", () => {
    const opened = editDraft(opening);
    expect(problemsOf({ ...opened, amount: -5 }, "account", "2026-03")).toEqual({});
    expect(editedIn({ ...opened, amount: -5 })).toEqual({ amountGrosz: -5 });
    expect(editedIn({ ...opened, amount: 0 })).toEqual({ amountGrosz: 0 });
    expect(editedIn(editDraft({ ...opening, amountGrosz: -700 }))).toEqual({});
    expect(problemsOf({ ...opened, amount: -5 }, "liability", "2026-03").amount).toBeDefined();
  });

  it("of a contribution takes any amount that Budżet does, and a day of its month", () => {
    const opened = editDraft(contributed);
    const wrong = (part: object) => Object.keys(problemsOf({ ...opened, ...part }, "fund", "2026-03"));
    for (const amount of [0, -5]) {
      expect(wrong({ amount })).toEqual([]);
      expect(editedIn({ ...opened, amount })).toEqual({ amountGrosz: amount });
    }
    expect(editedIn(editDraft({ ...contributed, amountGrosz: -700 }))).toEqual({});
    expect(wrong({ amount: null })).toEqual(["amount"]);
    expect(wrong({ day: "2026-03-31" })).toEqual([]);
    for (const day of ["2026-02-28", "2026-04-01", ""]) expect(wrong({ day })).toEqual(["day"]);
  });
});

it("asks for a positive amount, or any balance when it is set, and for a day that counts", () => {
  const wrong = (part: object, kind: ItemKind = "account") => Object.keys(problemsOf(draft(part), kind, "2026-03"));
  expect(wrong({ kind: "deposit", amount: 1 })).toEqual([]);
  for (const amount of [null, undefined, 0, -1]) expect(wrong({ kind: "withdrawal", amount })).toEqual(["amount"]);
  for (const amount of [0, -1]) expect(wrong({ kind: "set", amount })).toEqual([]);
  expect(wrong({ kind: "set", amount: null })).toEqual(["amount"]);
  expect(wrong({ kind: "set", amount: -1 }, "liability")).toEqual(["amount"]);
  expect(wrong({ amount: 1, day: "" })).toEqual(["day"]);
  expect(wrong({ amount: 1, day: "2026-04-01" })).toEqual([]);
  expect(wrong({ kind: "set", amount: 1, day: "2026-04-01" })).toEqual(["day"]);
});

it("sends a withdrawal as a negative amount, and a set amount as the balance", () => {
  const common = { id: "new", amount: 500, day: "2026-03-02", description: " Zwrot " };
  expect(transactionFrom(draft({ ...common, kind: "withdrawal" }), "account")).toEqual({ add: { amountGrosz: -500, day: "2026-03-02", description: "Zwrot" } });
  expect(transactionFrom(draft({ ...common, kind: "set" }), "account")).toEqual({
    set: { transactionId: "new", balanceGrosz: 500, day: "2026-03-02", description: "Zwrot" },
  });
  // A transfer leaves the item, which for a debt makes it larger.
  const transfer = draft({ ...common, kind: "transfer" });
  const sent = { day: "2026-03-02", description: "Zwrot", otherItemId: "bank" };
  expect(transactionFrom(transfer, "cash", "bank")).toEqual({ add: { amountGrosz: -500, ...sent } });
  expect(transactionFrom(transfer, "liability", "bank")).toEqual({ add: { amountGrosz: 500, ...sent } });
});
