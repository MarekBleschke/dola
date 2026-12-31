# Grocery lists

A grocery list holds copied values: changing it changes no plan or recipe. Its items with the same name and unit are one item, so an item's ID can change after an add or an edit. Read the list with `groceries get` before you change items.

## Make a list

1. Look at `groceries list`, and ask whether to use a list there when the user may mean one.
2. Make it with `groceries create`, with `--plan` and the plan's ID for a plan's groceries.

## Add a plan or a recipe

Ziva works out the items, so never copy ingredients over as text. Find a plan's ID with `plans list`. When more than one plan looks like the one the user means, ask which, giving names and IDs: don't pick one yourself, as the list would then buy for the wrong meals.

1. Read the list, and look at the `shares` of its items: they name the recipes and plans added before. Adding one again adds its amounts again, so if it is there already, ask whether that is meant.
2. Run `groceries add-plan` with the plan's ID, or `groceries add-recipe` with the servings to buy for. Ask for the servings when they aren't clear.
3. Verify in the returned list. An item that was checked and is needed again is back among those to buy, with the total amount: tell the user, as they may have some already.

The items are copies. When the plan or recipe changes later, the list doesn't.

## Add items as text

1. Run `groceries preview-items` with the text, one item per line. Fix a line whose name, amount or unit was read wrong, or that has a warning, or ask.
2. Send the same input to `groceries add-items`.
3. Verify in the returned list.

## Keep a list tidy

- `groceries edit-item` changes only what you name.
- `groceries check` and `groceries uncheck` mark items. The user may be shopping with the list, so check or uncheck only what they ask for.
- `groceries move-items` sets their order in the app's Custom order.
- `groceries remove-item` needs no confirmation. Keep its `undoToken` for `groceries undo-removal`, which works for 10 minutes and until Ziva restarts. After that, add the item again if the user wants it back.
- `groceries delete` removes the whole list: ask first, as for any delete.

## After a lost answer

- `outcome_unknown` with a `requestKey`: repeat the same command with `--request-key`, as for other changes. Ziva doesn't compare the input of a repeat here, so never use a key for anything but its own command. Repeat soon: a repeated `groceries create` makes the list again if it was deleted in between.
- `groceries check` and `uncheck` take no key. Read the list, and run the command again if the items aren't as asked.
