import type { Meal, MealRow } from "./mealRows";
import { inMealTypeOrder } from "./mealRows";
import type { Day, DayRow } from "./dayRows";
import {
  addPlanDay, addPlanMeal, changePlanMeal, movePlanDay, removePlanDay, removePlanMeal, renamePlanDay, savePlan,
  type MealChange, type Plan,
} from "./planData";
import type { RowIds } from "./rowIds";

type MealTypes = { id: number }[];

// What saving a change needs. `plan` is the stored plan, with the editor's IDs.
type Saving = {
  plan: Plan;
  rowIds: RowIds;
  // The request key of an add of this new row with this content.
  keyFor: (rowId: number, content: unknown) => string;
};

type PlanPart = "day" | "meal";

// One change made in the editor. `apply` shows it before it is saved. It can run
// many times and on a newer plan than the change was made on, so it gives the same
// new rows the same IDs every time, and skips what is no longer there. `save`
// returns the plan as the server has it now.
export type PlanChange = {
  apply: (plan: Plan) => Plan;
  save: (saving: Saving) => Promise<Plan>;
  // What a 404 says is gone when the plan itself isn't. A change that needs no day
  // or meal has none.
  missingPart?: PlanPart;
};

// The day or meal that a change is for was deleted elsewhere.
export class DeletedElsewhereError extends Error {}

// The server's ID of a row. It has none when the row's own add failed.
function stored(rowIds: RowIds, id: number, what: PlanPart) {
  const known = rowIds.toServer(id);
  if (known === undefined) throw new Error(`This ${what} wasn't saved, so it can't be changed. If the plan doesn't have it, add it again.`);
  return known;
}

const withoutId = ({ mealTypeId, recipeId, placeholderName, servings }: Meal) => ({ mealTypeId, recipeId, placeholderName, servings });

const onDay = (plan: Plan, dayId: number, edit: (day: Day) => Day): Plan => ({ ...plan, days: plan.days.map((day) => (day.id === dayId ? edit(day) : day)) });

// Puts a day after another one, or first. Without that other day, last.
function insertDay(days: Day[], day: Day, after: number | null) {
  const before = days.findIndex(({ id }) => id === after);
  return days.toSpliced(after === null ? 0 : before === -1 ? days.length : before + 1, 0, day);
}

// Adds a day after another one, or last.
export function addDay(day: DayRow, after?: number): PlanChange {
  return {
    missingPart: after === undefined ? undefined : "day",
    apply: (plan) => ({ ...plan, days: after === undefined ? [...plan.days, day] : insertDay(plan.days, day, after) }),
    async save({ plan, rowIds, keyFor }) {
      const place = after === undefined ? { place: "bottom" as const } : { place: "after" as const, after: stored(rowIds, after, "day") };
      const content = { label: day.label, meals: day.meals.map(withoutId), ...place };
      const { saved, addedId } = await addPlanDay(plan.id, content, keyFor(day.id, content));
      rowIds.learn([day], saved.days.filter(({ id }) => id === addedId));
      return saved;
    },
  };
}

export function renameDay(dayId: number, label: string): PlanChange {
  return {
    missingPart: "day",
    apply: (plan) => onDay(plan, dayId, (day) => ({ ...day, label })),
    save: ({ plan, rowIds }) => renamePlanDay(plan.id, stored(rowIds, dayId, "day"), label),
  };
}

// Moves a day after another one, or to the top for null.
export function moveDay(dayId: number, after: number | null): PlanChange {
  return {
    missingPart: "day",
    apply(plan) {
      const day = plan.days.find(({ id }) => id === dayId);
      return day ? { ...plan, days: insertDay(plan.days.filter((other) => other !== day), day, after) } : plan;
    },
    save: ({ plan, rowIds }) => movePlanDay(plan.id, stored(rowIds, dayId, "day"), after === null ? { place: "top" } : { place: "after", after: stored(rowIds, after, "day") }),
  };
}

export function removeDay(dayId: number): PlanChange {
  return {
    missingPart: "day",
    apply: (plan) => ({ ...plan, days: plan.days.filter(({ id }) => id !== dayId) }),
    save: ({ plan, rowIds }) => removePlanDay(plan.id, stored(rowIds, dayId, "day")),
  };
}

export function addMeal(dayId: number, meal: MealRow, mealTypes: MealTypes): PlanChange {
  return {
    missingPart: "day",
    apply: (plan) => onDay(plan, dayId, (day) => ({ ...day, meals: inMealTypeOrder([...day.meals, meal], mealTypes) })),
    async save({ plan, rowIds, keyFor }) {
      const day = stored(rowIds, dayId, "day");
      const content = withoutId(meal);
      const { saved, addedId } = await addPlanMeal(plan.id, day, content, keyFor(meal.id, { day, content }));
      rowIds.rememberMeal(meal.id, addedId);
      return saved;
    },
  };
}

// The fields that differ, or undefined when none does. Only they are saved, so
// that another field changed elsewhere stays as it is.
export function mealChange(before: Meal, after: Meal): MealChange | undefined {
  const change: MealChange = {};
  if (after.mealTypeId !== before.mealTypeId) change.mealTypeId = after.mealTypeId;
  if (after.servings !== before.servings) change.servings = after.servings;
  if (after.recipeId !== null) {
    if (after.recipeId !== before.recipeId) change.recipeId = after.recipeId;
  } else if (before.recipeId !== null || after.placeholderName !== before.placeholderName) {
    change.placeholderName = after.placeholderName ?? "";
  }
  return Object.keys(change).length ? change : undefined;
}

export function changeMeal(mealId: number, change: MealChange, mealTypes: MealTypes): PlanChange {
  const changed = (meal: Meal): Meal => ({
    ...meal, ...change,
    ...(change.recipeId !== undefined && { placeholderName: undefined }),
    ...(change.placeholderName !== undefined && { recipeId: null }),
  });
  return {
    missingPart: "meal",
    apply: (plan) => ({
      ...plan,
      days: plan.days.map((day) => day.meals.some(({ id }) => id === mealId)
        ? { ...day, meals: inMealTypeOrder(day.meals.map((meal) => (meal.id === mealId ? changed(meal) : meal)), mealTypes) }
        : day),
    }),
    save: ({ plan, rowIds }) => changePlanMeal(plan.id, stored(rowIds, mealId, "meal"), change),
  };
}

export function removeMeal(mealId: number): PlanChange {
  return {
    missingPart: "meal",
    apply: (plan) => ({ ...plan, days: plan.days.map((day) => ({ ...day, meals: day.meals.filter(({ id }) => id !== mealId) })) }),
    save: ({ plan, rowIds }) => removePlanMeal(plan.id, stored(rowIds, mealId, "meal")),
  };
}

// Any other change, saved as the whole plan with its revision. `edit` works on the
// latest plan, so that it keeps what changes saved before it brought. `dayIds` are
// the days it can't do without.
export function changePlan(edit: (plan: Plan) => Plan, dayIds: Iterable<number> = []): PlanChange {
  const needed = [...dayIds];
  return {
    missingPart: needed.length ? "day" : undefined,
    apply: edit,
    async save({ plan, rowIds }) {
      if (!needed.every((needs) => plan.days.some(({ id }) => id === needs))) throw new DeletedElsewhereError();
      const edited = edit(plan);
      const saved = await savePlan({ ...edited, days: rowIds.forServer(edited.days) });
      rowIds.learn(edited.days, saved.days);
      return saved;
    },
  };
}
