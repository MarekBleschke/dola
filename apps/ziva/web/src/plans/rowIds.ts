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
  const editorIds = new Map<number, number>();

  const toServer = (id?: number) => (id !== undefined && id < 0 ? serverIds.get(id) : id);
  const toEditor = (id?: number) => (id === undefined ? undefined : editorIds.get(id) ?? id);
  const withIds = (days: Days, replace: (id?: number) => number | undefined): Days =>
    days.map((day) => ({ ...day, id: replace(day.id), meals: day.meals.map((meal) => ({ ...meal, id: replace(meal.id) })) }));

  function remember(id?: number, given?: number) {
    if (id === undefined || id > 0 || given === undefined) return;
    serverIds.set(id, given);
    editorIds.set(given, id);
  }

  return {
    // A day or meal the server doesn't have yet goes without an ID.
    forServer: (days: Days) => withIds(days, toServer),
    forEditor: (days: Days) => withIds(days, toEditor),
    // learn takes the days as the editor saved them and as the server answered. The
    // server keeps the order of the days, and that of the meals within a type.
    learn(edited: Days, saved: Days) {
      edited.forEach((day, index) => {
        const stored = saved[index];
        if (!stored) return;
        remember(day.id, stored.id);
        const known = new Set(day.meals.map(({ id }) => toServer(id)));
        const added = stored.meals.filter(({ id }) => !known.has(id));
        for (const meal of day.meals.filter(({ id }) => toServer(id) === undefined)) {
          const match = added.findIndex(({ mealTypeId }) => mealTypeId === meal.mealTypeId);
          if (match !== -1) remember(meal.id, added.splice(match, 1)[0]?.id);
        }
      });
    },
  };
}
