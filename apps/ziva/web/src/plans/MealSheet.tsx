import { Button, Checkbox, Dropdown, InlineDelete, List, Message, NumberField, Popup, Row, TextField, type NumberFormat, type TypedNumber } from "@marekbleschke/ui";
import { useState } from "react";
import { useReloadHold } from "../useReloadHold";
import type { DayRow } from "./dayRows";
import type { MealRow } from "./mealRows";
import type { MealType } from "./mealTypeData";
import type { RecipeSummary } from "../recipes/recipeList";
import { servingsLabel } from "../intake/recipeEntryForm";
import { useRecipeBooks } from "../recipes/RecipeBookParts";
import { RecipePicker } from "../recipes/RecipePicker";
import { siblingVariants, switchVariant } from "../recipes/variantGroupData";
import { variantMacros } from "../recipes/VariantGroups";

const servingsFormat: NumberFormat = {
  read: text => {
    const trimmed = text.trim();
    if (!trimmed) return null;
    if (!/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i.test(trimmed)) return undefined;
    const value = Number(trimmed);
    return Number.isFinite(value) ? value : undefined;
  },
  show: String,
};

export function MealSheet({ meal, days, dayId, recipes, types, disabled, problem, onClose, onSave, onCopy, onRemove }: {
  meal: MealRow; days: DayRow[]; dayId: number; recipes: RecipeSummary[]; types: MealType[]; disabled: boolean; problem?: string | null;
  onClose: () => void; onSave: (meal: MealRow) => Promise<boolean>; onCopy: (meal: MealRow, targets: ReadonlySet<number>) => Promise<boolean>; onRemove?: () => Promise<boolean>;
}) {
  // The draft and copy targets remain in memory until this sheet closes.
  useReloadHold(true);
  const [draft, setDraft] = useState(meal);
  const [servings, setServings] = useState<TypedNumber>(meal.servings);
  const [targets, setTargets] = useState<ReadonlySet<number>>(new Set());
  const [choosing, setChoosing] = useState(false);
  // Without the books the picker still has every recipe.
  const books = useRecipeBooks().data;
  const chosen = recipes.find(recipe => recipe.id === draft.recipeId);
  // Switching variants changes only the saved meal's recipe, so the siblings
  // are those of the saved recipe and the sheet's unsaved edits stay unsaved.
  const siblings = meal.recipeId === null ? [] : siblingVariants(recipes, meal.recipeId);
  const [failed, setFailed] = useState(false);
  const [saving, setSaving] = useState(false);
  const blocked = disabled || saving || failed;
  const edited = { ...draft, servings: servings ?? 0 };
  const valid = edited.servings > 0 && (edited.recipeId !== null || !!edited.placeholderName?.trim());
  const canSave = valid && edited.servings >= 0.01;
  async function finish(action: () => Promise<boolean>) {
    setSaving(true);
    if (await action()) onClose();
    // What was typed to add a meal stays, and can be sent again as it is.
    else setFailed(!!onRemove);
    setSaving(false);
  }
  return <Popup title={onRemove ? "Edit meal" : "Add meal"} closeLabel="Close" onClose={onClose}
    onSubmit={() => { if (!blocked && canSave) void finish(() => onSave(edited)); }}
    actions={<>
      <Button type="submit" kind="main" disabled={blocked || !canSave}>Save meal</Button>
      <Button onClick={onClose}>Cancel</Button>
      {onRemove && <InlineDelete label="Remove meal" question="Remove meal?" confirmLabel="Remove" cancelLabel="Keep meal"
        disabled={blocked} onDelete={() => { if (!blocked) void finish(onRemove); }} />}
    </>}>
    {problem && <Message kind="error">{problem}</Message>}
    {failed && <p className="text-ui-small">Cancel and reopen the meal to try again.</p>}
    <fieldset disabled={blocked} className="grid min-w-0 gap-3">
      <legend className="text-ui-label font-semibold">Recipe or placeholder</legend>
      {choosing
        ? <RecipePicker recipes={recipes} books={books} detail={recipe => servingsLabel(recipe.servings)}
          leading={<div><Button onClick={() => { setDraft({ ...draft, recipeId: null, placeholderName: draft.placeholderName ?? "" }); setChoosing(false); }}>Use a placeholder</Button></div>}
          onPick={recipe => { if (!blocked) { setDraft({ ...draft, recipeId: recipe.id, placeholderName: undefined }); setChoosing(false); } }} />
        : <List><Row name={chosen?.name ?? "Placeholder"} openLabel="Change recipe" openDisabled={blocked} onOpen={() => setChoosing(true)} /></List>}
      {!choosing && siblings.length > 0 && <div>
        <p className="text-ui-label font-semibold">Switch to another variant</p>
        <List label="Sibling variants">{siblings.map(recipe => <Row key={recipe.id} name={recipe.name}
          detail={variantMacros(recipe)} openDisabled={blocked} onOpen={() => void finish(() => onSave(switchVariant(meal, recipe.id)))} />)}</List>
      </div>}
      {draft.recipeId === null && <TextField label="Placeholder name" value={draft.placeholderName ?? ""}
        onChange={placeholderName => setDraft({ ...draft, placeholderName })} />}
      <NumberField label="Servings" value={servings} format={servingsFormat} onChange={setServings}
        error={servings === undefined || (typeof servings === "number" && servings < 0.01) ? "Enter at least 0.01 servings." : undefined} />
      <Dropdown label="Meal type" value={draft.mealTypeId} disabled={blocked}
        options={types.map(type => ({ value: type.id, label: type.name }))} onChange={mealTypeId => setDraft({ ...draft, mealTypeId })} />
      {onRemove && <fieldset className="grid gap-1">
        <legend className="text-ui-label font-semibold">Copy to</legend>
        <p className="text-ui-small text-ui-muted">Adds this meal to each selected day.</p>
        {days.filter(day => day.id !== dayId).map(day => <Checkbox key={day.id} label={day.label} checked={targets.has(day.id)}
          onChange={checked => {
            const next = new Set(targets);
            if (checked) next.add(day.id); else next.delete(day.id);
            setTargets(next);
          }} />)}
        <div><Button disabled={!valid || !targets.size} onClick={() => void finish(() => onCopy(edited, targets))}>Copy meal</Button></div>
      </fieldset>}
    </fieldset>
  </Popup>;
}
