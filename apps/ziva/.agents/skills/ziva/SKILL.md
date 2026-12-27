---
name: ziva
description: Find, read, create, duplicate, edit and delete recipes, read ingredient lines, prepare, read, edit, duplicate and delete plans, change one plan day or meal, and set the current one, manage and search foods, keep recipe books, variant groups, meal types and grocery lists, record and review what was eaten and set daily goals in the user's Ziva through ziva-cli.
---

# Ziva

Work with Ziva through `ziva-cli`. `ziva-cli --help` lists every command and error code. Run `ziva-cli <noun> <verb> --help` before you use a command for the first time: it has the exact syntax, examples and input fields, and never contacts the server.

Read the file for the area you work in:

- [Recipes](recipes.md): find, read, create, duplicate, edit or delete a recipe, or read pasted ingredients. Import skills save through it too.
- [Plans](plans.md): prepare a plan, change one day or meal of it, read its macros, groceries, prep guide or warnings, and choose the current one.
- [Foods](foods.md): look up a food or Catalog product by name or barcode, and create, edit or delete foods.
- [Recipe books and variant groups](library.md): keep the recipe library in order.
- [Meal types](meal-types.md): the slots of a day that plans and intake use.
- [Intake](intake.md): record, copy and correct what was eaten, and review a period against the goals.
- [Daily goals](goals.md): read or set the goals and tolerances.
- [Grocery lists](groceries.md): make a shopping list, add a plan, a recipe or items, and change, check, move or remove its items.

## Rules for every command

- **Name records by ID.** Find the ID with a list or search command. When more than one record could be the one the user means, ask, giving names and IDs.
- **A clear request authorizes the save.** Ask first when the record, the change or a needed value is unclear.
- **In an edit, leave out what you don't change.** Don't send `null` for "no value": an edit refuses it, except for the fields that its `--help` says `null` clears. Empty a list with `[]` and a recipe's description with `""`.
- **Always ask the owner before deleting.** (Removing one grocery item, one intake entry, one plan meal, a plan day without meals or the goal of one date needs no confirmation when the user asked for it.) Run the delete command with `--dry-run`, tell them the record's name and ID and what `effects` says it affects, and add `--yes` only once they agree. A request to delete doesn't skip this: they may not know the effects.
- **Verify each save.** Read the record again by its ID, compare it with what you sent, and report its name, ID and the verified result in the requesting chat.
- **Verify each delete.** Reading the record again must answer `not_found`.

## When a command fails

The error is JSON on standard error, with a `code`, a `message` and a suggested `fix`. Exit code 2 means that the command line or its input was wrong and nothing was changed. Exit code 1 means that the command failed. Follow `fix`, and for these codes also:

- `confirmation_required`: nothing was deleted. `details` holds the record and the effects: ask the owner with them.
- `validation_failed`: `errors` names each refused field. An ID there, such as `recipeId`, may be one that Ziva doesn't have. Correct what follows from the request, and ask about the rest.
- `name_taken`: another record of that kind has the name. Find it with the noun's list command and ask whether it is the one meant.
- `revision_conflict`: someone changed the record after you read it. Read it again, tell the user what changed and how the edit would apply now, and save only once they agree.
- `outcome_unknown`: the change may have been saved.
  - With a `requestKey` in `details`, run the same command with the same input and `--request-key`. This never saves twice: it returns the record, whether it was saved the first time or now. Keep the key and input until you get an answer, also through `server_unreachable`, which then only says that this try changed nothing. The key works for 30 days. When the command named the plan as `current`, give the `planId` from `details` in its place.
  - Without a `requestKey`, look the record up before anything else, and repeat the command only once you know that it wasn't saved.
- `no_current_plan`: `current` was given, but no plan is. Ask which plan the user means, and give its ID.
- `key_reused`: the input or the command differs from the one the key was made for. Use the original input. For a new change, leave `--request-key` out.
- `result_deleted`: the change was saved, and the record has been deleted since. Tell the user, and create it again only if they ask.
- `server_unreachable`: nothing was changed. Report the address in `details` and ask the owner to check Ziva, or the CLI's setup in the repository's `apps/ziva/docs/agent-cli.md`.

`ziva-cli version` shows the versions of the CLI and the server. When they differ and a command misbehaves, tell the owner that the CLI may need reinstalling.
