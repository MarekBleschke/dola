import type { Dispatch, SetStateAction } from "react";

// What was typed in each number field of a popup's draft that isn't showing its value, by
// field, so that a text that can't be read outlives the popup.
export type TypedTexts = Record<string, string>;

// The props of a NumberField that keep its text in the draft.
export function typingIn<Draft extends { typed: TypedTexts }>(draft: Draft, onDraft: Dispatch<SetStateAction<Draft>>) {
  return (field: string) => ({
    typed: draft.typed[field],
    onTyped: (text: string | undefined) => {
      onDraft((current) => {
        const others = Object.fromEntries(Object.entries(current.typed).filter(([key]) => key !== field));
        return { ...current, typed: text === undefined ? others : { ...others, [field]: text } };
      });
    },
  });
}
