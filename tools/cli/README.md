# ziva-cli

The command line that lets an agent work with Ziva through its HTTP API. It never imports app code or opens a database. [The setup guide](../../apps/ziva/docs/agent-cli.md) covers installing it, and `ziva-cli --help` its use.

```
cmd/ziva-cli/          the program
internal/cli/          the command table and what every command shares
internal/apisync/      the check that the CLI is in step with Ziva's API
internal/zivaapi/      the HTTP client
internal/testsupport/  runs the built CLI and throwaway Ziva servers in tests
integration/           tests of the built CLI against a real Ziva
```

## Add a command

Load the `designing-cli-apps` skill first. Then:

1. **Add an entry to the table.** Each noun has its file in `internal/cli/`, such as [`foods.go`](internal/cli/foods.go), with a list of `Command`s. A new noun also needs a line in `nouns` and its list in `init`, both in [`cli.go`](internal/cli/cli.go). The entry gives you dispatch, parsing, help and usage errors. [`command.go`](internal/cli/command.go) explains its fields.
2. **Name what it uses.** Declare each API operation once as an `Operation`, with the ID, method and path from [the OpenAPI document](../../apps/ziva/web/src/api/openapi.json). List it in the command's `Uses` with every path and query parameter and body field the command can send, nested ones as `ingredients.amount`. `call.Send` refuses an operation or parameter that isn't listed, and [the sync check](#stay-in-step-with-the-api) refuses a field that the API doesn't have.
3. **Write `Run`.** It gets checked values from `call.Text`, `call.Number`, `call.Numbers` (a list, of kind `PositiveList`), `call.Decimal` and `call.Has` (a date, of kind `Date`, is text), the ID of a plan from `call.Plan`, and a JSON object from `call.ReadObject`. It returns the result to print. A list returns short rows, and leaves the rest of a record to `get`. Refuse options that don't go together with `call.wrongOptions`. Return errors from `call.Send` as they are: they already have a code and a fix. Two variants of it: `call.Read` for a request that saves nothing although it isn't a GET, such as a preview, so that a lost answer isn't reported as `outcome_unknown`; and `call.ReadList` for an operation that wraps its list in an object, as every list is printed as an array.
4. **Add an error code only when an agent would act differently on it.** Use `isStatus` to recognise Ziva's answer, return an `*Error`, and add the code to `errorCodes` in [`errors.go`](internal/cli/errors.go), which the help lists. Codes are part of the interface. An unknown ID is `not_found` when Ziva answers 404. In a change's body, Ziva may refuse it as `validation_failed` instead, with its field in `errors`. A name that is in use needs nothing: Ziva's 409 at `name` is already `name_taken`.
5. **Test it** in `integration/<noun>_test.go`, with its normal case and its most likely failure:

   ```go
   ziva := testsupport.StartZiva(t)
   recipe := testsupport.Run(t, ziva.BaseURL, "recipes", "get", "1").Object(t)
   problem := testsupport.Run(t, ziva.BaseURL, "recipes", "get", "999").Fails(t, 1, "not_found")
   ```

   `RunJSON` adds standard input. Seed and verify data with `ziva.Request`. The help tests in [`contract_test.go`](integration/contract_test.go) cover a new command by themselves. Add its usage errors to the list there.
6. **Update the [`ziva` skill](../../apps/ziva/.agents/skills/ziva/SKILL.md)** with when and how to use the command. Leave the syntax to `--help`.

A command that names a plan takes it as a parameter of kind `PlanID`, which also accepts `current`, and lists `currentPlanUse` in its `Uses`. [`plan_id.go`](internal/cli/plan_id.go) looks the current plan up, fails with `no_current_plan` when there is none, and names the plan in an `outcome_unknown` or `confirmation_required`. `call.Plan` puts the ID in current's place, which `runEdit` and `runDelete` rely on: call it first in a deletion's `read`. A command that changes one day or meal of a plan sends its operation with `changePlan` in [`plan_changes.go`](internal/cli/plan_changes.go), which does this too.

Name things as the other commands do: `create`, `edit`, `rename` and `delete` for a record, `add-…`, `edit-…`, `move-…` and `remove-…` for something inside one, and `set-…` for a value. Say in the help of an ID where it comes from.

An option must take a value in every command that has it, or in none, because options are read before the command is known.

## Edit a whole document

A command that edits a record with a revision uses `runEdit` in [`edit.go`](internal/cli/edit.go). It reads the changes from standard input, refuses unknown fields, sends back every field that wasn't named as Ziva holds it, and answers an old revision with `revision_conflict`. It also refuses `null` before any request, except for the fields in the record's `clearable`, as Ziva would take some as left out and empty the field. Give the command `revisionOption` and an `edit` with the record's read and save operations and its writable fields. `empties` says what empties a field instead, such as `[]`, and the command's help says what `null` clears. `forSave` turns the document that Ziva returns into the one it takes: [`foods.go`](internal/cli/foods.go) picks the fields, and [`recipes.go`](internal/cli/recipes.go) also rebuilds the food links.

Test that the fields left out stay, that an old revision saves nothing, and add the fields that refuse `null` to the test in [`contract_test.go`](integration/contract_test.go).

## Delete a record

A command that deletes a record or clears an intake day uses what [`delete.go`](internal/cli/delete.go) shares, so that they all behave the same:

- It needs `--yes`. Without it, nothing changes and it fails with `confirmation_required` and exit code 1; `details` holds the `record` and `effects` that the result would.
- `--dry-run` only reads, and wins over `--yes`.
- The result, and the dry run's, is one shape. `status` is `deleted` or `dry_run`:

  ```json
  {
    "status": "dry_run",
    "record": {"type": "recipe", "id": 12, "name": "Lentil soup"},
    "effects": {"plans": [{"planId": 3, "planName": "Sample week", "mealCount": 2}], "placeholderMeals": 2}
  }
  ```

  `record` identifies what goes: its `type`, the IDs or date that name it, and its `name` when it has one. `effects` is what else goes or changes, under names of the command's own. The names are the same every time, with 0, `[]` or `null` when nothing is affected. A deleted record's effects are those read just before.

To add one, give the command `Options: withDeleteOptions()`, which takes any options of its own, and `Run: runDelete(read, remove)`. `read` returns a `Deletion` and changes nothing; `remove` makes the change. A deletion that needs no confirmation in some case, such as a plan day without meals, sets `Unconfirmed`. Removing one intake entry, plan meal or grocery item needs none at all, so those commands don't use this.

Test that without `--yes` and with `--dry-run` nothing changes.

## Send a request key

An operation that makes something new takes a `Request-Key` header, so that it can be sent again without making it twice ([Ziva's ADR 0014](../../apps/ziva/docs/adr/0014-request-keys-let-a-lost-create-be-repeated.md)). For its command:

1. List `requestKeyField` among the operation's fields in `Uses`. `call.Send` then makes a key and, when the answer is lost, sends the same request once more. It returns `outcome_unknown` with the key when that fails too, and gives `key_reused` and `result_deleted` their codes.
2. Add `requestKeyOption` to the command's `Options`, which lets the key be given to repeat the command. A test fails without it.
3. Send at most one operation with a key per command: they would share it, and Ziva refuses a key for a second change.
4. Test it through `ziva.LosingAnswers(t, 1)`, a server address that loses the first answer after Ziva saved.

A change without a key is never sent again.

The grocery lists' operations have older keys of their own, a `key` in the body or the query (Ziva's ADR 0006). Declare such an operation with `ownKey`, which says where the key goes, and list `key` among its fields in `Uses` instead of `requestKeyField`; the rest is the same, and a test fails if `key` is missing. A body that takes a key is a `map[string]any`. Ziva doesn't compare what comes with these keys, so give the command its own help for `--request-key`, as [`groceries.go`](internal/cli/groceries.go) does, and check what a repeat does before you add one: a repeated add of items sets their checks again, so the command looks at the list instead of sending it.

## Stay in step with the API

The sync check in [`internal/apisync`](internal/apisync) compares the committed OpenAPI document with the command table. It fails for an operation, parameter or body field that no command lists in its `Uses`, and says what to do:

- **Support it** in a command, which is the normal choice. A new input of an operation the CLI already uses usually becomes an option or a JSON field of that command.
- **Leave it out for good** with an entry and its reason in [`exceptions.go`](internal/apisync/exceptions.go), when an agent has no use for it: it only serves a device's offline changes, or other commands already do the same. The reason then names those commands.

It also fails for an exception that the API no longer has or a command now supports, and for `Uses` that name something the API lacks.

The check trusts `Uses`: it can't see whether `Run` really sends a listed field. The command's integration test shows that.

A second test there fails when Ziva's skills or the setup guide name a command that doesn't exist.

## Checks

Ziva's `mise run check` runs these with everything else, and `check:quick`, which GitHub runs on pull requests, includes the sync check. From `apps/ziva/`:

```sh
mise run test:cli    # vet and every test
mise run check:cli   # only the sync check, in a second or two
```

With `go test` directly, add `-count=1`: Go doesn't notice changes outside this module, such as in the server or the OpenAPI document, and would repeat an old result.

The integration tests build both programs and load a small Catalog with `python3`.
