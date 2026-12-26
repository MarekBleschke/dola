import { api } from "../api/client";
import { newRow, type IngredientRow } from "./recipeDraft";
import { PasteReview } from "../ui/PasteReview";

async function parseIngredientList(text: string) {
  const { data, error } = await api.POST("/ingredients/parse-list", { body: { text } });
  if (error) throw new Error(error.detail ?? "Couldn't read the list.");
  return (data ?? []).map(({ ingredient, warnings }) => ({ ...ingredient, warnings }));
}

// Paste a list on a recipe reads pasted text, one ingredient per line, the way
// quick add reads one line, and after the review adds the rows to the draft.
// Like quick add, nothing is saved until the recipe is.
export function PasteIngredients({ initialText, onAdd, onClose }: {
  initialText: string;
  onAdd: (row: IngredientRow) => void;
  onClose: () => void;
}) {
  return <PasteReview
    noun={{ one: "ingredient", many: "ingredients" }}
    initialText={initialText}
    placeholder={"500ml milk\n2 onions\n1 tsp salt"}
    cancelLabel="Cancel paste"
    preview={parseIngredientList}
    add={(_, rows) => {
      for (const { amount, unit, name, warnings } of rows) {
        onAdd(newRow({ amount: String(amount), unit: unit ?? "", name, warnings: warnings.map(({ message }) => message) }));
      }
    }}
    onClose={onClose} />;
}
