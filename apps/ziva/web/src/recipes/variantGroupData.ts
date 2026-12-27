// Variant groups as the device shows them: the recipe library and the recipe
// pickers group recipes into one row per variant group, its variants ordered by
// kcal per serving, with their macro ranges on the collapsed row.
import { api } from "../api/client";
import { ApiError } from "../api/errors";
import type { components } from "../api/schema";
import type { SendOnce } from "../useRequestKey";
import { formatMacro, formatMacroWhole } from "../numbers";
import { matchRecipes, nameMatches, type RecipeMatch } from "./libraryFilter";

export type VariantGroup = components["schemas"]["VariantGroup"];

export const variantGroupsKey = ["variant-groups"];

export async function fetchVariantGroups() {
  const { data, error, response } = await api.GET("/variant-groups");
  if (error) throw new ApiError(response.status, error);
  return data;
}

// Both refuse a blank name (422) or one another group has, ignoring case (409),
// with an ApiError whose message says so.
export async function createVariantGroup(name: string) {
  const { data, error, response } = await api.POST("/variant-groups", { body: { name } });
  if (error) throw new ApiError(response.status, error);
  return data;
}

export async function renameVariantGroup(id: number, name: string) {
  const { data, error, response } = await api.PATCH("/variant-groups/{id}", { params: { path: { id } }, body: { name } });
  if (error) throw new ApiError(response.status, error);
  return data;
}

// Putting a recipe in a group moves it from any other; removing it makes it
// stand alone again. Both answer 404 for a group or recipe that is gone.
export async function addRecipeToVariantGroup(id: number, recipeId: number) {
  const { data, error, response } = await api.PUT("/variant-groups/{id}/recipes/{recipeId}", { params: { path: { id, recipeId } } });
  if (error) throw new ApiError(response.status, error);
  return data;
}

export async function removeRecipeFromVariantGroup(id: number, recipeId: number) {
  const { data, error, response } = await api.DELETE("/variant-groups/{id}/recipes/{recipeId}", { params: { path: { id, recipeId } } });
  if (error) throw new ApiError(response.status, error);
  return data;
}

// What grouping needs of a recipe: a recipe summary has it all, and an intake
// recipe hit leaves out what it doesn't know.
type Groupable = { name: string; macros?: { calories: number; protein: number; fat: number; carbs: number } | null; variantGroup?: VariantGroup | null };

export type Range = { min: number; max: number };

// The lowest and highest of each macro per serving, among the recipes whose
// macros are known.
export type MacroRanges = { calories: Range; protein: Range; fat: Range; carbs: Range };

export type LibraryRow<Recipe> =
  | { kind: "recipe"; recipe: Recipe }
  | { kind: "group"; group: VariantGroup; variants: Recipe[]; macros: MacroRanges | undefined };

const collator = new Intl.Collator(undefined, { sensitivity: "accent" });

// The recipes by kcal per serving, fewest first, those with unknown kcal last.
// Recipes with the same kcal keep their order.
export function byKcal<Recipe extends Pick<Groupable, "macros">>(recipes: Recipe[]): Recipe[] {
  const kcal = (recipe: Recipe) => recipe.macros?.calories ?? Infinity;
  return [...recipes].sort((a, b) => kcal(a) - kcal(b));
}

const range = (values: number[]): Range => ({ min: Math.min(...values), max: Math.max(...values) });

// The macro ranges of the recipes whose macros are known, undefined when none
// are. One recipe's are its own macros.
export function macroRanges(recipes: Pick<Groupable, "macros">[]): MacroRanges | undefined {
  const known = recipes.flatMap(({ macros }) => (macros ? [macros] : []));
  if (known.length === 0) return undefined;
  return {
    calories: range(known.map(({ calories }) => calories)),
    protein: range(known.map(({ protein }) => protein)),
    fat: range(known.map(({ fat }) => fat)),
    carbs: range(known.map(({ carbs }) => carbs)),
  };
}

function rangeLabel({ min, max }: Range, format: (value: number) => string) {
  const low = format(min);
  const high = format(max);
  return low === high ? low : `${low}–${high}`;
}

// The parts of one line of kcal and grams of protein, fat and carbs per
// serving, as intake writes macros: the same for a recipe and, as ranges, for a
// group. The line joins them with " · " and wraps only between them.
export function macroParts(ranges: MacroRanges | undefined): string[] {
  if (!ranges) return ["macros unknown"];
  return [
    `${rangeLabel(ranges.calories, formatMacroWhole)} kcal`,
    `P ${rangeLabel(ranges.protein, formatMacro)}`,
    `F ${rangeLabel(ranges.fat, formatMacro)}`,
    `C ${rangeLabel(ranges.carbs, formatMacro)}`,
  ];
}

export function variantCountLabel(count: number) {
  if (count === 0) return "no variants";
  return `${count} ${count === 1 ? "variant" : "variants"}`;
}

// One row per recipe outside any group and one per group holding its recipes,
// all sorted by name (a group by its own). A group's variants are ordered by
// kcal. Groups with no recipes among recipes show only with emptyGroups, as
// the library shows them and pickers don't.
export function groupRecipes<Recipe extends Groupable>(
  recipes: Recipe[],
  groups: VariantGroup[],
  { emptyGroups = false }: { emptyGroups?: boolean } = {},
): LibraryRow<Recipe>[] {
  const members = new Map<number, { group: VariantGroup; variants: Recipe[] }>();
  if (emptyGroups) for (const group of groups) members.set(group.id, { group, variants: [] });
  const rows: LibraryRow<Recipe>[] = [];
  for (const recipe of recipes) {
    const group = recipe.variantGroup;
    if (!group) {
      rows.push({ kind: "recipe", recipe });
      continue;
    }
    const found = members.get(group.id) ?? { group: groups.find(({ id }) => id === group.id) ?? group, variants: [] };
    found.variants.push(recipe);
    members.set(group.id, found);
  }
  for (const { group, variants } of members.values()) {
    rows.push({ kind: "group", group, variants: byKcal(variants), macros: macroRanges(variants) });
  }
  return byName(rows);
}

// Rows by name, a group by its own.
function byName<Row extends { kind: "recipe"; recipe: { name: string } } | { kind: "group"; group: VariantGroup }>(rows: Row[]): Row[] {
  const name = (row: Row) => (row.kind === "group" ? row.group.name : row.recipe.name);
  return rows.sort((a, b) => collator.compare(name(a), name(b)));
}

// What a library list shows. The recipes in grouped are placed under their
// variant groups, if they have one, and those in individual are always rows of
// their own. A recipe is in one of the two.
export type LibraryContents<Recipe> = { groups: VariantGroup[]; grouped: Recipe[]; individual: Recipe[] };

// The whole library, as All recipes shows it.
export function libraryContents<Recipe>(recipes: Recipe[], groups: VariantGroup[]): LibraryContents<Recipe> {
  return { groups, grouped: recipes, individual: [] };
}

// A library list's rows for a search and tag: the recipes matchRecipes finds
// in contents, grouped as groupRecipes does unless they are individual, so a
// group whose name matches shows all its variants. Empty groups show while their name matches the search, which a
// blank one always does, and never under a tag, which they can't carry. With
// groupsOnly, only the groups show.
export function libraryRows<Recipe extends Groupable & { tags: string[] }>(
  { groups, grouped, individual }: LibraryContents<Recipe>,
  search: string,
  tag: string | undefined,
  groupsOnly = false,
): LibraryRow<Recipe>[] {
  const found = (recipes: Recipe[]) => matchRecipes(recipes, search, tag).map(({ recipe }) => recipe);
  const named = groups.filter(({ name }) => nameMatches(name, search));
  const rows = groupRecipes(found(grouped), named, { emptyGroups: tag === undefined });
  if (groupsOnly) return rows.filter((row) => row.kind === "group");
  return byName([...rows, ...found(individual).map((recipe) => ({ kind: "recipe" as const, recipe }))]);
}

export type PickerRow<Recipe> =
  | { kind: "recipe"; recipe: Recipe }
  | { kind: "group"; group: VariantGroup; variants: Recipe[]; macros: MacroRanges | undefined; open: boolean; highlighted: Recipe[]; pickDirectly: boolean };

// A recipe picker's rows for a search and tag: the matching recipes of contents
// grouped as matchedRows does, those in individual as rows of their own.
export function pickerRows<Recipe extends Groupable & { tags: string[] }>(
  { grouped, individual }: Pick<LibraryContents<Recipe>, "grouped" | "individual">,
  search: string,
  tag?: string,
): PickerRow<Recipe>[] {
  const alone = matchRecipes(individual, search, tag).map(({ recipe }) => ({ kind: "recipe" as const, recipe }));
  return byName([...matchedRows(matchRecipes(grouped, search, tag)), ...alone]);
}

// A picker's rows for recipes a search matched, grouped as groupRecipes does,
// so groups with no match are left out. A group opens with its variants whose
// own name matched highlighted; one that matched only by its name stays
// collapsed. A collapsed group showing one variant picks it on tap rather than
// opening. The intake search matches on the server and comes here directly.
export function matchedRows<Recipe extends Groupable>(matches: RecipeMatch<Recipe>[]): PickerRow<Recipe>[] {
  const byName = new Set(matches.flatMap(({ recipe, ownName }) => (ownName ? [recipe] : [])));
  return groupRecipes(matches.map(({ recipe }) => recipe), []).map((row) => {
    if (row.kind === "recipe") return row;
    const highlighted = row.variants.filter((variant) => byName.has(variant));
    const open = highlighted.length > 0;
    return { ...row, open, highlighted, pickDirectly: !open && row.variants.length === 1 };
  });
}

export type VariantGroupDeletion = components["schemas"]["VariantGroupDeletion"];
export type GroupDeletionMode = "ungroup" | "delete-recipes";

// How many recipes the group has and how many plan meals would become
// placeholders if they were deleted with it.
export async function previewVariantGroupDeletion(id: number) {
  const { data, error, response } = await api.GET("/variant-groups/{id}/deletion", { params: { path: { id } } });
  if (error) throw new ApiError(response.status, error);
  return data;
}

// Deletes the group, ungrouping its recipes or deleting them too. An empty
// group needs no mode.
export async function deleteVariantGroup(id: number, mode?: GroupDeletionMode) {
  const { error, response } = await api.DELETE("/variant-groups/{id}", { params: { path: { id }, query: { mode } } });
  if (error) throw new ApiError(response.status, error);
}

// Copies a recipe in a variant group into a new variant under name. A refused
// name (422) comes as an ApiError whose message says why.
export async function duplicateAsVariant(recipeId: number, name: string, sendOnce: SendOnce) {
  const { data, error, response } = await sendOnce({ recipeId, name }, (header) =>
    api.POST("/recipes/{id}/duplicate-as-variant", { params: { path: { id: recipeId }, header }, body: { name } }));
  if (error) throw new ApiError(response.status, error);
  return data;
}

// The other recipes in a recipe's variant group, by kcal: what a plan meal
// offers to switch to. Empty for a recipe in no group or alone in its group.
export function siblingVariants<Recipe extends Groupable & { id: number }>(recipes: Recipe[], recipeId: number): Recipe[] {
  const groupId = recipes.find(({ id }) => id === recipeId)?.variantGroup?.id;
  if (groupId === undefined) return [];
  return byKcal(recipes.filter(({ id, variantGroup }) => id !== recipeId && variantGroup?.id === groupId));
}

// A meal pointed at another recipe, keeping everything else about it.
export function switchVariant<Meal extends { recipeId: number | null; placeholderName?: string | null }>(meal: Meal, recipeId: number): Meal {
  return { ...meal, recipeId, placeholderName: undefined };
}
