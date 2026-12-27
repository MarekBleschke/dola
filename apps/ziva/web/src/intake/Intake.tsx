import { Button, ChevronLeftIcon, ChevronRightIcon, CopyIcon, DeletePopup, IconButton, InlineDelete, List, ListSection, Message, NavigationLink, PlusIcon, Popup, RecipeIcon, Row, TextField, TextLink } from "@marekbleschke/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState, type ReactNode, type Ref, type SubmitEvent } from "react";
import { Navigate, useNavigate, useParams } from "react-router";
import { problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { formatAmount } from "../numbers";
import { readCollapsedMealTypes, toggleCollapsedMealType } from "./collapsedMealTypes";
import { copyOfFood, copyOfProduct, type IntakeFoodEntry } from "./foodEntryForm";
import type { Food } from "../foods/foodForm";
import { foodsKey, type CatalogProduct } from "../foods/foods";
import { addEntry, addFoodEntry, addRecipeEntry, changeFoodAmount, clearDay, changeRecipeServings, fetchIntakeDay, intakeDayKey, moveEntry, removeEntry, saveEntry, typeRecipeEntryByHand, type IntakeDay } from "./intakeData";
import { dayOfMonth, dayPath, isCalendarDate, longDateLabel, toCalendarDate, weekdayLabel, weekJump, weekOf } from "./intakeDates";
import { emptyCalorieEntryFields, macroLine, needsKcal, toCalorieEntryFields, toCalorieEntryRequest, type CalorieEntryFields, type IntakeEntry } from "./intakeEntryForm";
import { servingsLabel, type IntakeRecipe, type IntakeRecipeEntry } from "./recipeEntryForm";
import { useReloadHold } from "../useReloadHold";
import { useRequestKey } from "../useRequestKey";
import { FoodSearch, type FoodSection } from "../foods/FoodSearch";
import { IntakeCopySheet } from "./IntakeCopy";
import { CustomFoodForm } from "./IntakeCustomFood";
import { GoalSheet } from "./IntakeDailyGoal";
import { DayTotals } from "./IntakeDayTotals";
import { FoodEntryForm } from "./IntakeFoodEntry";
import { MealTypeChoice } from "./IntakeMealTypeChoice";
import { PlanCopySheet } from "./IntakePlanCopy";
import { RecipeEntryForm } from "./IntakeRecipeEntry";
import { RecentList } from "./IntakeRecent";
import { useOfflineStatus } from "../offline/offline";
import { ZivaPage } from "../ZivaPage";

type ApiProblem = components["schemas"]["ErrorModel"];
type MealTypeGroup = IntakeDay["mealTypes"][number];

const offlineReason = "Intake needs the server.";

function WeekStrip({ date, today }: { date: string; today: string }) {
  const navigate = useNavigate();
  return <div className="-mx-2 mt-4 flex items-center gap-0.5">
    <NavigationLink href={dayPath(weekJump(date, -1, today), today)} label="Previous week" icon={<ChevronLeftIcon />} onNavigate={navigate} />
    <nav aria-label="Week" className="grid flex-1 grid-cols-7 gap-0.5">
      {weekOf(date).map((day) => {
        const isToday = day === today;
        return <NavigationLink key={day} href={dayPath(day, today)}
          current={day === date} emphasized={isToday} onNavigate={navigate}>
          <span className="text-ui-caption whitespace-nowrap">{weekdayLabel(day)}</span>{" "}
          <span className="text-ui-body tabular-nums">{dayOfMonth(day)}</span>
          {isToday && <span className="sr-only">, today</span>}
        </NavigationLink>;
      })}
    </nav>
    <NavigationLink href={dayPath(weekJump(date, 1, today), today)} label="Next week" icon={<ChevronRightIcon />} onNavigate={navigate} />
  </div>;
}

// byHand types kcal for a recipe entry whose macros are unknown, turning it
// into a calorie entry.
type Editing = { mode: "add"; group: MealTypeGroup } | { mode: "edit"; entry: IntakeEntry } | { mode: "byHand"; entry: IntakeEntry };

// Adding starts at the Food search, with recipes and the Catalog in sections of their own; a calorie entry
// and a custom food are one tap away. A picked Catalog product stays a product
// until the entry is added, and a custom food without macros goes on to a
// calorie entry of its name.
type AddStep = "search" | "calorie" | "custom" | { calorieNamed: string } | { food: Food } | { product: CatalogProduct } | { recipe: IntakeRecipe };

function CalorieEntryForm({ date, editing, mealTypes, name = "", caloriesRef, onDone, secondaryAction }: { date: string; editing: Editing; mealTypes: MealTypeGroup[]; name?: string; caloriesRef?: Ref<HTMLInputElement>; onDone: (day: IntakeDay) => void; secondaryAction?: ReactNode }) {
  const { offline } = useOfflineStatus();
  const entry = editing.mode === "edit" ? editing.entry : undefined;
  const [form, setForm] = useState<CalorieEntryFields>(() => (entry ? toCalorieEntryFields(entry) : { ...emptyCalorieEntryFields(), name: editing.mode === "byHand" ? editing.entry.name : name }));
  const [mealTypeId, setMealTypeId] = useState(entry?.mealTypeId ?? 0);
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [dirty, setDirty] = useState(false);
  const sendOnce = useRequestKey();
  const save = useMutation<IntakeDay, ApiProblem, CalorieEntryFields>({
    networkMode: "always",
    mutationFn: async (submitted) => {
      const request = toCalorieEntryRequest(submitted);
      if ("problems" in request) throw { type: "about:blank", status: 422, detail: "Enter calories.", errors: Object.entries(request.problems).map(([location, message]) => ({ location, message })) } satisfies ApiProblem;
      if (editing.mode === "add") return addEntry(date, editing.group.mealTypeId, request.body, sendOnce);
      if (editing.mode === "byHand") return typeRecipeEntryByHand(date, editing.entry.id, request.body);
      const saved = await saveEntry(date, editing.entry.id, request.body);
      return mealTypeId === editing.entry.mealTypeId ? saved : moveEntry(date, editing.entry.id, mealTypeId);
    },
    onMutate: () => setProblems({}),
    onSuccess: onDone,
    onError: (error) => setProblems(Object.fromEntries((error.errors ?? []).map(({ location, message }) => [location ?? "", message ?? ""]))),
  });
  useReloadHold(dirty || save.isPending);

  function change(part: Partial<CalorieEntryFields>) {
    setForm((current) => ({ ...current, ...part }));
    setDirty(true);
  }
  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!offline && !save.isPending) save.mutate(form);
  }
  // A placeholder copied from a plan opens on its warning, ready for its kcal.
  const missingKcal = entry && needsKcal(entry);
  return <form noValidate className="space-y-4" onSubmit={submit}>
    {missingKcal && entry.warnings?.map((warning) => <p key={warning.code} className="rounded-lg border border-ui-line-strong p-3 text-sm">{warning.message}</p>)}
    <fieldset disabled={offline || save.isPending} className="min-w-0 space-y-4">
      <TextField label="Name" value={form.name} error={problems.name} onChange={(name) => change({ name })} />
      <TextField label="Calories (kcal)" type="number" step="any" inputMode="decimal" ref={caloriesRef} value={form.calories} error={problems.calories} onChange={(calories) => change({ calories })} />
      <div className="grid grid-cols-3 gap-3">
        <TextField label="Protein (g)" type="number" step="any" inputMode="decimal" value={form.protein} error={problems.protein} onChange={(protein) => change({ protein })} />
        <TextField label="Fat (g)" type="number" step="any" inputMode="decimal" value={form.fat} error={problems.fat} onChange={(fat) => change({ fat })} />
        <TextField label="Carbs (g)" type="number" step="any" inputMode="decimal" value={form.carbs} error={problems.carbs} onChange={(carbs) => change({ carbs })} />
      </div>
      <p className="text-sm text-ui-muted">Protein, fat and carbs left blank count as 0.</p>
      {entry && <MealTypeChoice value={mealTypeId} mealTypes={mealTypes} error={problems.mealTypeId} disabled={offline || save.isPending} onChange={(id) => { setMealTypeId(id); setDirty(true); }} />}
    </fieldset>
    <div className="flex items-start gap-2">
      <Button type="submit" kind="main" disabled={offline || save.isPending}>{editing.mode === "add" ? "Add entry" : "Save entry"}</Button>
      {secondaryAction}
    </div>
    {offline && <Message kind="status">{offlineReason}</Message>}
    {save.isError && Object.keys(problems).length === 0 && <Message kind="error">{problemMessage(save.error, "Couldn't save the entry.")}</Message>}
  </form>;
}

// A food entry changes its amount, unit and meal type; it counts from the copy
// it made of its food, so the food's later changes never reach it.
function FoodEntryEdit({ date, entry, food, mealTypes, secondaryAction, onDone }: { date: string; entry: IntakeEntry; food: IntakeFoodEntry; mealTypes: MealTypeGroup[]; secondaryAction: ReactNode; onDone: (day: IntakeDay) => void }) {
  const [mealTypeId, setMealTypeId] = useState(entry.mealTypeId);
  return <FoodEntryForm name={entry.name} copy={food} initial={{ amount: String(food.amount), unit: food.unit }} submitLabel="Save entry" offlineReason={offlineReason}
    secondaryAction={secondaryAction} changed={mealTypeId !== entry.mealTypeId} onSaved={onDone}
    save={async (amount) => {
      const saved = await changeFoodAmount(date, entry.id, amount);
      return mealTypeId === entry.mealTypeId ? saved : moveEntry(date, entry.id, mealTypeId);
    }}>
    {(disabled) => <MealTypeChoice value={mealTypeId} mealTypes={mealTypes} disabled={disabled} onChange={setMealTypeId} />}
  </FoodEntryForm>;
}

// A recipe entry changes its servings and meal type, counted from the macros
// it copied. With unknown macros it warns and offers to type kcal by hand.
function RecipeEntryEdit({ date, entry, recipe, mealTypes, secondaryAction, onDone, onTypeByHand }: { date: string; entry: IntakeEntry; recipe: IntakeRecipeEntry; mealTypes: MealTypeGroup[]; secondaryAction: ReactNode; onDone: (day: IntakeDay) => void; onTypeByHand: () => void }) {
  const { offline } = useOfflineStatus();
  const [mealTypeId, setMealTypeId] = useState(entry.mealTypeId);
  return <>
    {entry.warnings?.map((warning) => <div key={warning.code} className="mb-4 rounded-lg border border-ui-line-strong p-3">
      <p className="text-sm">{warning.message}</p>
      <Button disabled={offline} onClick={onTypeByHand}>Type kcal by hand</Button>
    </div>)}
    <RecipeEntryForm name={entry.name} perServing={recipe.perServing} initial={String(recipe.servings)} submitLabel="Save entry" offlineReason={offlineReason}
      secondaryAction={secondaryAction} changed={mealTypeId !== entry.mealTypeId} onSaved={onDone}
      save={async (servings) => {
        const saved = await changeRecipeServings(date, entry.id, servings);
        return mealTypeId === entry.mealTypeId ? saved : moveEntry(date, entry.id, mealTypeId);
      }}>
      {(disabled) => <MealTypeChoice value={mealTypeId} mealTypes={mealTypes} disabled={disabled} onChange={setMealTypeId} />}
    </RecipeEntryForm>
  </>;
}

// Asks before something is removed from the day, naming what goes.
function ConfirmRemove({ title, question, problem, pending, onConfirm, onClose }: { title: string; question: string; problem?: string; pending: boolean; onConfirm: () => void; onClose: () => void }) {
  const { offline } = useOfflineStatus();
  return <DeletePopup title={title} closeLabel="Close" cancelLabel="Keep" deleteLabel="Remove" onClose={onClose}
    disabled={offline || pending} onDelete={onConfirm}>
    <p>{question}</p>
    {problem && <Message kind="error">{problem}</Message>}
    {offline && <Message kind="status">{offlineReason}</Message>}
  </DeletePopup>;
}

function RemoveEntry({ date, entryId, onClose }: { date: string; entryId: number; onClose: () => void }) {
  const { offline } = useOfflineStatus();
  const client = useQueryClient();
  const remove = useMutation<IntakeDay, ApiProblem>({
    networkMode: "always",
    mutationFn: () => removeEntry(date, entryId),
    onSuccess: (day) => {
      client.setQueryData(intakeDayKey(date), day);
      onClose();
    },
  });
  useReloadHold(remove.isPending);
  return <div>
    <InlineDelete label="Remove entry" question="Remove?"
      confirmLabel="Remove" cancelLabel="Keep" disabled={offline || remove.isPending} onDelete={() => {
        if (!offline && !remove.isPending) remove.mutate();
      }} />
    {remove.isError && <Message kind="error">{problemMessage(remove.error, "Couldn't remove the entry.")}</Message>}
  </div>;
}

function ClearDaySheet({ day, onClose }: { day: IntakeDay; onClose: () => void }) {
  const client = useQueryClient();
  const clear = useMutation<IntakeDay, ApiProblem>({
    networkMode: "always",
    mutationFn: () => clearDay(day.date),
    onSuccess: (cleared) => {
      client.setQueryData(intakeDayKey(day.date), cleared);
      onClose();
    },
  });
  useReloadHold(clear.isPending);
  const count = entryCount(day);
  return <ConfirmRemove title="Clear day" question={`Remove all ${count} ${count === 1 ? "entry" : "entries"} from ${longDateLabel(day.date)}?`}
    problem={clear.isError ? problemMessage(clear.error, "Couldn't clear the day.") : undefined}
    pending={clear.isPending} onConfirm={() => clear.mutate()} onClose={onClose} />;
}

function entryCount(day: IntakeDay) {
  return day.mealTypes.reduce((count, group) => count + group.entries.length, 0);
}

function EntrySheet({ date, editing, mealTypes, onClose }: { date: string; editing: Editing; mealTypes: MealTypeGroup[]; onClose: () => void }) {
  const client = useQueryClient();
  const { offline } = useOfflineStatus();
  const [step, setStep] = useState<AddStep>("search");
  // Kept here, so that choosing another one returns to where the last was found.
  const [section, setSection] = useState<FoodSection>("foods");
  const [byHand, setByHand] = useState(false);
  const calories = useRef<HTMLInputElement>(null);
  const sendOnce = useRequestKey();
  const done = (day: IntakeDay) => {
    client.setQueryData(intakeDayKey(date), day);
    onClose();
  };
  // Adding a Catalog product or a custom food made it a Food.
  const doneWithNewFood = (day: IntakeDay) => {
    done(day);
    void client.invalidateQueries({ queryKey: foodsKey });
  };
  if (editing.mode !== "add") {
    const { entry } = editing;
    const removeAction = <RemoveEntry date={date} entryId={entry.id} onClose={onClose} />;
    const focusCalories = !entry.recipe && !entry.food && needsKcal(entry);
    return <Popup title="Edit entry" closeLabel="Close" onClose={onClose} initialFocus={focusCalories ? calories : undefined}>
      {byHand
        ? <CalorieEntryForm date={date} editing={{ mode: "byHand", entry }} mealTypes={mealTypes} onDone={done}
          caloriesRef={(field) => { field?.focus({ preventScroll: true }); }} />
        : entry.food
          ? <FoodEntryEdit date={date} entry={entry} food={entry.food} mealTypes={mealTypes} secondaryAction={removeAction} onDone={done} />
          : entry.recipe
            ? <RecipeEntryEdit date={date} entry={entry} recipe={entry.recipe} mealTypes={mealTypes} secondaryAction={removeAction} onDone={done} onTypeByHand={() => setByHand(true)} />
            : <CalorieEntryForm date={date} editing={editing} mealTypes={mealTypes} secondaryAction={removeAction} caloriesRef={calories} onDone={done} />}
    </Popup>;
  }
  const { group } = editing;
  const chooseAnotherFood = <Button onClick={() => setStep("search")}>Choose another food</Button>;
  return <Popup title={`Add to ${group.name}`} closeLabel="Close" onClose={onClose}>
    {step === "search" && <div className="space-y-4">
      <div className="grid grid-cols-2 gap-3">
        <Button disabled={offline} onClick={() => setStep("calorie")}>Calorie entry</Button>
        <Button disabled={offline} onClick={() => setStep("custom")}>Custom food</Button>
      </div>
      <FoodSearch onPick={(food) => setStep({ food })} onPickProduct={(product) => setStep({ product })}
        sections={{
          open: section, onOpen: setSection, onPickRecipe: (recipe) => setStep({ recipe }),
          suggestions: <RecentList date={date} mealTypeId={group.mealTypeId} detail={entryDetail} onAdded={done} />,
        }} />
      {offline && <Message kind="status">{offlineReason}</Message>}
    </div>}
    {step === "calorie" && <CalorieEntryForm date={date} editing={editing} mealTypes={mealTypes} onDone={done} />}
    {step === "custom" && <CustomFoodForm date={date} mealTypeId={group.mealTypeId} offlineReason={offlineReason}
      secondaryAction={<Button onClick={() => setStep("search")}>Choose a food instead</Button>}
      onSaved={doneWithNewFood} onWithoutMacros={(name) => setStep({ calorieNamed: name })} />}
    {typeof step === "object" && "calorieNamed" in step && <CalorieEntryForm date={date} editing={editing} mealTypes={mealTypes} name={step.calorieNamed} onDone={done} />}
    {typeof step === "object" && !("calorieNamed" in step) && (
      "food" in step
        ? <FoodEntryForm key={step.food.id} name={step.food.name} copy={copyOfFood(step.food)} initial={{ amount: "", unit: step.food.basis }}
          submitLabel="Add entry" offlineReason={offlineReason} secondaryAction={chooseAnotherFood} changed onSaved={done}
          save={(amount) => addFoodEntry(date, group.mealTypeId, { foodId: step.food.id }, amount, sendOnce)} />
        : "product" in step
          ? <FoodEntryForm key={step.product.key} name={step.product.foodName} copy={copyOfProduct(step.product)} initial={{ amount: "", unit: step.product.basis }}
            submitLabel="Add entry" offlineReason={offlineReason} secondaryAction={chooseAnotherFood} changed onSaved={doneWithNewFood}
            save={(amount) => addFoodEntry(date, group.mealTypeId, { catalogKey: step.product.key }, amount, sendOnce)} />
          : <RecipeEntryForm key={step.recipe.id} name={step.recipe.name} perServing={step.recipe.macros} initial="1"
            submitLabel="Add entry" offlineReason={offlineReason} changed onSaved={done}
            secondaryAction={<Button onClick={() => setStep("search")}>Choose another recipe</Button>}
            save={(servings) => addRecipeEntry(date, group.mealTypeId, step.recipe.id, servings, sendOnce)} />
    )}
  </Popup>;
}

// How much was eaten, then what it adds, or why it adds nothing.
function entryDetail(entry: IntakeEntry) {
  const amount = entry.food ? `${formatAmount(entry.food.amount, entry.food.unit)} · ` : entry.recipe ? `${servingsLabel(entry.recipe.servings)} · ` : "";
  const adds = entry.recipe && !entry.recipe.perServing ? "Unknown macros: adds nothing" : needsKcal(entry) ? "Needs kcal: adds nothing" : macroLine(entry.macros);
  return amount + adds + (entry.planName ? ` · From ${entry.planName}` : "");
}

// Opens the recipe an entry was copied from. Tapping the entry itself edits it.
function RecipeLink({ id, name }: { id: number; name: string }) {
  const navigate = useNavigate();
  return <NavigationLink href={`/recipes/${id}`} label={`Open recipe: ${name}`} icon={<RecipeIcon />} onNavigate={navigate} />;
}

// A meal type's totals and actions remain visible when its entries are collapsed.
function MealTypeSection({ group, open, offline, onToggle, onAdd, onCopy, onEdit }: { group: MealTypeGroup; open: boolean; offline: boolean; onToggle: () => void; onAdd: () => void; onCopy: () => void; onEdit: (entry: IntakeEntry) => void }) {
  const hasEntries = group.entries.length > 0;
  return <ListSection title={group.name} disclosure={{ open, onToggle }} notes={macroLine(group.totals)} notesBelow
    actions={<>
      {hasEntries && <IconButton label={`Copy ${group.name}`} icon={<CopyIcon />} disabled={offline} onClick={onCopy} />}
      <IconButton kind="main" label={`Add to ${group.name}`} icon={<PlusIcon />} disabled={offline} onClick={onAdd} />
    </>}>
    {hasEntries && <List label={`${group.name} entries`}>
      {group.entries.map((entry) => <Row key={entry.id} name={entry.name} detail={entryDetail(entry)} onOpen={() => onEdit(entry)}
        actions={entry.recipe?.recipeId && <RecipeLink id={entry.recipe.recipeId} name={entry.name} />} />)}
    </List>}
  </ListSection>;
}

export function Intake() {
  const navigate = useNavigate();
  const { date: chosen } = useParams();
  const today = toCalendarDate(new Date());
  const date = chosen ?? today;
  const { offline } = useOfflineStatus();
  const [editing, setEditing] = useState<Editing>();
  const [settingGoal, setSettingGoal] = useState(false);
  const [addingPlan, setAddingPlan] = useState(false);
  // The intake meal being copied, or the whole day.
  const [copying, setCopying] = useState<MealTypeGroup | "day">();
  const [clearing, setClearing] = useState(false);
  const [collapsed, setCollapsed] = useState(readCollapsedMealTypes);
  const day = useQuery({
    queryKey: intakeDayKey(date),
    queryFn: () => fetchIntakeDay(date),
    networkMode: "always",
    retry: offline ? false : 1,
    enabled: isCalendarDate(date),
  });
  if (!isCalendarDate(date)) return <Navigate to="/intake" replace />;
  return <ZivaPage title="Intake" actions={date !== today ? <TextLink href="/intake" onNavigate={navigate}>Today</TextLink> : undefined}>
    <WeekStrip date={date} today={today} />
    <h2 className="mt-4 text-xl font-semibold">{longDateLabel(date)}</h2>
    {day.data && <DayTotals day={day.data} offline={offline} onSetGoal={() => setSettingGoal(true)} />}
    <div className="mt-3 grid grid-cols-3 gap-2">
      <Button disabled={offline} onClick={() => setAddingPlan(true)}>Add plan</Button>
      <Button disabled={offline || !day.data || entryCount(day.data) === 0} onClick={() => setCopying("day")}>Copy day</Button>
      <Button disabled={offline || !day.data || entryCount(day.data) === 0} onClick={() => setClearing(true)}>Clear day</Button>
    </div>
    {offline && <Message kind="status">{offlineReason}</Message>}
    {day.isPending && <Message kind="status">Loading the day…</Message>}
    {day.isError && <Message kind="error">{offline ? `${offlineReason} Try again when you're online.` : "Couldn't load the day."}</Message>}
    {day.data && <div className="mt-4 space-y-3">
      {day.data.mealTypes.map((group) => <MealTypeSection key={group.mealTypeId} group={group} offline={offline}
        open={!collapsed.includes(group.mealTypeId)} onToggle={() => setCollapsed(toggleCollapsedMealType(group.mealTypeId))}
        onAdd={() => setEditing({ mode: "add", group })} onCopy={() => setCopying(group)} onEdit={(entry) => setEditing({ mode: "edit", entry })} />)}
    </div>}
    {editing && day.data && <EntrySheet key={editing.mode === "add" ? `add-${editing.group.mealTypeId}` : editing.entry.id}
      date={date} editing={editing} mealTypes={day.data.mealTypes} onClose={() => setEditing(undefined)} />}
    {clearing && day.data && <ClearDaySheet day={day.data} onClose={() => setClearing(false)} />}
    {addingPlan && <PlanCopySheet date={date} today={today} offlineReason={offlineReason} onClose={() => setAddingPlan(false)} />}
    {copying && day.data && <IntakeCopySheet day={day.data} meal={copying === "day" ? undefined : copying} today={today} offlineReason={offlineReason} onClose={() => setCopying(undefined)} />}
    {settingGoal && day.data && <GoalSheet day={day.data} today={today} offlineReason={offlineReason} onClose={() => setSettingGoal(false)} />}
  </ZivaPage>;
}
