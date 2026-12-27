import { Button, Checkbox, CopyIcon, DeletePopup, IconButton, List, Message, PlusIcon, Popup, Row, SortableList, SortableRow, TextField, TrashIcon } from "@marekbleschke/ui";
import { useReloadHold } from "../useReloadHold";
import { useQuery } from "@tanstack/react-query";
import { Fragment, useRef, useState, type ReactNode } from "react";
import type { Plan } from "./planData";
import type { PlanChange } from "./planChanges";
import { copyMeals, copyOfDay, newDayRow, nextWeekday, type DayRow } from "./dayRows";
import { copyOfMeal, dayMacros, firstFreeMealType, inMealTypeOrder, isDayIncomplete, mealMacros, newMealRow, type Macros, type MealRow } from "./mealRows";
import { fetchMealTypes, mealTypesKey } from "./mealTypeData";
import { fetchRecipes, recipesKey, type RecipeSummary } from "../recipes/recipeList";
import { formatMacroWhole, formatServings } from "../numbers";
import { IncompleteMark } from "./IncompleteMark";
import { MealSheet } from "./MealSheet";
import { sortTexts } from "./sortTexts";

export type PlanDaysProps = { plan: Plan; onChange: (change: PlanChange) => Promise<Plan | null>; disabled: boolean; problem?: string | null; attempt?: number };

function MacrosLine({ macros: { calories, protein, fat, carbs } }: { macros: Macros }) {
  const parts = [`${formatMacroWhole(calories)} kcal`, `${formatMacroWhole(protein)} g protein`, `${formatMacroWhole(fat)} g fat`, `${formatMacroWhole(carbs)} g carbs`];
  // A line breaks between two macros, never inside one.
  return <span className="block tabular-nums">{parts.map((part, index) => <Fragment key={index}>{index > 0 && " · "}<span className="whitespace-nowrap">{part}</span></Fragment>)}</span>;
}

function MealMacros({ meal, recipes }: { meal: MealRow; recipes: RecipeSummary[] }) {
  const macros = mealMacros(meal, recipes);
  return typeof macros === "string" ? <span className="block">{macros}</span> : <MacrosLine macros={macros} />;
}

type LabelDraft = { text: string; original: string; state: "editing" | "saving" | "failed" };

function DayLabel({ label, draft, problem, onDraft, onSave }: {
  label: string;
  draft?: LabelDraft;
  problem?: string | null;
  onDraft: (draft?: LabelDraft) => void;
  onSave: (draft: LabelDraft) => void;
}) {
  const restoringFocus = useRef(false);
  function close(focus: boolean) {
    restoringFocus.current = focus;
    onDraft();
  }
  function save(focus: boolean) {
    if (draft?.state !== "editing") return;
    if (draft.text === draft.original) close(focus);
    else {
      restoringFocus.current = focus;
      onSave(draft);
    }
  }

  return <div onKeyDown={(event) => {
    if (event.key !== "Escape" || event.nativeEvent.isComposing || !draft || draft.state === "saving") return;
    event.preventDefault();
    close(true);
  }}>
    {draft
      ? <>
        <TextField ref={(field) => { if (draft.state === "editing") field?.focus({ preventScroll: true }); }}
          label="Day label" value={draft.text} disabled={draft.state === "saving"} onChange={(text) => onDraft({ ...draft, text, state: "editing" })}
          onEnter={() => draft.state === "failed" ? onSave(draft) : save(true)} onBlur={() => save(false)}
          error={draft.state === "failed" ? problem ?? "Couldn't save the day label." : undefined} />
        {draft.state === "failed" && <div className="flex flex-wrap gap-2">
          <Button kind="text" onClick={() => onSave(draft)}>Retry label</Button>
          <Button kind="text" onClick={() => close(true)}>Discard label</Button>
        </div>}
      </>
      : <Button ref={(button) => {
        if (button && restoringFocus.current) button.focus({ preventScroll: true });
        if (button) restoringFocus.current = false;
      }} kind="text" label="Edit day label" onClick={() => onDraft({ text: label, original: label, state: "editing" })}>
        Day label · {label || "—"}
      </Button>}
  </div>;
}

function DayCard({ row, recipes, children }: { row: DayRow; recipes: RecipeSummary[]; children: ReactNode }) {
  const [expanded, setExpanded] = useState(false);
  return <SortableRow id={row.id} gripLabel={`Move ${row.label}`} name={row.label} openLabel={row.label}
    onOpen={() => setExpanded(!expanded)} isExpanded={expanded}
    detail={<><MacrosLine macros={dayMacros(row.meals, recipes)} />{isDayIncomplete(row.meals, recipes) && <IncompleteMark />}</>}
    notes={expanded && children} />;
}

export function PlanDays({ plan, onChange, disabled, problem, attempt = 0 }: PlanDaysProps) {
  const types = useQuery({ queryKey: mealTypesKey, queryFn: fetchMealTypes });
  const recipes = useQuery({ queryKey: recipesKey, queryFn: fetchRecipes });
  const [rows, setRows] = useState(() => plan.days.map(newDayRow));
  const [labels, setLabels] = useState<ReadonlyMap<number, LabelDraft>>(new Map());
  const [seenAttempt, setSeenAttempt] = useState(attempt);
  // Keep sheets open to show errors, while restoring their underlying days.
  // This also catches failures from plan actions while the Days tab is open.
  if (seenAttempt !== attempt) {
    setSeenAttempt(attempt);
    setRows(plan.days.map(newDayRow));
  }
  const [editing, setEditing] = useState<{ dayId: number; meal: MealRow; adding?: boolean } | null>(null);
  const [panel, setPanel] = useState<{ day: DayRow; type: "copy" | "delete" } | null>(null);
  const [panelSaving, setPanelSaving] = useState(false);
  const [panelFailed, setPanelFailed] = useState(false);
  const [targets, setTargets] = useState<ReadonlySet<number>>(new Set());
  useReloadHold(panel?.type === "copy");
  function change(next: DayRow[]) {
    setRows(next);
    // A failure moves `attempt` on, which restores the rows. Restoring them here too
    // would come later for a queued change, and undo what was changed since.
    return onChange(current => ({ ...current, days: next })).then(saved => saved !== null);
  }
  function labelDraft(dayId: number, draft?: LabelDraft) {
    setLabels(current => {
      const next = new Map(current);
      if (draft) next.set(dayId, draft); else next.delete(dayId);
      return next;
    });
  }
  async function saveLabel(day: DayRow, draft: LabelDraft) {
    labelDraft(day.id, { ...draft, state: "saving" });
    const saved = await change(rows.map(row => row.id === day.id ? { ...row, label: draft.text } : row));
    labelDraft(day.id, saved ? undefined : { ...draft, state: "failed" });
  }
  function mealsChanged(dayId: number, meals: MealRow[]) {
    return change(rows.map(row => row.id === dayId ? { ...row, meals: inMealTypeOrder(meals, types.data ?? []) } : row));
  }
  const byId = new Map(rows.map(row => [row.id, row]));
  if (types.isError || recipes.isError) return <Message kind="error">Couldn't load meals.</Message>;
  if (!types.data || !recipes.data) return <Message kind="status">Loading meals…</Message>;
  const mealTypes = types.data;
  const recipeList = recipes.data;
  const editingDay = rows.find(day => day.id === editing?.dayId);
  // After a refused save the plan may have lost what a sheet or popup was opened on.
  const areShown = (dayIds: ReadonlySet<number>) => [...dayIds].every(id => byId.has(id));

  async function saveMeal(meal: MealRow, adding?: boolean) {
    if (!editingDay) return false;
    if (adding) return mealsChanged(editingDay.id, [...editingDay.meals, meal]);
    return editingDay.meals.some(({ id }) => id === meal.id)
      && mealsChanged(editingDay.id, editingDay.meals.map(current => current.id === meal.id ? meal : current));
  }
  async function applyPanel() {
    if (!panel) return;
    if (panel.type === "copy" && !areShown(targets)) return setPanelFailed(true);
    setPanelSaving(true);
    const saved = await change(panel.type === "delete" ? rows.filter(day => day.id !== panel.day.id) : copyMeals(rows, panel.day, targets));
    setPanelSaving(false);
    if (saved) setPanel(null); else setPanelFailed(true);
  }

  return <div className="grid gap-3">
    {!rows.length && <Message kind="empty">No days in this plan.</Message>}
    {rows.length > 0 && <SortableList label="Days" ids={rows.map(row => row.id)} disabled={disabled}
      onReorder={ids => { if (!disabled) void change(ids.flatMap(id => byId.get(id) ?? [])); }}
      texts={sortTexts("day", id => byId.get(id)?.label ?? "Day")}>
      {rows.map((day, index) => <DayCard key={day.id} row={day} recipes={recipeList}>
        <fieldset disabled={disabled} className="grid min-w-0 gap-3 pt-2">
          <DayLabel label={day.label} draft={labels.get(day.id)} problem={problem}
            onDraft={draft => labelDraft(day.id, draft)} onSave={draft => void saveLabel(day, draft)} />
          {!day.meals.length && <p className="text-ui-small text-ui-muted">No meals on this day.</p>}
          <List label={`Meals on ${day.label}`}>{day.meals.map(meal => {
            const name = recipeList.find(recipe => recipe.id === meal.recipeId)?.name ?? meal.placeholderName ?? "Placeholder";
            return <Row key={meal.id} name={name} openLabel={`Edit ${name}`} openDisabled={disabled} onOpen={() => setEditing({ dayId: day.id, meal })}
              detail={<>{mealTypes.find(type => type.id === meal.mealTypeId)?.name}<MealMacros meal={meal} recipes={recipeList} /></>}
              secondValue={`${formatServings(meal.servings)} ${meal.servings === 1 ? "serving" : "servings"}`} />;
          })}</List>
          <div className="flex flex-wrap items-center gap-2">
            <Button icon={<PlusIcon size="small" />} disabled={!mealTypes.length} onClick={() => {
              const type = firstFreeMealType(mealTypes, day.meals);
              if (type) setEditing({ dayId: day.id, meal: newMealRow({ mealTypeId: type.id, recipeId: null, placeholderName: "", servings: 1 }), adding: true });
            }}>Add meal</Button>
            <Button kind="text" disabled={rows.length < 2} onClick={() => { setTargets(new Set()); setPanelFailed(false); setPanel({ day, type: "copy" }); }}>
              <span aria-hidden="true">Copy day to…</span><span className="sr-only">Copy {day.label} to…</span>
            </Button>
            <div className="ml-auto flex items-center gap-1">
              <IconButton label={`Duplicate ${day.label}`} icon={<CopyIcon />} onClick={() => void change(rows.toSpliced(index + 1, 0, copyOfDay(day)))} />
              <IconButton label={`Delete ${day.label}`} kind="danger" icon={<TrashIcon />} onClick={() => { setPanelFailed(false); setPanel({ day, type: "delete" }); }} />
            </div>
          </div>
        </fieldset>
      </DayCard>)}
    </SortableList>}
    <div><Button kind="main" icon={<PlusIcon size="small" />} disabled={disabled}
      onClick={() => void change([...rows, newDayRow({ label: nextWeekday(rows.map(row => row.label)), meals: [] })])}>Add day</Button></div>
    {editing && <MealSheet meal={editing.meal} days={rows} dayId={editing.dayId} recipes={recipeList} types={mealTypes} disabled={disabled} problem={problem} onClose={() => setEditing(null)}
      onSave={meal => saveMeal(meal, editing.adding)}
      onCopy={async (meal, selected) => areShown(selected) && change(rows.map(day => selected.has(day.id) ? { ...day, meals: inMealTypeOrder([...day.meals, copyOfMeal(meal)], mealTypes) } : day))}
      onRemove={editing.adding ? undefined : () => mealsChanged(editing.dayId, (editingDay?.meals ?? []).filter(meal => meal.id !== editing.meal.id))} />}
    {panel?.type === "delete" && <DeletePopup title="Delete this day?" closeLabel="Close" deleteLabel="Delete day" cancelLabel="Cancel"
      disabled={disabled || panelSaving || panelFailed} onDelete={() => void applyPanel()} onClose={() => setPanel(null)}>
      <p>{panel.day.label}</p>
      {problem && <Message kind="error">{problem}</Message>}
      {panelFailed && <p className="text-ui-small">Cancel and reopen the day to try again.</p>}
    </DeletePopup>}
    {panel?.type === "copy" && <Popup title={`Copy ${panel.day.label} to`} closeLabel="Close" onClose={() => setPanel(null)}
      actions={<><Button kind="main" disabled={disabled || panelSaving || panelFailed || !targets.size} onClick={() => void applyPanel()}>Copy day</Button>
        <Button onClick={() => setPanel(null)}>Cancel</Button></>}>
      <p>The meals of the days you tick are replaced.</p>
      {problem && <Message kind="error">{problem}</Message>}
      {panelFailed && <p className="text-ui-small">Cancel and reopen the day to try again.</p>}
      <fieldset disabled={disabled || panelSaving || panelFailed}>
        {rows.filter(day => day.id !== panel.day.id).map(day => <Checkbox key={day.id} label={day.label} checked={targets.has(day.id)}
          onChange={checked => {
            const next = new Set(targets);
            if (checked) next.add(day.id); else next.delete(day.id);
            setTargets(next);
          }} />)}
      </fieldset>
    </Popup>}
  </div>;
}
