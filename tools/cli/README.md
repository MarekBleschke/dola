# ziva-cli

The command line that lets an agent work with Ziva through its HTTP API. It never imports app code or opens a database. [The setup guide](../../apps/ziva/docs/agent-cli.md) covers installing it, and `ziva-cli --help` its use.

```
cmd/ziva-cli/          the program
internal/cli/          the command table and what every command shares
internal/zivaapi/      the HTTP client
internal/testsupport/  runs the built CLI and throwaway Ziva servers in tests
integration/           tests of the built CLI against a real Ziva
```

## Add a command

Load the `designing-cli-apps` skill first. Then:

1. **Add an entry to the table.** Each noun has its file in `internal/cli/`, such as [`foods.go`](internal/cli/foods.go), with a list of `Command`s. A new noun also needs a line in `nouns` and its list in `init`, both in [`cli.go`](internal/cli/cli.go). The entry gives you dispatch, parsing, help and usage errors. [`command.go`](internal/cli/command.go) explains its fields.
2. **Name what it uses.** Declare each API operation once as an `Operation`, with the ID, method and path from [the OpenAPI document](../../apps/ziva/web/src/api/openapi.json). List it in the command's `Uses` with every path and query parameter and body field the command can send, nested ones as `ingredients.amount`. `call.Send` refuses an operation or parameter that isn't listed.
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

## Checks

```sh
go vet ./...
go test -race -count=1 ./...
```

The integration tests build both programs and load a small Catalog with `python3`.
