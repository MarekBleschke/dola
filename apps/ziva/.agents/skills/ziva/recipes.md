# Recipes

## Find a recipe

Use `recipes list` with a few words of the name as the query. It searches as the app does: each word must start a word of the recipe's name, or each a word of its variant group's name, in any order, ignoring case and diacritics: `plat ows` finds `Płatki owsiane`. The result has every match, also recipes with the same name, as short rows. Without a match, try another part of the name or ask.

Then read the recipe with `recipes get`. Its `revision` identifies the version you read, and an edit needs it.

## Create a recipe

1. **Prepare the draft**, or take the one an import skill prepared. Ingredient amounts cover the whole recipe, and rows keep their order. A row without a link or `uncounted` gets the food its name was last linked to, so set `"uncounted": true` on each row that should stay unlinked. `macroOverride` is for nutrition given by a source or the user: all four values, for one serving. [The examples](create-examples.md) show complete drafts.
2. **Look for the same name** with `recipes list`, and keep the IDs it returns. If a recipe has the same name, ignoring case and surrounding spaces, ask whether to edit it or make another one, unless the user already asked for a separate recipe.
3. **Save once** with `recipes create`.
4. **Verify**: read the returned ID with `recipes get` and [compare it with the draft](#compare-a-saved-recipe-with-its-draft). Report any difference.

After `outcome_unknown`, repeat the command with the same draft and the `requestKey` it gave. Don't create the recipe without the key.

## Duplicate a recipe as a variant

Use `recipes duplicate` to try another version of a dish. The copy gets the name you give, joins the same variant group and keeps everything else, so edit it afterwards with its own `revision`. The recipe must be in a variant group: without one the command fails with `conflict`, so ask which group it belongs to.

## Edit a recipe

1. Read the recipe and keep its `revision`.
2. Send only the fields to change with `recipes edit`. The others stay as they are. A given field replaces its whole value, so send all ingredient rows or tags, not only the new ones. A row keeps its food link only if you send `foodId`, from `food.id` of the row you read. Send `"uncounted": true` for a row without a food.
3. Read the recipe again and compare the changed fields.

## Compare a saved recipe with its draft

Compare the serving count, ingredient amounts and order, food links, macro override and description. These differences are normal:

- Ziva trims the recipe name and the ingredient names and units. The description keeps its whitespace.
- Ziva trims tags, drops empty ones and keeps the first of those that differ only in case.
- A draft's `variantGroupId` comes back as `variantGroup.id`, and `null` as `variantGroup: null`.
- A draft's `foodId` comes back as `food.id`, and an unlinked row has `food: null`.

## Read ingredients from text

When the user pastes ingredients, let Ziva read them instead of splitting them yourself: `recipes parse-ingredient` for one line, `recipes parse-ingredient-list` for a list. Neither saves anything. Ziva expects the unit against its amount, such as `200ml milk`. Check every `warnings` entry, correct the row or ask, then use the rows as the draft's `ingredients`. They have no food link yet.

## Delete a recipe

1. Find the recipe's ID, and ask if more than one could be meant.
2. Run `recipes delete` with `--dry-run`. `effects` names the plans that use the recipe, and `placeholderMeals` counts the meals that would become placeholders, which keep the recipe's name but no macros or groceries.
3. Tell the owner and ask. Once they agree, run it with `--yes`.
4. Verify: `recipes get` answers `not_found`.
