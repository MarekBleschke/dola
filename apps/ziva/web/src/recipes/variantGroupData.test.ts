import { expect, test } from "vitest";
import { byKcal, groupRecipes, libraryContents, libraryRows, macroParts, macroRanges, matchedRows, pickerRows, siblingVariants, switchVariant, variantCountLabel } from "./variantGroupData";

const owsianka = { id: 1, name: "Owsianka" };
const huel = { id: 2, name: "Huel" };

function recipe(id: number, name: string, calories: number | null, variantGroup: { id: number; name: string } | null = null) {
  return { id, name, macros: calories === null ? null : { calories, protein: 10, carbs: 0, fat: 0 }, variantGroup };
}

const banana = recipe(10, "Owsianka z bananem", 450, owsianka);
const apple = recipe(11, "Owsianka z jabłkiem", 380, owsianka);
const nuts = recipe(12, "Owsianka z orzechami", null, owsianka);
const dal = recipe(13, "Dal", 520);
const toast = recipe(14, "Tost", 300);

test("variants run from the fewest kcal per serving to the most, unknown kcal last", () => {
  expect(byKcal([nuts, banana, apple]).map(({ name }) => name)).toEqual(["Owsianka z jabłkiem", "Owsianka z bananem", "Owsianka z orzechami"]);
});

test("variants with the same kcal keep their order", () => {
  const first = recipe(1, "B", 300);
  const second = recipe(2, "A", 300);

  expect(byKcal([first, second])).toEqual([first, second]);
});

// The ranges of variants whose protein is 10 g and fat and carbs none.
function ranges(min: number, max: number) {
  return { calories: { min, max }, protein: { min: 10, max: 10 }, fat: { min: 0, max: 0 }, carbs: { min: 0, max: 0 } };
}

test.each([
  [[banana, apple, nuts], ranges(380, 450)],
  [[banana], ranges(450, 450)],
  [[nuts], undefined],
  [[], undefined],
])("the macro ranges of %#", (variants, expected) => {
  expect(macroRanges(variants)).toEqual(expected);
});

test.each([
  [{ calories: { min: 380.4, max: 450.6 }, protein: { min: 18.46, max: 22 }, fat: { min: 5, max: 5.04 }, carbs: { min: 0, max: 60 } }, "380–451 kcal · P 18.5–22 · F 5 · C 0–60"],
  [ranges(450, 450), "450 kcal · P 10 · F 0 · C 0"],
  [undefined, "macros unknown"],
])("the macro ranges %j read %j", (value, expected) => {
  expect(macroParts(value).join(" · ")).toBe(expected);
});

test.each([
  [0, "no variants"],
  [1, "1 variant"],
  [2, "2 variants"],
])("%i variants read as %j", (count, expected) => {
  expect(variantCountLabel(count)).toBe(expected);
});

test("each group is one row among the recipes outside any group, all by name", () => {
  const rows = groupRecipes([dal, banana, apple, nuts, toast], [huel, owsianka], { emptyGroups: true });

  expect(rows.map((row) => (row.kind === "group" ? `group ${row.group.name}` : row.recipe.name))).toEqual([
    "Dal",
    "group Huel",
    "group Owsianka",
    "Tost",
  ]);
});

test("a group row holds its variants by kcal and their kcal range", () => {
  const [row] = groupRecipes([banana, nuts, apple], [owsianka]);

  expect(row).toEqual({ kind: "group", group: owsianka, variants: [apple, banana, nuts], macros: ranges(380, 450) });
});

test("empty groups show only when asked for", () => {
  expect(groupRecipes([dal], [huel])).toEqual([{ kind: "recipe", recipe: dal }]);
  expect(groupRecipes([dal], [huel], { emptyGroups: true })).toEqual([
    { kind: "recipe", recipe: dal },
    { kind: "group", group: huel, variants: [], macros: undefined },
  ]);
});

test("a recipe's group shows even when the list of groups doesn't have it yet", () => {
  expect(groupRecipes([banana], [])).toEqual([{ kind: "group", group: owsianka, variants: [banana], macros: ranges(450, 450) }]);
});

test("names sort in the locale's order, ignoring case", () => {
  const zupa = recipe(20, "zupa", 100);
  const sniadanie = { id: 3, name: "Śniadanie" };
  const rows = groupRecipes([zupa, recipe(21, "Tosty", 200, sniadanie)], [sniadanie]);

  expect(rows.map((row) => (row.kind === "group" ? row.group.name : row.recipe.name))).toEqual(["Śniadanie", "zupa"]);
});

function tagged<Recipe>(recipe: Recipe) {
  return { ...recipe, tags: [] as string[] };
}

const pBanana = tagged(banana);
const pApple = tagged(apple);
const pNuts = tagged(nuts);
const pDal = tagged(dal);
const pToast = tagged(toast);
const pickable = [pBanana, pApple, pNuts, pDal, pToast];

test("with no search a picker shows groups collapsed among recipes, nothing highlighted", () => {
  expect(pickerRows(libraryContents(pickable, []), "")).toEqual([
    { kind: "recipe", recipe: pDal },
    { kind: "group", group: owsianka, variants: [pApple, pBanana, pNuts], macros: ranges(380, 450), open: false, highlighted: [], pickDirectly: false },
    { kind: "recipe", recipe: pToast },
  ]);
});

test("a search matching a variant's own name opens its group with that variant highlighted", () => {
  expect(pickerRows(libraryContents(pickable, []), "banan")).toEqual([
    { kind: "group", group: owsianka, variants: [pBanana], macros: ranges(450, 450), open: true, highlighted: [pBanana], pickDirectly: false },
  ]);
});

test("a search matching only a group's name leaves it collapsed with all its variants", () => {
  const shakes = { id: 6, name: "Huel" };
  const plain = tagged(recipe(32, "Plain shake", 400, shakes));
  const protein = tagged(recipe(33, "Protein shake", 500, shakes));

  expect(pickerRows(libraryContents([protein, plain], []), "hue")).toEqual([
    { kind: "group", group: shakes, variants: [plain, protein], macros: ranges(400, 500), open: false, highlighted: [], pickDirectly: false },
  ]);
});

test("a search matching the group's name and some variants' own names opens it on those variants", () => {
  const porridge = { id: 5, name: "Porridge" };
  const plain = tagged(recipe(30, "Porridge plain", 300, porridge));
  const shake = tagged(recipe(31, "Huel shake", 400, porridge));

  expect(pickerRows(libraryContents([plain, shake], []), "porridge")).toEqual([
    { kind: "group", group: porridge, variants: [plain, shake], macros: ranges(300, 400), open: true, highlighted: [plain], pickDirectly: false },
  ]);
});

test("a picker hides groups with no matching recipes", () => {
  expect(pickerRows(libraryContents(pickable, []), "dal")).toEqual([{ kind: "recipe", recipe: pDal }]);
});

test("a picker's tag narrows variants too", () => {
  const sweet = { ...pBanana, tags: ["słodkie"] };

  expect(pickerRows(libraryContents([sweet, pApple, pDal], []), "", "słodkie")).toEqual([
    { kind: "group", group: owsianka, variants: [sweet], macros: ranges(450, 450), open: false, highlighted: [], pickDirectly: true },
  ]);
});

test("a group showing one variant picks it on tap, unless the search opened it on that variant", () => {
  const shakes = { id: 7, name: "Shake" };
  const only = tagged(recipe(34, "Huel", 400, shakes));

  expect(pickerRows(libraryContents([only], []), "")).toMatchObject([{ kind: "group", open: false, pickDirectly: true }]);
  expect(pickerRows(libraryContents([only], []), "shake")).toMatchObject([{ kind: "group", open: false, pickDirectly: true }]);
  expect(pickerRows(libraryContents([only], []), "huel")).toMatchObject([{ kind: "group", open: true, highlighted: [only], pickDirectly: false }]);
});

test("recipes a server search matched group the same way, opening a group on the variants matched by their own name", () => {
  expect(matchedRows([
    { recipe: banana, ownName: true },
    { recipe: dal, ownName: true },
    { recipe: apple, ownName: false },
    { recipe: recipe(40, "Huel shake", 400, huel), ownName: false },
  ])).toEqual([
    { kind: "recipe", recipe: dal },
    { kind: "group", group: huel, variants: [recipe(40, "Huel shake", 400, huel)], macros: ranges(400, 400), open: false, highlighted: [], pickDirectly: true },
    { kind: "group", group: owsianka, variants: [apple, banana], macros: ranges(380, 450), open: true, highlighted: [banana], pickDirectly: false },
  ]);
});

test("a recipe's sibling variants are the other recipes of its group, by kcal", () => {
  const library = [banana, dal, nuts, apple, toast];

  expect(siblingVariants(library, banana.id).map(({ name }) => name)).toEqual(["Owsianka z jabłkiem", "Owsianka z orzechami"]);
});

test.each([
  ["a recipe outside any group", dal.id],
  ["a recipe alone in its group", 99],
  ["a recipe the library lacks", 12345],
])("%s has no sibling variants", (_, id) => {
  const alone = recipe(99, "Solo", 100, huel);

  expect(siblingVariants([banana, apple, dal, alone], id)).toEqual([]);
});

test("a meal switched to a variant keeps its meal type and servings", () => {
  const meal = { key: 1, mealTypeId: 3, recipeId: banana.id, servings: 1.5 };

  expect(switchVariant(meal, apple.id)).toEqual({ key: 1, mealTypeId: 3, recipeId: apple.id, servings: 1.5 });
});

const rowNames = (rows: ReturnType<typeof libraryRows>) =>
  rows.map((row) => (row.kind === "group" ? `group ${row.group.name}: ${row.variants.map(({ name }) => name).join(", ")}` : row.recipe.name));

test("the library shows every recipe and group, empty ones too, until a search or tag narrows it", () => {
  expect(rowNames(libraryRows(libraryContents([pBanana, pDal], [owsianka, huel]), " ", undefined))).toEqual(["Dal", "group Huel: ", "group Owsianka: Owsianka z bananem"]);
});

test("a library search matching a group's name shows all its variants", () => {
  const breakfast = { id: 5, name: "Śniadanie" };
  const eggs = tagged(recipe(30, "Jajecznica", 400, breakfast));
  const porridge = tagged(recipe(31, "Owsianka", 350, breakfast));

  expect(rowNames(libraryRows(libraryContents([eggs, porridge, pDal], [breakfast]), "sniad", undefined))).toEqual(["group Śniadanie: Owsianka, Jajecznica"]);
});

test("a library search shows an empty group whose name matches and hides other empty groups", () => {
  const shakes = { id: 6, name: "Koktajle" };

  expect(rowNames(libraryRows(libraryContents([pDal], [huel, shakes]), "kokt", undefined))).toEqual(["group Koktajle: "]);
});

test("a library search matches recipes by word prefix, ignoring diacritics", () => {
  expect(rowNames(libraryRows(libraryContents(pickable, [owsianka, huel]), "jablk", undefined))).toEqual(["group Owsianka: Owsianka z jabłkiem"]);
});

test("a tag hides empty groups", () => {
  expect(rowNames(libraryRows(libraryContents([pDal], [huel]), "huel", "słodkie"))).toEqual([]);
});

test("the library's groups-only filter hides recipes outside any group", () => {
  expect(rowNames(libraryRows(libraryContents([pBanana, pDal], [owsianka, huel]), "", undefined, true))).toEqual(["group Huel: ", "group Owsianka: Owsianka z bananem"]);
});

test("a recipe shown on its own is a regular row by name, even when it is in a variant group", () => {
  const contents = { groups: [huel], grouped: [pDal], individual: [pApple, pToast] };

  expect(rowNames(libraryRows(contents, "", undefined))).toEqual(["Dal", "group Huel: ", "Owsianka z jabłkiem", "Tost"]);
});

test("a search and a tag narrow recipes shown on their own", () => {
  const sweet = { ...pBanana, tags: ["słodkie"] };
  const contents = { groups: [], grouped: [], individual: [sweet, pApple, pDal] };

  expect(rowNames(libraryRows(contents, "jablk", undefined))).toEqual(["Owsianka z jabłkiem"]);
  expect(rowNames(libraryRows(contents, "", "słodkie"))).toEqual(["Owsianka z bananem"]);
  expect(rowNames(libraryRows(contents, "tost", undefined))).toEqual([]);
});

test("a picker shows individual recipes as rows of their own, a variant too", () => {
  expect(pickerRows({ grouped: [pApple], individual: [pBanana, pDal] }, "")).toMatchObject([
    { kind: "recipe", recipe: pDal },
    { kind: "group", group: owsianka, variants: [pApple] },
    { kind: "recipe", recipe: pBanana },
  ]);
  expect(pickerRows({ grouped: [pApple], individual: [pBanana, pDal] }, "banan")).toEqual([{ kind: "recipe", recipe: pBanana }]);
});
