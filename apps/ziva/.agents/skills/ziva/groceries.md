# Grocery lists

A grocery list holds copied values: changing it changes no plan or recipe. Its items with the same name and unit are one item, so an item's ID can change after an add or an edit. Read the list with `groceries get` before you change items.

## Make a list

1. Look at `groceries list`, and ask whether to use a list there when the user may mean one.
2. Make it with `groceries create`, with `--plan` for a plan's groceries. Adding the same plan or items twice doubles their amounts.

## Add items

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
