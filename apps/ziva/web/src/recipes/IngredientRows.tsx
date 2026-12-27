import { Button, CloseIcon, IconButton, ListSection, Message, SortableList, SortableRow, TextField } from "@marekbleschke/ui";
import { useLayoutEffect, useRef, useState } from "react";
import { DraftNumberField } from "./DraftNumberField";
import { IngredientFields } from "./IngredientFields";
import { ingredientCount } from "./ingredientCount";
import { IngredientQuickAdd } from "./IngredientQuickAdd";
import { PasteIngredients } from "./PasteIngredients";
import { rowField, type FieldProblems, type IngredientRow } from "./recipeDraft";
import { variantMacros } from "./VariantGroups";

type IngredientEditorProps = {
  row: IngredientRow;
  problems: FieldProblems;
  focused: boolean;
  onChange: (part: Partial<IngredientRow>) => void;
  onRemove: () => void;
  onSwap?: () => void;
};

function IngredientEditor({ row, problems, focused, onChange, onRemove, onSwap }: IngredientEditorProps) {
  const count = ingredientCount(row);
  const portions = row.food?.portions ?? row.product?.portions ?? [];
  const countText = count && ("macros" in count ? variantMacros(count) : count.warning);
  const foodProblem = problems[rowField(row, "foodId")] ?? problems[rowField(row, "catalogKey")] ?? problems[rowField(row, "newFood")];
  const amount = useRef<HTMLInputElement>(null);
  useLayoutEffect(() => {
    // The food picker returns focus when its popup unmounts. Move to the new
    // amount after that cleanup has run.
    if (focused) queueMicrotask(() => amount.current?.focus());
  }, [focused]);

  return <SortableRow id={row.key} gripLabel={`Reorder ingredient: ${row.name.trim() || "unnamed ingredient"}`}
    editor={<div className="pr-1">
      <IngredientFields action={<IconButton label="Remove ingredient" icon={<CloseIcon />} onClick={onRemove} />}>
        <DraftNumberField ref={amount} label="Amount" value={row.amount}
          error={problems[rowField(row, "amount")]} onChange={(amount) => onChange({ amount })} />
        <TextField label="Unit" value={row.unit} onChange={(unit) => onChange({ unit })} />
        <TextField label="Ingredient name" value={row.name} error={problems[rowField(row, "name")]} onChange={(name) => onChange({ name })} />
      </IngredientFields>
    </div>}
    notes={(Boolean(row.warnings?.length) || countText || (focused && portions.length > 0) || foodProblem) && <div className="grid gap-1.5">
      {row.warnings?.map((warning) => <p key={warning} className="text-ui-caution">{warning}</p>)}
      {countText && (onSwap
        ? <div className={count && "warning" in count ? "text-ui-caution" : undefined}>
            <Button kind="text" onClick={onSwap}><span>{countText}</span><span className="sr-only">, swap the food for {row.name.trim() || "the ingredient"}</span></Button>
          </div>
        : <p>{countText}</p>)}
      {focused && portions.length > 0 && <div role="group" aria-label="Portions" className="flex flex-wrap gap-1">
        {portions.map(({ name }) => <Button key={name} isPressed={row.unit === name} onClick={() => onChange({ unit: name })}>{name}</Button>)}
      </div>}
      {foodProblem && <Message kind="error">{foodProblem}</Message>}
    </div>} />;
}

type IngredientRowsProps = {
  rows: IngredientRow[];
  problems: FieldProblems;
  onChange: (rows: IngredientRow[]) => void;
  onAdd: (row: IngredientRow) => void;
  // Offers searching for another food for a row that has one, from its macros
  // line or warning; left out, those only show.
  onSwap?: (row: IngredientRow) => void;
  // Offers Add ingredient: a search over Foods and the Catalog, which the
  // caller shows.
  onSearch?: () => void;
  // Offers adding a custom ingredient, whose form the caller shows.
  onCustom?: () => void;
  // The row whose amount takes the focus when it appears, such as one just
  // picked in a search.
  focusRow?: number;
};

export function IngredientRows({ rows, problems, onChange, onAdd, onSwap, onSearch, onCustom, focusRow }: IngredientRowsProps) {
  // The text Paste a list opens with, or undefined while it is closed.
  const [pasting, setPasting] = useState<string>();
  const pasteButton = useRef<HTMLButtonElement>(null);
  const byKey = new Map(rows.map((row) => [row.key, row]));
  const name = (id?: number) => (id === undefined ? undefined : byKey.get(id)?.name.trim()) || "Ingredient";

  function change(key: number, part: Partial<IngredientRow>) {
    // A warning describes the text as it was parsed, so an edit settles it.
    onChange(rows.map((row) => row.key === key ? { ...row, ...part, warnings: undefined } : row));
  }

  return <div className="grid gap-3">
    {rows.length > 0 && <ListSection title="Ingredient order">
      <SortableList label="Ingredients" ids={rows.map(({ key }) => key)}
        onReorder={(ids) => onChange(ids.flatMap((id) => {
          const row = byKey.get(id);
          return row ? [row] : [];
        }))}
        texts={{
          instructions: "Press Space to lift an ingredient. Press the arrow keys to move it, Space to drop it, or Escape to cancel.",
          lifted: ([id]) => `Picked up ${name(id)}.`,
          over: ([id], place, count) => `${name(id)} at position ${place} of ${count}.`,
          dropped: ([id], place, count) => `${name(id)} was dropped at position ${place} of ${count}.`,
          cancelled: ([id]) => `Move cancelled for ${name(id)}.`,
        }}>
        {rows.map((row) => <IngredientEditor key={row.key} row={row} problems={problems} focused={focusRow === row.key}
          onChange={(part) => change(row.key, part)} onRemove={() => onChange(rows.filter(({ key }) => key !== row.key))}
          onSwap={onSwap && (() => onSwap(row))} />)}
      </SortableList>
    </ListSection>}
    <IngredientQuickAdd onAdd={onAdd} onPasteList={setPasting} />
    <div className="flex flex-wrap gap-2">
      {onSearch && <Button onClick={onSearch}>Add ingredient</Button>}
      {onCustom && <Button onClick={onCustom}>Custom</Button>}
      {pasting === undefined && <Button ref={pasteButton} onClick={() => setPasting("")}>Paste a list</Button>}
    </div>
    {pasting !== undefined && <PasteIngredients initialText={pasting} onAdd={onAdd} onClose={() => {
      setPasting(undefined);
      requestAnimationFrame(() => pasteButton.current?.focus({ preventScroll: true }));
    }} />}
  </div>;
}
