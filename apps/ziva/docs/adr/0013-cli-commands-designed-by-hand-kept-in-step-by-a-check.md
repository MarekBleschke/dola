# CLI commands are designed by hand and kept in step by a check

`ziva-cli` lets an agent do everything in Ziva. Its commands are designed around tasks and written by hand, not generated from the API, and no command calls an arbitrary endpoint. Nothing would then notice an API feature without a command, so a check compares the committed OpenAPI document with the CLI's command table. It fails for every operation, parameter and request field that no command supports, unless it is listed as an exception with a reason.

## Considered Options

- **Generate the commands from the OpenAPI document**: never falls behind, but gives one command per endpoint. An agent would have to combine them itself, such as reading a recipe and sending every field back to change one. Confirmations, short rows and helpful errors would still be written by hand.
- **A command that calls any endpoint**: covers everything at once, but gets around the confirmation for deletes and makes the agent learn the API instead of the CLI.
- **By hand without a check**: how it was. The CLI covered 5 of 85 operations, and nothing said so.

## Consequences

- A Ziva feature includes its command and the update of the `ziva` skill, or an exception with a reason. The check runs on pull requests too, so this is decided before merging.
- Each command declares the operations and fields it uses. The check trusts that list, and the command's integration tests show that it is true.
- Permanent exceptions are for what an agent has no use for. Either it only serves a device's offline changes ([ADR 0006](0006-every-phone-grocery-change-wins.md)), or other commands already do the same, and the reason names them. An exception that is outdated fails the check as well, so the list stays honest.
- The check understands the kinds of schema that Ziva's inputs use. One it can't read, such as a choice between schemas, fails until the check learns it.
