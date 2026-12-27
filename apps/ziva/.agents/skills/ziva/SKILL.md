---
name: ziva
description: Find, read, create and edit recipes, and search foods, in the user's Ziva library through ziva-cli.
---

# Ziva

Work with Ziva through `ziva-cli`. `ziva-cli --help` lists every command and error code. Run `ziva-cli <noun> <verb> --help` before you use a command for the first time: it has the exact syntax, examples and input fields, and never contacts the server.

Read the file for the area you work in:

- [Recipes](recipes.md): find, read, create or edit a recipe. Import skills save through it too.
- [Foods](foods.md): look up an ingredient in the food library or the Catalog.

## Rules for every command

- **Name records by ID.** Find the ID with a list or search command. When more than one record could be the one the user means, ask, giving names and IDs.
- **A clear request authorizes the save.** Ask first when the record, the change or a needed value is unclear.
- **Verify each save.** Read the record again by its ID, compare it with what you sent, and report its name, ID and the verified result in the requesting chat.

## When a command fails

The error is JSON on standard error, with a `code`, a `message` and a suggested `fix`. Exit code 2 means that the command line or its input was wrong and nothing was sent. Exit code 1 means that the command failed. Follow `fix`, and for these codes also:

- `validation_failed`: `errors` names each refused field. Correct what follows from the request, and ask about the rest.
- `revision_conflict`: someone changed the record after you read it. Read it again, tell the user what changed and how the edit would apply now, and save only once they agree.
- `outcome_unknown`: the change may have been saved. Look the record up before anything else, and repeat the command only once you know that it wasn't.
- `server_unreachable`: nothing was changed. Report the address in `details` and ask the owner to check Ziva, or the CLI's setup in the repository's `apps/ziva/docs/agent-cli.md`.

`ziva-cli version` shows the versions of the CLI and the server. When they differ and a command misbehaves, tell the owner that the CLI may need reinstalling.
