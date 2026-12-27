import type { Plan } from "./planData";

type Days = Plan["days"];

let lastRowId = 0;

// The ID of a day or meal added here, until the server gives it one. It is below 0,
// so it's never one of the server's.
export function newRowId() {
  lastRowId -= 1;
  return lastRowId;
}

// createRowIds remembers which ID the server gave each day and meal added here. The
// editor goes on using the ID it knows a row by, so that a save changes nothing in
// what's open, and the server is sent its own, also by changes made before the
// answer came.
export function createRowIds() {
  const serverIds = new Map<number, number>();
  // Apart, because a day and a meal can have the same ID on the server.
  const editorDayIds = new Map<number, number>();
  const editorMealIds = new Map<number, number>();

  const toServer = (id?: number) => (id !== undefined && id < 0 ? serverIds.get(id) : id);
  type Swap = (id?: number) => number | undefined;
  const toEditor = (editorIds: Map<number, number>): Swap => (id) => (id === undefined ? undefined : editorIds.get(id) ?? id);
  const withIds = (days: Days, dayId: Swap, mealId: Swap): Days =>
    days.map((day) => ({ ...day, id: dayId(day.id), meals: day.meals.map((meal) => ({ ...meal, id: mealId(meal.id) })) }));

  const remember = (editorIds: Map<number, number>) => (id?: number, given?: number) => {
    if (id === undefined || id > 0 || given === undefined) return;
    serverIds.set(id, given);
    editorIds.set(given, id);
  };
  const rememberDay = remember(editorDayIds);
  // rememberMeal takes the ID of a meal added here and the one the server gave it.
  const rememberMeal = remember(editorMealIds);

  return {
    toServer,
    rememberMeal,
    // A day or meal the server doesn't have yet goes without an ID.
    forServer: (days: Days) => withIds(days, toServer, toServer),
    forEditor: (days: Days) => withIds(days, toEditor(editorDayIds), toEditor(editorMealIds)),
    // learn remembers the IDs of days saved with new rows in them, from those days
    // as the server answered with them. An answer names at most one new ID, so the
    // others are found by their place: the server keeps the order of the days, and
    // that of the meals within a type.
    learn(edited: Days, saved: Days) {
      edited.forEach((day, index) => {
        const stored = saved[index];
        if (!stored) return;
        rememberDay(day.id, stored.id);
        const known = new Set(day.meals.map(({ id }) => toServer(id)));
        const added = stored.meals.filter(({ id }) => !known.has(id));
        for (const meal of day.meals.filter(({ id }) => toServer(id) === undefined)) {
          const match = added.findIndex(({ mealTypeId }) => mealTypeId === meal.mealTypeId);
          if (match !== -1) rememberMeal(meal.id, added.splice(match, 1)[0]?.id);
        }
      });
    },
  };
}

export type RowIds = ReturnType<typeof createRowIds>;
