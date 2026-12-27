# Agent CLI setup

`ziva-cli` lets an agent do everything in Ziva through its HTTP API: recipes, foods, recipe books, variant groups, meal types, plans, grocery lists, intake and daily goals. It is a standalone Go program. Its source lives in [`tools/cli`](../../../tools/cli).

Results are JSON on standard output, and errors are JSON on standard error with a code, a message and a suggested fix. The exit code is 0 for success, 1 for failure and 2 for wrong usage. `ziva-cli --help` lists the areas and error codes, `ziva-cli recipes --help` the commands of one area, and `--help` after any command shows its syntax. The CLI never prompts, deletes nothing without `--yes`, and saves a repeated create only once.

## Install the CLI

Run these commands from the repository root.

```sh
cd tools
mise trust mise.toml
mise run install:ziva-cli
```

The task installs `ziva-cli` in `~/.local/bin`. Make sure that directory is on the agent process's `PATH`. [Update it with Ziva](#after-updating-ziva).

## Configure Ziva's address

Set `ZIVA_BASE_URL` in the agent process environment to the Ziva server root, without `/api`.

```sh
export ZIVA_BASE_URL="http://127.0.0.1:8580"
```

Use an address the agent's machine can reach. Loopback works when the agent and Ziva run on the same machine. For another device on the owner's private network, use the Ziva address reachable there. Ziva's API has no authentication, so keep it on a private network. Leave out `/api`: the CLI refuses an address that ends in it.

Use `--base-url` to supply the address for one command.

```sh
ziva-cli --base-url "http://127.0.0.1:8580" recipes list --query "lentil soup"
```

## Install the general skill

Copy the whole `apps/ziva/.agents/skills/ziva/` folder into the shell agent's configured skills directory and keep the folder name `ziva`. Make sure that agent's process can find `ziva-cli` on `PATH` and receives `ZIVA_BASE_URL`. [Ziva skill](../.agents/skills/ziva/SKILL.md)

The folder has a file per area next to `SKILL.md`, and the skill needs all of them.

## Install the Cookidoo skill

Copy the whole `apps/ziva/.agents/skills/cookidoo/` folder into the same skills directory and keep the folder name `cookidoo`. Make both `cookidoo` and `ziva` available to the same agent. The import needs the `orca-cli` skill and Orca Browser with an existing Cookidoo.pl login in the profile the agent will use. [Cookidoo skill](../.agents/skills/cookidoo/SKILL.md)

The owner configures the skills and any instructions for Ziva chef. To request an import once it is configured, send the bot a direct Cookidoo.pl recipe URL in chat.

## Verify connectivity

Ask for the versions, which changes nothing.

```sh
ziva-cli version
```

The command prints the CLI's version as `cli` and the server's as `server`. If it can't reach Ziva, the error names the address it tried. Then look up a recipe that is already in the library.

```sh
ziva-cli recipes list --query "lentil soup"
```

The command should print a JSON array, including the candidate IDs. The search keeps every matching candidate so the agent can ask which recipe the user means. To verify a specific record, read one of those IDs.

```sh
ziva-cli recipes get 42
```

The recipe JSON includes its `revision`. These lookup commands do not change recipes.

## After updating Ziva

`container:update` updates only the server. The CLI and the skills are installed separately, so update them each time too:

1. Install the CLI again from the updated checkout, as [above](#install-the-cli).
2. Replace the installed `ziva` folder, and `cookidoo` if it is used, with the new ones. Delete the old folder first, so that no file stays that the skill no longer has.
3. Run `ziva-cli version`. `cli` and `server` should be the same.

An older CLI may lack commands that the new skill names, or send what the new server refuses.

## Change the CLI

[The CLI's README](../../../tools/cli/README.md) says how to add a command and run its tests. They are part of Ziva's `mise run check`, which also fails when the API has something the CLI neither supports nor leaves out with a reason.
