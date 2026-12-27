# Foods

The food library holds the owner's own foods, with macros per 100 g or 100 ml. The Catalog is a read-only reference of products. Recipes count their macros from the foods their ingredients link to.

## Find a food

- `foods search` looks through the owner's foods and the Catalog by name. Use it to link an ingredient.
- `foods find-barcode` does the same for a barcode, which finds the exact product.
- `foods list` shows only the owner's foods, with their macros. Use it to manage the library, and `foods get` for a food's barcode, portions and revision.

Each search result has a `source`:

- `food`: one of the owner's foods. Its ID is `food.id`, which an ingredient takes as `foodId`.
- `catalog`: a read-only Catalog product. Its key is `product.key`, which an ingredient takes as `catalogKey`. It becomes one of the owner's foods once a recipe or intake entry uses it.
- `none`: only for a barcode that neither has.

When a search finds nothing, check `catalogInstalled`. `false` means that only the owner's foods were searched.

## Create a food

1. **Search first.** Use a food or Catalog product that exists instead of making another one. A Catalog product needs no food of its own: name it by its `catalogKey`.
2. **Take the macros from a source**: the package, the Catalog or the user. All four are required, per 100 g or 100 ml. Work them out when the package only gives them per serving, and ask instead of guessing a missing one.
3. **Add portions** for units that recipes use, such as a cup of 90 g. Without one, an ingredient in that unit doesn't count.
4. Save once with `foods create`, then compare `foods get` with what you sent. Ziva trims names and returns a barcode with 14 digits.

`validation_failed` at `barcode` can mean that another food has it. The message names that food: use or edit it instead.

## Edit a food

1. Read the food and keep its `revision`.
2. Send only the fields to change with `foods edit`. `macros` and `portions` are replaced whole, so send all four macros, or every portion.
3. Read the food again and compare the changed fields.

An edit changes the computed macros of every recipe that uses the food. Intake entries already recorded keep their values.

## Delete a food

1. Run `foods delete` with `--dry-run`. `recipesUsingFood` counts the recipes with an ingredient linked to the food. Those ingredients keep their names but lose the link and stop counting, so the recipes' computed macros change.
2. Tell the owner and ask. Once they agree, run it with `--yes`.
3. Verify: `foods get` answers `not_found`.
