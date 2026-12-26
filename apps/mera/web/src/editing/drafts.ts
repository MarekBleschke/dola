import type { Dispatch, SetStateAction } from "react";

// Changes some fields of a popup's draft and keeps the rest. Fields narrows what can be changed,
// for a part of a popup that knows only some of the draft.
export const changing = <Fields extends object, Draft extends Fields = Fields>(onDraft: Dispatch<SetStateAction<Draft>>) =>
  (part: Partial<Fields>) => onDraft((current) => ({ ...current, ...part }));
