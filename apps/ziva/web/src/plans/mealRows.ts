import { formatServings } from "../numbers";
import type { Plan } from "./planData";

export type Meal = Plan["days"][number]["meals"][number];

// A meal has no id of its own, and sorting moves it: its key is what keeps what's
// typed into a row on that row.
export type MealRow = Meal & { key: number };

let lastRowKey = 0;

export function newMealRow(meal: Meal): MealRow {
  lastRowKey += 1;
  return { ...meal, key: lastRowKey };
}

export function toMeal({ mealTypeId, recipeId, placeholderName, servings }: MealRow): Meal {
  return { mealTypeId, recipeId, placeholderName, servings };
}

// The type "Add meal" starts from: the first the day doesn't have yet, or the first
// of all when the day has every one.
export function firstFreeMealType<MealType extends { id: number }>(mealTypes: MealType[], meals: Meal[]) {
  return mealTypes.find(({ id }) => !meals.some(({ mealTypeId }) => mealTypeId === id)) ?? mealTypes[0];
}

// The order the server will save, so that a meal moves when its type changes and
// not when the plan is next loaded. A type the list doesn't hold yet was only just
// added, and new types go last.
export function inMealTypeOrder<Row extends Meal>(meals: Row[], mealTypes: { id: number }[]) {
  const position = new Map(mealTypes.map(({ id }, index) => [id, index]));
  const positionOf = ({ mealTypeId }: Meal) => position.get(mealTypeId) ?? mealTypes.length;
  return meals.toSorted((a, b) => positionOf(a) - positionOf(b));
}

// How much of a recipe the plan uses against what the recipe makes, as in
// "in plan 5/6". A recipe the plan doesn't use has nothing to say.
export function inPlanLabel(days: { meals: Meal[] }[], recipe: { id: number; servings: number }) {
  const meals = days.flatMap(({ meals }) => meals).filter(({ recipeId }) => recipeId === recipe.id);
  if (meals.length === 0) return undefined;
  const total = meals.reduce((sum, { servings }) => sum + servings, 0);
  return `in plan ${formatServings(total)}/${formatServings(recipe.servings)}`;
}

type Macros = { calories: number; protein: number; carbs: number; fat: number };
type RecipeMacros = { id: number; macros: Macros | null };

// Per serving. Nothing for a placeholder or a recipe with unknown macros, which is
// what makes a day incomplete.
function macrosOf({ recipeId }: Meal, recipes: RecipeMacros[]) {
  return recipes.find(({ id }) => id === recipeId)?.macros ?? null;
}

// A day's totals as it stands in the editor, ahead of the save that will bring the
// server's view up to date. A placeholder has no recipe, so it adds nothing, and
// nor does a recipe with unknown macros.
export function dayMacros(meals: Meal[], recipes: RecipeMacros[]): Macros {
  const total = { calories: 0, protein: 0, carbs: 0, fat: 0 };
  for (const meal of meals) {
    const { servings } = meal;
    const macros = macrosOf(meal, recipes);
    if (!macros) continue;
    total.calories += macros.calories * servings;
    total.protein += macros.protein * servings;
    total.carbs += macros.carbs * servings;
    total.fat += macros.fat * servings;
  }
  return total;
}

// A meal's kcal for all its servings, or why there is no figure to show: it has no
// recipe, or its recipe's macros aren't known.
export function mealKcal(meal: Meal, recipes: RecipeMacros[]): number | "placeholder" | "unknown" {
  if (meal.recipeId === null) return "placeholder";
  const macros = macrosOf(meal, recipes);
  return macros ? macros.calories * meal.servings : "unknown";
}

// An incomplete day has meals that dayMacros can only count as 0, so its totals are
// lower than what will be eaten. A day with no meals isn't one.
export function isDayIncomplete(meals: Meal[], recipes: RecipeMacros[]) {
  return meals.some((meal) => macrosOf(meal, recipes) === null);
}
