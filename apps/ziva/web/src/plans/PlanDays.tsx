import { Button, Checkbox, CopyIcon, DeletePopup, IconButton, List, Message, PlusIcon, Popup, Row, SortableList, SortableRow, TextField, TrashIcon } from "@marekbleschke/ui";
import { useReloadHold } from "../useReloadHold";
import { useQuery } from "@tanstack/react-query";
import { Fragment, useRef, useState, type ReactNode } from "react";
import type { Plan } from "./planData";
import { addDay, addMeal, changeMeal, changePlan, mealChange, moveDay, removeDay, removeMeal, renameDay, type PlanChange } from "./planEdits";
import { copyMeals, copyMealTo, copyOfDay, newDayRow, nextWeekday, type DayRow } from "./dayRows";
import { copyOfMeal, dayMacros, firstFreeMealType, isDayIncomplete, mealMacros, newMealRow, type Macros, type MealRow } from "./mealRows";
import { fetchMealTypes, mealTypesKey } from "./mealTypeData";
import { fetchRecipes, recipesKey, type RecipeSummary } from "../recipes/recipeList";
import { formatMacroWhole, formatServings } from "../numbers";
import { IncompleteMark } from "./IncompleteMark";
import { MealSheet } from "./MealSheet";
import { sortTexts } from "./sortTexts";

export type PlanDaysProps = { plan: Plan; onChange: (change: PlanChange) => Promise<Plan | null>; disabled: boolean; problem?: string | null };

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

export function PlanDays({ plan, onChange, disabled, problem }: PlanDaysProps) {
  const types = useQuery({ queryKey: mealTypesKey, queryFn: fetchMealTypes });
  const recipes = useQuery({ queryKey: recipesKey, queryFn: fetchRecipes });
  // The stored plan with the changes on their way, so a failed one goes from here and
  // a saved one brings what changed elsewhere.
  const rows = plan.days.map(newDayRow);
  const [labels, setLabels] = useState<ReadonlyMap<number, LabelDraft>>(new Map());
  const [editing, setEditing] = useState<{ dayId: number; meal: MealRow; adding?: boolean } | null>(null);
  const [panel, setPanel] = useState<{ day: DayRow; type: "copy" | "delete" } | null>(null);
  const [panelSaving, setPanelSaving] = useState(false);
  const [panelFailed, setPanelFailed] = useState(false);
  const [targets, setTargets] = useState<ReadonlySet<number>>(new Set());
  useReloadHold(panel?.type === "copy");
  const change = (made: PlanChange) => onChange(made).then(saved => saved !== null);
  function labelDraft(dayId: number, draft?: LabelDraft) {
    setLabels(current => {
      const next = new Map(current);
      if (draft) next.set(dayId, draft); else next.delete(dayId);
      return next;
    });
  }
  async function saveLabel(day: DayRow, draft: LabelDraft) {
    labelDraft(day.id, { ...draft, state: "saving" });
    const saved = await change(renameDay(day.id, draft.text));
    labelDraft(day.id, saved ? undefined : { ...draft, state: "failed" });
  }
  const byId = new Map(rows.map(row => [row.id, row]));
  if (types.isError || recipes.isError) return <Message kind="error">Couldn't load meals.</Message>;
  if (!types.data || !recipes.data) return <Message kind="status">Loading meals…</Message>;
  const mealTypes = types.data;
  const recipeList = recipes.data;

  async function saveMeal(before: MealRow, meal: MealRow) {
    const changed = mealChange(before, meal);
    return !changed || change(changeMeal(meal.id, changed, mealTypes));
  }
  function copyMeal(meal: MealRow, targets: ReadonlySet<number>) {
    const [first, ...others] = targets;
    if (first !== undefined && !others.length) return change(addMeal(first, copyOfMeal(meal), mealTypes));
    const copied = copyMealTo(meal, targets, mealTypes);
    return change(changePlan(latest => ({ ...latest, days: copied(latest.days) }), targets));
  }
  function copyDay(day: DayRow) {
    const copied = copyMeals(day, targets);
    return change(changePlan(latest => ({ ...latest, days: copied(latest.days) }), targets));
  }
  function moved(ids: number[], dayId?: number) {
    if (disabled || dayId === undefined) return;
    void change(moveDay(dayId, ids[ids.indexOf(dayId) - 1] ?? null));
  }
  // The day as it is now, also when it changed while its popup was open.
  const panelDay = panel && (byId.get(panel.day.id) ?? panel.day);
  async function applyPanel() {
    if (!panel || !panelDay) return;
    setPanelSaving(true);
    const saved = await (panel.type === "delete" ? change(removeDay(panelDay.id)) : copyDay(panelDay));
    setPanelSaving(false);
    if (saved) setPanel(null); else setPanelFailed(true);
  }

  return <div className="grid gap-3">
    {!rows.length && <Message kind="empty">No days in this plan.</Message>}
    {rows.length > 0 && <SortableList label="Days" ids={rows.map(row => row.id)} disabled={disabled}
      onReorder={(ids, [dayId]) => moved(ids, dayId)}
      texts={sortTexts("day", id => byId.get(id)?.label ?? "Day")}>
      {rows.map(day => <DayCard key={day.id} row={day} recipes={recipeList}>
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
              <IconButton label={`Duplicate ${day.label}`} icon={<CopyIcon />} onClick={() => void change(addDay(copyOfDay(day), day.id))} />
              <IconButton label={`Delete ${day.label}`} kind="danger" icon={<TrashIcon />} onClick={() => { setPanelFailed(false); setPanel({ day, type: "delete" }); }} />
            </div>
          </div>
        </fieldset>
      </DayCard>)}
    </SortableList>}
    <div><Button kind="main" icon={<PlusIcon size="small" />} disabled={disabled}
      onClick={() => void change(addDay(newDayRow({ label: nextWeekday(rows.map(row => row.label)), meals: [] })))}>Add day</Button></div>
    {editing && <MealSheet meal={editing.meal} days={rows} dayId={editing.dayId} recipes={recipeList} types={mealTypes} disabled={disabled} problem={problem} onClose={() => setEditing(null)}
      onSave={meal => editing.adding ? change(addMeal(editing.dayId, meal, mealTypes)) : saveMeal(editing.meal, meal)}
      onCopy={copyMeal}
      onRemove={editing.adding ? undefined : () => change(removeMeal(editing.meal.id))} />}
    {panelDay && panel.type === "delete" && <DeletePopup title="Delete this day?" closeLabel="Close" deleteLabel="Delete day" cancelLabel="Cancel"
      disabled={disabled || panelSaving || panelFailed} onDelete={() => void applyPanel()} onClose={() => setPanel(null)}>
      <p>{panelDay.label}</p>
      {problem && <Message kind="error">{problem}</Message>}
      {panelFailed && <p className="text-ui-small">Cancel and reopen the day to try again.</p>}
    </DeletePopup>}
    {panelDay && panel.type === "copy" && <Popup title={`Copy ${panelDay.label} to`} closeLabel="Close" onClose={() => setPanel(null)}
      actions={<><Button kind="main" disabled={disabled || panelSaving || panelFailed || !targets.size} onClick={() => void applyPanel()}>Copy day</Button>
        <Button onClick={() => setPanel(null)}>Cancel</Button></>}>
      <p>The meals of the days you tick are replaced.</p>
      {problem && <Message kind="error">{problem}</Message>}
      {panelFailed && <p className="text-ui-small">Cancel and reopen the day to try again.</p>}
      <fieldset disabled={disabled || panelSaving || panelFailed}>
        {rows.filter(day => day.id !== panelDay.id).map(day => <Checkbox key={day.id} label={day.label} checked={targets.has(day.id)}
          onChange={checked => {
            const next = new Set(targets);
            if (checked) next.add(day.id); else next.delete(day.id);
            setTargets(next);
          }} />)}
      </fieldset>
    </Popup>}
  </div>;
}
