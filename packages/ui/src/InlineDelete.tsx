import { InlineConfirm, type InlineConfirmProps } from "./InlineConfirm";

export type InlineDeleteProps = Omit<InlineConfirmProps, "kind" | "onConfirm"> & { onDelete: () => void };

// Deletes after asking on the spot. For something larger, such as a whole plan, use
// DeletePopup.
export function InlineDelete({ onDelete, ...props }: InlineDeleteProps) {
  return <InlineConfirm {...props} kind="danger" onConfirm={onDelete} />;
}
