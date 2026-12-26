import { Button, Checkbox, CopyIcon, DeletePopup, IconButton, List, Message, PlusIcon, Popup, Row, SortableList, SortableRow, TextField, TrashIcon } from "@marekbleschke/ui";
import { useReloadHold } from "../useReloadHold";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Fragment, useRef, useState, type ReactNode } from "react";
import { planKey, type Plan } from "./planData";
import type { PlanChange } from "./planChanges";
import { copyMeals, newDayRow, nextWeekday, toDays, type DayRow } from "./dayRows";
import { dayMacros, firstFreeMealType, inMealTypeOrder, isDayIncomplete, mealKcal, newMealRow, type MealRow } from "./mealRows";
import { fetchMealTypes, mealTypesKey } from "./mealTypeData";
import { fetchRecipes, recipesKey, type RecipeSummary } from "../recipes/recipeList";
import { formatMacroWhole, formatServings } from "../numbers";
import { IncompleteMark } from "./IncompleteMark";
import { MealSheet } from "./MealSheet";
import { sortTexts } from "./sortTexts";

export type PlanDaysProps = { plan: Plan; onChange: (change: PlanChange) => Promise<Plan | null>; disabled: boolean; problem?: string | null; attempt?: number };

function restoreRows(plan: Plan, rows: DayRow[]) {
  return plan.days.map((day, index) => {
    const restored = newDayRow(day);
    return { ...restored, key: rows[index]?.key ?? restored.key };
  });
}

function DayTotals({ meals, recipes }: { meals: MealRow[]; recipes: RecipeSummary[] }) {
  const { calories, protein, fat, carbs } = dayMacros(meals, recipes);
  const parts = [`${formatMacroWhole(calories)} kcal`, `${formatMacroWhole(protein)} g protein`, `${formatMacroWhole(fat)} g fat`, `${formatMacroWhole(carbs)} g carbs`];
  // A line breaks between two macros, never inside one.
  return <span className="block tabular-nums">{parts.map((part, index) => <Fragment key={index}>{index > 0 && " · "}<span className="whitespace-nowrap">{part}</span></Fragment>)}</span>;
}

function kcalLabel(meal: MealRow, recipes: RecipeSummary[]) {
  const kcal = mealKcal(meal, recipes);
  return typeof kcal === "number" ? `${formatMacroWhole(kcal)} kcal` : kcal;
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
  return <SortableRow id={row.key} gripLabel={`Move ${row.label}`} name={row.label} openLabel={row.label}
    onOpen={() => setExpanded(!expanded)} isExpanded={expanded}
    detail={<><DayTotals meals={row.meals} recipes={recipes} />{isDayIncomplete(row.meals, recipes) && <IncompleteMark />}</>}
    notes={expanded && children} />;
}

export function PlanDays({ plan, onChange, disabled, problem, attempt = 0 }: PlanDaysProps) {
  const client = useQueryClient();
  const types = useQuery({ queryKey: mealTypesKey, queryFn: fetchMealTypes });
  const recipes = useQuery({ queryKey: recipesKey, queryFn: fetchRecipes });
  const [rows, setRows] = useState(() => plan.days.map(newDayRow));
  const [labels, setLabels] = useState<ReadonlyMap<number, LabelDraft>>(new Map());
  const [seenAttempt, setSeenAttempt] = useState(attempt);
  // Keep sheets open to show errors, while restoring their underlying days.
  // This also catches failures from plan actions while the Days tab is open.
  if (seenAttempt !== attempt) {
    setSeenAttempt(attempt);
    setRows(restoreRows(plan, rows));
  }
  const [editing, setEditing] = useState<{ dayKey: number; meal: MealRow; adding?: boolean } | null>(null);
  const [panel, setPanel] = useState<{ day: DayRow; type: "copy" | "delete" } | null>(null);
  const [panelSaving, setPanelSaving] = useState(false);
  const [panelFailed, setPanelFailed] = useState(false);
  const [targets, setTargets] = useState<ReadonlySet<number>>(new Set());
  useReloadHold(panel?.type === "copy");
  function change(next: DayRow[]) {
    setRows(next);
    return onChange(current => ({ ...current, days: toDays(next) })).then(saved => {
      if (!saved) {
        const latest = client.getQueryData<Plan>(planKey(plan.id)) ?? plan;
        setRows(restoreRows(latest, rows));
      }
      return saved !== null;
    });
  }
  function labelDraft(dayKey: number, draft?: LabelDraft) {
    setLabels(current => {
      const next = new Map(current);
      if (draft) next.set(dayKey, draft); else next.delete(dayKey);
      return next;
    });
  }
  async function saveLabel(day: DayRow, draft: LabelDraft) {
    labelDraft(day.key, { ...draft, state: "saving" });
    const saved = await change(rows.map(row => row.key === day.key ? { ...row, label: draft.text } : row));
    labelDraft(day.key, saved ? undefined : { ...draft, state: "failed" });
  }
  function mealsChanged(dayKey: number, meals: MealRow[]) {
    return change(rows.map(row => row.key === dayKey ? { ...row, meals: inMealTypeOrder(meals, types.data ?? []) } : row));
  }
  const byKey = new Map(rows.map(row => [row.key, row]));
  if (types.isError || recipes.isError) return <Message kind="error">Couldn't load meals.</Message>;
  if (!types.data || !recipes.data) return <Message kind="status">Loading meals…</Message>;
  const mealTypes = types.data;
  const recipeList = recipes.data;
  const editingDay = rows.find(day => day.key === editing?.dayKey);

  async function applyPanel() {
    if (!panel) return;
    setPanelSaving(true);
    const saved = await change(panel.type === "delete" ? rows.filter(day => day.key !== panel.day.key) : copyMeals(rows, panel.day, targets));
    setPanelSaving(false);
    if (saved) setPanel(null); else setPanelFailed(true);
  }

  return <div className="grid gap-3">
    {!rows.length && <Message kind="empty">No days in this plan.</Message>}
    {rows.length > 0 && <SortableList label="Days" ids={rows.map(row => row.key)} disabled={disabled}
      onReorder={ids => { if (!disabled) void change(ids.flatMap(id => byKey.get(id) ?? [])); }}
      texts={sortTexts("day", id => byKey.get(id)?.label ?? "Day")}>
      {rows.map((day, index) => <DayCard key={day.key} row={day} recipes={recipeList}>
        <fieldset disabled={disabled} className="grid min-w-0 gap-3 pt-2">
          <DayLabel label={day.label} draft={labels.get(day.key)} problem={problem}
            onDraft={draft => labelDraft(day.key, draft)} onSave={draft => void saveLabel(day, draft)} />
          {!day.meals.length && <p className="text-ui-small text-ui-muted">No meals on this day.</p>}
          <List label={`Meals on ${day.label}`}>{day.meals.map(meal => {
            const name = recipeList.find(recipe => recipe.id === meal.recipeId)?.name ?? meal.placeholderName ?? "Placeholder";
            return <Row key={meal.key} name={name} openLabel={`Edit ${name}`} openDisabled={disabled} onOpen={() => setEditing({ dayKey: day.key, meal })}
              detail={mealTypes.find(type => type.id === meal.mealTypeId)?.name}
              secondValue={`${formatServings(meal.servings)} ${meal.servings === 1 ? "serving" : "servings"} · ${kcalLabel(meal, recipeList)}`} />;
          })}</List>
          <div className="flex flex-wrap items-center gap-2">
            <Button icon={<PlusIcon size="small" />} disabled={!mealTypes.length} onClick={() => {
              const type = firstFreeMealType(mealTypes, day.meals);
              if (type) setEditing({ dayKey: day.key, meal: newMealRow({ mealTypeId: type.id, recipeId: null, placeholderName: "", servings: 1 }), adding: true });
            }}>Add meal</Button>
            <Button kind="text" disabled={rows.length < 2} onClick={() => { setTargets(new Set()); setPanelFailed(false); setPanel({ day, type: "copy" }); }}>
              <span aria-hidden="true">Copy day to…</span><span className="sr-only">Copy {day.label} to…</span>
            </Button>
            <div className="ml-auto flex items-center gap-1">
              <IconButton label={`Duplicate ${day.label}`} icon={<CopyIcon />} onClick={() => void change(rows.toSpliced(index + 1, 0, newDayRow(day)))} />
              <IconButton label={`Delete ${day.label}`} kind="danger" icon={<TrashIcon />} onClick={() => { setPanelFailed(false); setPanel({ day, type: "delete" }); }} />
            </div>
          </div>
        </fieldset>
      </DayCard>)}
    </SortableList>}
    <div><Button kind="main" icon={<PlusIcon size="small" />} disabled={disabled}
      onClick={() => void change([...rows, newDayRow({ label: nextWeekday(rows.map(row => row.label)), meals: [] })])}>Add day</Button></div>
    {editing && editingDay && <MealSheet meal={editing.meal} days={rows} dayKey={editing.dayKey} recipes={recipeList} types={mealTypes} disabled={disabled} problem={problem} onClose={() => setEditing(null)}
      onSave={meal => mealsChanged(editing.dayKey, editing.adding ? [...editingDay.meals, meal] : editingDay.meals.map(current => current.key === meal.key ? meal : current))}
      onCopy={(meal, selected) => change(rows.map(day => selected.has(day.key) ? { ...day, meals: inMealTypeOrder([...day.meals, newMealRow(meal)], mealTypes) } : day))}
      onRemove={editing.adding ? undefined : () => mealsChanged(editing.dayKey, editingDay.meals.filter(meal => meal.key !== editing.meal.key))} />}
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
        {rows.filter(day => day.key !== panel.day.key).map(day => <Checkbox key={day.key} label={day.label} checked={targets.has(day.key)}
          onChange={checked => {
            const next = new Set(targets);
            if (checked) next.add(day.key); else next.delete(day.key);
            setTargets(next);
          }} />)}
      </fieldset>
    </Popup>}
  </div>;
}
