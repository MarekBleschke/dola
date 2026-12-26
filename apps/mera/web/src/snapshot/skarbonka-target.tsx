import { MonthPicker, NumberField, TextField } from "@marekbleschke/ui";
import type { TypedNumber } from "@marekbleschke/ui";
import type { Dispatch, SetStateAction } from "react";
import { invalidPositiveAmount, isAmount, plnFormat, plnUnit, shortPLN } from "../amounts/amount";
import { monthPickerTexts } from "../calendar/calendar";
import { changing } from "../editing/drafts";
import { typingIn } from "../editing/typed-texts";
import type { TypedTexts } from "../editing/typed-texts";
import type { SkarbonkaTargetEdit, SnapshotEntry } from "./api";

type Target = Pick<SnapshotEntry["item"], "targetGrosz" | "targetMonth" | "note">;

// What a popup holds about what a skarbonka is saved for. Each part may be blank.
export type TargetDraft = {
  targetGrosz: TypedNumber; targetMonth: string; note: string;
  // By field: "targetGrosz".
  typed: TypedTexts;
};

export const targetDraft = ({ targetGrosz, targetMonth, note }: Target): TargetDraft => ({
  targetGrosz: targetGrosz ?? null, targetMonth: targetMonth ?? "", note: note ?? "", typed: {},
});

export const isTargetWrong = ({ targetGrosz }: TargetDraft) => targetGrosz !== null && !(isAmount(targetGrosz) && targetGrosz > 0);

// The parts that are there, for a new skarbonka.
export const targetFrom = ({ targetGrosz, targetMonth, note }: TargetDraft): Target => ({
  targetGrosz: targetGrosz ?? undefined, targetMonth: targetMonth || undefined, note: note.trim() || undefined,
});

// What the user changed since the popup opened, where null and an empty note clear a part. The
// rest isn't sent, or it would undo what another device changed meanwhile.
export function editedTarget({ targetGrosz, targetMonth, note }: TargetDraft, opened: Target): SkarbonkaTargetEdit {
  const before = targetDraft(opened);
  return {
    ...targetGrosz !== before.targetGrosz && { targetGrosz },
    ...targetMonth !== before.targetMonth && { targetMonth: targetMonth || null },
    ...note.trim() !== before.note && { note: note.trim() },
  };
}

// The inverse of editedTarget: what the popup holds with an edit made over the target Mera has now.
export function targetDraftWith(saved: Target, { targetGrosz, targetMonth, note }: SkarbonkaTargetEdit): TargetDraft {
  const draft = targetDraft(saved);
  return {
    ...draft,
    ...targetGrosz !== undefined && { targetGrosz },
    ...targetMonth !== undefined && { targetMonth: targetMonth ?? "" },
    ...note !== undefined && { note },
  };
}

// Such as "cel 6 000 zł · do 2027-05", or only the part that is there.
export const targetText = ({ targetGrosz, targetMonth }: Target) =>
  [targetGrosz && `cel ${shortPLN(targetGrosz)}`, targetMonth && `do ${targetMonth}`].filter(Boolean).join(" · ");

export function TargetFields<Draft extends TargetDraft>({ draft, onDraft, checked }: {
  draft: Draft;
  onDraft: Dispatch<SetStateAction<Draft>>;
  // Whether the user tried to save, after which a wrong amount says so.
  checked: boolean;
}) {
  const change = changing<TargetDraft, Draft>(onDraft);
  return (
    <>
      <NumberField label="Kwota docelowa (opcjonalnie)" value={draft.targetGrosz} onChange={(targetGrosz) => change({ targetGrosz })}
        {...typingIn(draft, onDraft)("targetGrosz")} format={plnFormat} unit={plnUnit} hint="Cel i notatka obowiązują we wszystkich miesiącach."
        error={checked && isTargetWrong(draft) ? invalidPositiveAmount : undefined} />
      <MonthPicker value={draft.targetMonth} onChange={(targetMonth) => change({ targetMonth })} texts={monthPickerTexts}
        field={{ label: "Miesiąc docelowy (opcjonalnie)", clearLabel: "Wyczyść miesiąc docelowy" }} />
      <TextField label="Notatka (opcjonalnie)" value={draft.note} maxLength={500} onChange={(note) => change({ note })} />
    </>
  );
}
