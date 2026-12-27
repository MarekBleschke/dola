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
2. **Name what it uses.** Declare each API operation once as an `Operation`, with the ID, method and path from [the OpenAPI document](../../apps/ziva/web/src/api/openapi.json). List it in the command's `Uses` with every path and query parameter and body field the command can send, nested ones as `ingredients.amount`. `call.Send` refuses an operation or parameter that isn't listed, and [the sync check](#stay-in-step-with-the-api) refuses a field that the API doesn't have. Take the operation off the "not yet" list.
3. **Write `Run`.** It gets checked values from `call.Text`, `call.Number` and `call.Has`, and a JSON object from `call.ReadObject`. It returns the result to print. Return errors from `call.Send` as they are: they already have a code and a fix.
4. **Add an error code only when an agent would act differently on it.** Use `isStatus` to recognise Ziva's answer, return an `*Error`, and add the code to `errorCodes` in [`errors.go`](internal/cli/errors.go), which the help lists. Codes are part of the interface.
5. **Test it** in `integration/<noun>_test.go`, with its normal case and its most likely failure:

   ```go
   ziva := testsupport.StartZiva(t)
   recipe := testsupport.Run(t, ziva.BaseURL, "recipes", "get", "1").Object(t)
   problem := testsupport.Run(t, ziva.BaseURL, "recipes", "get", "999").Fails(t, 1, "not_found")
   ```

   `RunJSON` adds standard input. Seed and verify data with `ziva.Request`. The help tests in [`contract_test.go`](integration/contract_test.go) cover a new command by themselves. Add its usage errors to the list there.
6. **Update the [`ziva` skill](../../apps/ziva/.agents/skills/ziva/SKILL.md)** with when and how to use the command. Leave the syntax to `--help`.

An option must take a value in every command that has it, or in none, because options are read before the command is known.

## Stay in step with the API

The sync check in [`internal/apisync`](internal/apisync) compares the committed OpenAPI document with the command table. It fails for an operation, parameter or body field that no command lists in its `Uses`, and says what to do:

- **Support it** in a command, which is the normal choice. A new input of an operation the CLI already uses usually becomes an option or a JSON field of that command.
- **Leave it out for good** with an entry and its reason in [`exceptions.go`](internal/apisync/exceptions.go), when an agent has no use for it, such as what only serves a device's offline changes.

It also fails for an exception that the API no longer has or a command now supports, and for `Uses` that name something the API lacks.

While [issue #22](https://github.com/MarekBleschke/dola/issues/22) is in progress, each `not_yet_<ticket>.go` lists the operations its ticket adds. Delete an operation there when its command exists, and the file with its last one. An operation on the list covers all its inputs. When a command uses only some inputs of an operation, the others need a decision then. Don't add new features to the "not yet" list.

The check trusts `Uses`: it can't see whether `Run` really sends a listed field. The command's integration test shows that.

## Checks

Ziva's `mise run check` runs these with everything else, and `check:quick`, which GitHub runs on pull requests, includes the sync check. From `apps/ziva/`:

```sh
mise run test:cli    # vet and every test
mise run check:cli   # only the sync check, in a second or two
```

With `go test` directly, add `-count=1`: Go doesn't notice changes outside this module, such as in the server or the OpenAPI document, and would repeat an old result.

The integration tests build both programs and load a small Catalog with `python3`.
