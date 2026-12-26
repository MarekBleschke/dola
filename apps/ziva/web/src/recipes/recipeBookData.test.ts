import { expect, test } from "vitest";
import { bookContents, isInBook } from "./recipeBookData";
import { libraryRows } from "./variantGroupData";

const lasagna = { id: 1, name: "Lasagna" };
const curry = { id: 2, name: "Curry" };
const recipe = (id: number, name: string, variantGroup: { id: number; name: string } | null = null, tags: string[] = []) => ({ id, name, tags, macros: null, variantGroup });
const classic = recipe(10, "Classic lasagna", lasagna);
const protein = recipe(11, "High-protein lasagna", lasagna);
const dal = recipe(12, "Dal");
const soup = recipe(13, "Soup");

test("a book lists its own recipes only, each filed variant as a regular row outside its group", () => {
  const contents = bookContents({ recipeIds: [11, 13], variantGroupIds: [] }, [classic, protein, dal, soup], [lasagna]);

  expect(libraryRows(contents, "", undefined)).toEqual([
    { kind: "recipe", recipe: protein },
    { kind: "recipe", recipe: soup },
  ]);
});

test("a filed recipe the library no longer has is left out", () => {
  expect(libraryRows(bookContents({ recipeIds: [12, 404], variantGroupIds: [] }, [dal], []), "", undefined)).toEqual([{ kind: "recipe", recipe: dal }]);
});

const green = recipe(14, "Green curry", curry, ["vegan"]);
const library = [classic, protein, dal, soup, green];
const groupRow = (group: { id: number; name: string }, ...variants: (typeof dal)[]) => ({ kind: "group", group, variants, macros: undefined });

test("a variant filed both ways shows once, inside its group", () => {
  const contents = bookContents({ recipeIds: [11, 12], variantGroupIds: [1] }, library, [curry, lasagna]);

  expect(libraryRows(contents, "", undefined)).toEqual([
    { kind: "recipe", recipe: dal },
    groupRow(lasagna, classic, protein),
  ]);
});

test("without its group, a variant filed on its own is a regular row again", () => {
  expect(libraryRows(bookContents({ recipeIds: [11], variantGroupIds: [] }, library, [curry, lasagna]), "", undefined))
    .toEqual([{ kind: "recipe", recipe: protein }]);
  // The same when it leaves the filed group for one that isn't filed.
  const moved = { ...protein, variantGroup: curry };
  expect(libraryRows(bookContents({ recipeIds: [11], variantGroupIds: [1] }, [classic, moved, green], [curry, lasagna]), "", undefined))
    .toEqual([{ kind: "recipe", recipe: moved }, groupRow(lasagna, classic)]);
});

test("a filed group with no variants keeps its row, and groups that aren't filed have none", () => {
  const contents = bookContents({ recipeIds: [], variantGroupIds: [1] }, [dal, green], [curry, lasagna]);

  expect(libraryRows(contents, "", undefined)).toEqual([groupRow(lasagna)]);
});

test("a search and a tag cover the variants of filed groups, and no others", () => {
  const contents = bookContents({ recipeIds: [12], variantGroupIds: [2] }, library, [curry, lasagna]);

  expect(libraryRows(contents, "green", undefined)).toEqual([groupRow(curry, green)]);
  expect(libraryRows(contents, "", "vegan")).toEqual([groupRow(curry, green)]);
  expect(libraryRows(contents, "classic", undefined)).toEqual([]);
});

test("a recipe is in a book on its own or through the group it has now", () => {
  const book = { recipeIds: [12], variantGroupIds: [1] };

  expect([classic, dal, soup, green].map((candidate) => isInBook(book, candidate))).toEqual([true, true, false, false]);
  expect(isInBook(book, { ...classic, variantGroup: null })).toBe(false);
});
