const collator = new Intl.Collator(undefined, { sensitivity: "accent" });

// Every tag in use, once each, in the order they show as chips.
export function allTags(recipes: { tags: string[] }[]) {
  return [...new Set(recipes.flatMap(({ tags }) => tags))].sort(collator.compare);
}

const carriesTag = (tags: string[], tag: string | undefined) => tag === undefined || tags.includes(tag);

// Letters a search folds to a plain one that Unicode doesn't decompose.
const unmarked: Record<string, string> = { ł: "l", ø: "o", đ: "d" };

// The words a name search compares: runs of letters and digits, lowered and
// without diacritics, ł included, as the server's search splits them.
export function searchWords(text: string): string[] {
  const folded = text
    .toLocaleLowerCase()
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/[łøđ]/g, (letter) => unmarked[letter] ?? letter);
  return folded.match(/[\p{L}\p{N}]+/gu) ?? [];
}

// Whether every word of search starts a word of name, in any order, ignoring
// case and diacritics, so "plat ows" finds "Płatki owsiane": the rule the
// server's food and recipe searches use. A blank search matches.
export function nameMatches(name: string, search: string) {
  const words = searchWords(name);
  return searchWords(search).every((wanted) => words.some((word) => word.startsWith(wanted)));
}

export type RecipeMatch<Recipe> = { recipe: Recipe; ownName: boolean };

// The recipes whose own name or variant group's name matches search by
// nameMatches, and that carry tag if there is one, in the order given. Each
// says whether its own name matched: a blank search matches no recipe by its
// name.
export function matchRecipes<Recipe extends { name: string; tags: string[]; variantGroup?: { name: string } | null }>(
  recipes: Recipe[],
  search: string,
  tag: string | undefined,
): RecipeMatch<Recipe>[] {
  const blank = searchWords(search).length === 0;
  return recipes.flatMap((recipe) => {
    if (!carriesTag(recipe.tags, tag)) return [];
    const ownName = nameMatches(recipe.name, search);
    if (!ownName && !(recipe.variantGroup && nameMatches(recipe.variantGroup.name, search))) return [];
    return [{ recipe, ownName: ownName && !blank }];
  });
}
