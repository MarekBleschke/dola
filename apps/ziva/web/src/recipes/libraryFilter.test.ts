import { expect, test } from "vitest";
import { allTags, matchRecipes } from "./libraryFilter";

const soup = { name: "Lentil Soup", tags: ["soup", "vegan"] };
const cake = { name: "Sernik", tags: ["słodkie"] };

test("every tag appears once, in locale order", () => {
  const tagged = [{ tags: ["zupa", "śniadanie"] }, { tags: ["Obiad", "śniadanie"] }, { tags: ["tanie"] }, { tags: [] }];

  expect(allTags(tagged)).toEqual(["Obiad", "śniadanie", "tanie", "zupa"]);
});

const owsianka = { id: 1, name: "Owsianka" };
const banana = { name: "Śniadanie z bananem", tags: ["słodkie"], variantGroup: owsianka };
const apple = { name: "Śniadanie z jabłkiem", tags: [], variantGroup: owsianka };
const dal = { name: "Dal", tags: [], variantGroup: null };

test("a search matches a recipe by its group's name, telling that its own name didn't match", () => {
  expect(matchRecipes([banana, apple, dal], "owsianka", undefined)).toEqual([
    { recipe: banana, ownName: false },
    { recipe: apple, ownName: false },
  ]);
});

test("a search matching a recipe's own name says so", () => {
  expect(matchRecipes([banana, apple, dal], "BANAN", undefined)).toEqual([{ recipe: banana, ownName: true }]);
});

test("a blank search matches every recipe, none by its own name", () => {
  expect(matchRecipes([banana, dal], "  ", undefined)).toEqual([
    { recipe: banana, ownName: false },
    { recipe: dal, ownName: false },
  ]);
});

test("a group-name match still needs the recipe to carry the tag", () => {
  expect(matchRecipes([banana, apple, dal], "owsianka", "słodkie")).toEqual([{ recipe: banana, ownName: false }]);
});

test("recipes without a group are matched by their own name", () => {
  expect(matchRecipes([soup, cake], "soup", undefined)).toEqual([{ recipe: soup, ownName: true }]);
});

// The rule the server's recipe search uses: every word of the search starts a
// word of the name, in any order, ignoring case and diacritics.
test.each([
  ["sniad jabl", [apple]],
  ["jabłkiem śniadanie", [apple]],
  ["ŚNIADANIE Z", [banana, apple]],
  ["anem", []],
  ["owsi", [banana, apple]],
  ["dal zupa", []],
])("search %j matches names by word prefix", (search, expected) => {
  expect(matchRecipes([banana, apple, dal], search, undefined).map(({ recipe }) => recipe)).toEqual(expected);
});

test("ł and ó fold to l and o", () => {
  const platki = { name: "Płatki owsiane z jogurtem", tags: [], variantGroup: { name: "Śniadania w słoiku" } };
  expect(matchRecipes([platki], "plat ows", undefined)).toEqual([{ recipe: platki, ownName: true }]);
  expect(matchRecipes([platki], "sloik", undefined)).toEqual([{ recipe: platki, ownName: false }]);
});
