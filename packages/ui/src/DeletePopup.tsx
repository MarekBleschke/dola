import type { ReactNode } from "react";
import { Button } from "./Button";
import { Popup } from "./Popup";

export type DeletePopupProps = {
  // Names the item, such as "Delete Week 12?".
  title: string;
  // What goes with it, and any problem with deleting it.
  children?: ReactNode;
  deleteLabel: string;
  cancelLabel: string;
  // The spoken label of the ×.
  closeLabel: string;
  onDelete: () => void;
  onClose: () => void;
  // While it is being deleted, or can't be.
  disabled?: boolean;
};

// Asks before deleting something larger, such as a whole plan. A row or a single item
// asks on the spot, with InlineDelete.
export function DeletePopup({ title, children, deleteLabel, cancelLabel, closeLabel, onDelete, onClose, disabled }: DeletePopupProps) {
  return (
    <Popup title={title} closeLabel={closeLabel} onClose={onClose}
      actions={<><Button kind="danger" disabled={disabled} onClick={onDelete}>{deleteLabel}</Button><Button onClick={onClose}>{cancelLabel}</Button></>}>
      {children}
    </Popup>
  );
}
