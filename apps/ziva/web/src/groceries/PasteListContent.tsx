import { addGroceryItems, previewGroceryItems, type GroceryList } from "./groceryLists";
import { pastedLines } from "./pastedLines";
import { PasteReview } from "../ui/PasteReview";

// Paste a list turns pasted text, one grocery item per line, into grocery items
// added by hand. The server reads the text for a review before anything is saved.
// Offline, the review shows the lines as typed and adding hands them to
// addOffline, one waiting add per line.
export function PasteListContent({ listId, initialText, offline, onAdded, addOffline, onClose }: {
  listId: number | string;
  initialText: string;
  offline: boolean;
  onAdded: (saved: GroceryList) => void | Promise<void>;
  addOffline: (lines: string[]) => void;
  onClose: () => void;
}) {
  return <PasteReview
    noun={{ one: "item", many: "items" }}
    initialText={initialText}
    placeholder={"500ml milk\n2 onions\ndish soap"}
    note={offline ? "Each line waits on this device as typed, and the server reads its amount and unit once it has it." : undefined}
    cancelLabel="Cancel"
    preview={async (text) => {
      if (offline) return pastedLines(text).map((name) => ({ name, warnings: [] }));
      return previewGroceryItems(listId, text);
    }}
    add={async (text) => {
      if (offline) { addOffline(pastedLines(text)); return; }
      await onAdded(await addGroceryItems(listId, { text }));
    }}
    onClose={onClose} />;
}
