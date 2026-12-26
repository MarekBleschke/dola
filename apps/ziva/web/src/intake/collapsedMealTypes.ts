// Which meal type sections the intake page shows collapsed. Every section
// starts expanded; a collapsed one stays so on this device, on every day, until
// it is expanded again.

const storageKey = "intake-collapsed-meal-types-v1";

export function readCollapsedMealTypes(): number[] {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(storageKey) ?? "[]");
    return Array.isArray(stored) ? stored.filter((id): id is number => typeof id === "number") : [];
  } catch {
    return [];
  }
}

// Collapses an expanded meal type, or expands a collapsed one, and returns
// the collapsed meal types as they now are.
export function toggleCollapsedMealType(mealTypeId: number): number[] {
  const current = readCollapsedMealTypes();
  const next = current.includes(mealTypeId) ? current.filter((id) => id !== mealTypeId) : [...current, mealTypeId];
  try {
    localStorage.setItem(storageKey, JSON.stringify(next));
  } catch {
    // A device that won't store it still collapses the section for this visit.
  }
  return next;
}
