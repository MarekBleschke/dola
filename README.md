# dola

Two self-hosted apps I built for my own household, each a Go server with an embedded web UI and a SQLite database. Dola is the Slavic spirit of a person's lot in life.

| App | What it does | Language of the UI |
| --- | --- | --- |
| [ziva](apps/ziva/README.md) | Meal prep and intake: recipes, plans, prep guides, grocery lists and what was eaten | English |
| [mera](apps/mera/README.md) | Household finance: budgets, balances and net worth, in PLN | Polish |

## Before you use it

- **This is a personal project.** It is shaped around how I cook and keep accounts. Fork it and change what you like, but expect no support, roadmap or stable releases. I may not answer issues or take pull requests.
- **Private network only.** Neither app has a login. Run them on a network you trust, such as a [Tailscale](https://tailscale.com) tailnet, and never expose them to the internet or port-forward them.
- **Your data is not encrypted** in the database or in backups. Use disk encryption on the host.

## Run it

You need Linux or macOS, Git, [mise](https://mise.jdx.dev/getting-started.html) and Docker with Compose 2.17 or newer.

```sh
git clone https://github.com/MarekBleschke/dola.git
cd dola/apps/ziva        # or apps/mera
mise trust mise.toml && mise install
mise run container:up
```

ziva then listens on <http://127.0.0.1:8580> and mera on <http://127.0.0.1:8581>. To use an app from a phone, put Tailscale Serve in front of it: see [ziva's steps](apps/ziva/README.md#expose-with-tailscale-serve) or [mera's](apps/mera/docs/containers.md#private-https-on-a-phone-and-computer). The app guides also cover running without Docker, updates and backups.

## Layout

| Folder | What is there |
| --- | --- |
| `apps/` | The two apps. Each builds, tests and deploys on its own |
| `packages/` | Libraries they share: backend, database, updates, previews and UI widgets |
| `tools/cli/` | `ziva-cli`, which lets an agent work with ziva through its HTTP API |
| `docs/` | The [architecture](docs/architecture.md), [UI guide](docs/ui-guide.md) and [decisions](docs/adr/) |

All of the code was written by coding agents. [AGENTS.md](AGENTS.md) holds the layout, commands and rules they follow.

## Ports

Production apps take `8580–8599` and development previews `8600–8999`. Each app gets one production port and five consecutive preview ports. Record a new assignment here before using it.

| App or tool | Production | Development previews |
| --- | ---: | --- |
| ziva | `8580` | `8601–8605` |
| mera | `8581` | `8701–8705` |
| Shared UI catalogue | — | `8660–8664` |

## License

The code is under the [MIT License](LICENSE). Data from other sources keeps its own terms:

- [`basic_foods.json`](apps/ziva/tools/catalog/basic_foods.json) includes values computed from [Open Food Facts](https://world.openfoodfacts.org) products, so that file is available under the [Open Database License](https://opendatacommons.org/licenses/odbl/1-0/). Each entry names its source.
- The food Catalog that ziva builds on your machine downloads Open Food Facts (ODbL) and [USDA FoodData Central](https://fdc.nal.usda.gov) (CC0). None of it is in this repository.
