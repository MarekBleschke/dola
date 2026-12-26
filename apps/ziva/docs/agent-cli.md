# Agent CLI setup

The standalone Go CLI reads and saves recipes and searches foods through Ziva's HTTP API. Its source lives in [`tools/cli`](../../../tools/cli).

Successful commands print JSON on standard output. API errors print a JSON object with `status`, `message`, and any field-level `errors` on standard error. Stale recipe edits report the revision conflict on standard output.

## Install the CLI

Run these commands from the repository root.

```sh
cd tools
mise trust mise.toml
mise run install:ziva-cli
```

The task installs `ziva-cli` in `~/.local/bin`. Make sure that directory is on the agent process's `PATH`. Rerun `mise run install:ziva-cli` after updating the repository.

## Configure Ziva's address

Set `ZIVA_BASE_URL` in the agent process environment to the Ziva server root, without `/api`.

```sh
export ZIVA_BASE_URL="http://127.0.0.1:8580"
```

Use an address the agent's machine can reach. Loopback works when the agent and Ziva run on the same machine. For another device on the owner's private network, use the Ziva address reachable there. Ziva's API has no authentication, so keep it on a private network.

Use `--base-url` to supply the address for one command.

```sh
ziva-cli --base-url "http://127.0.0.1:8580" recipes list --name "lentil soup"
```

## Install the general skill

Copy the whole `apps/ziva/skills/ziva/` folder into the shell agent's configured skills directory and keep the folder name `ziva`. Make sure that agent's process can find `ziva-cli` on `PATH` and receives `ZIVA_BASE_URL`. [Ziva skill](../skills/ziva/SKILL.md)

## Install the Cookidoo skill

Copy the whole `apps/ziva/skills/cookidoo/` folder into the same skills directory and keep the folder name `cookidoo`. Make both `cookidoo` and `ziva` available to the same agent. The import needs the `orca-cli` skill and Orca Browser with an existing Cookidoo.pl login in the profile the agent will use. [Cookidoo skill](../skills/cookidoo/SKILL.md)

The owner configures the skills and any instructions for Ziva chef. To request an import once it is configured, send the bot a direct Cookidoo.pl recipe URL in chat.

## Verify connectivity

Choose a recipe name already in the library and run a read-only lookup.

```sh
ziva-cli recipes list --name "lentil soup"
```

The command should print a JSON array, including the candidate IDs. Name search keeps every matching candidate so the agent can ask which recipe the user means. To verify a specific record, read one of those IDs.

```sh
ziva-cli recipes get 42
```

The recipe JSON includes its `revision`. These lookup commands do not change recipes.

## Run the standalone CLI tests

Run the CLI checks separately from the app checks. Run these commands from `tools/cli/`.

```sh
go vet ./...
go test -race -count=1 ./...
```

The integration tests build the CLI and start disposable Ziva servers. Put the `sqlite3` executable on `PATH` so the tests can load the Catalog fixture.
