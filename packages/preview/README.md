# packages/preview

The tool behind every app's previews: one worktree's build in its own container, with its own database and Tailscale Serve port. It's plain Python with nothing to install, and takes its database copies from [`packages/update`](../update/README.md).

Each app's guide says how to use its previews: [Ziva](../../apps/ziva/docs/previews.md), [Mera](../../apps/mera/docs/previews.md).

| File | What it is |
| --- | --- |
| `previews.py` | `Previews`: the commands `up`, `down`, `list`, `gc` and `schedule` for one app |
| `container_check.py` | `check_previews(previews, records)`: drives them with Docker, next to a disposable "live" app |

## What an app provides

For an app named `pantry`, besides [what the update tool expects](../update/README.md#what-an-app-provides):

- `apps/pantry/tools/preview/preview.py` creates `PREVIEWS = Previews(App("pantry"), …)` and runs `PREVIEWS.main()`. Keep it at this path: an installed cleanup job runs it from there.
- `apps/pantry/compose.preview.yaml` has the service `pantry`, with the image, variables, volume and `pantry.preview.*` labels that [Mera's](../../apps/mera/compose.preview.yaml) has.
- The app answers `GET /api/openapi.json` once it's ready.
- `mise.toml` has the tasks `preview:up`, `preview:down`, `preview:list`, `preview:gc` and `preview:schedule`.
- `test:containers` runs `check_previews` from a short script.

The arguments are what differs between apps:

| Argument | What it says |
| --- | --- |
| `ports` | The app's own range of preview ports. Ranges never overlap: a unit test checks every app's. To pick one, look at the others in each app's `tools/preview/preview.py`. Use five consecutive ports and record them in the [port assignments](../../README.md#port-assignments). The widget catalogue uses 8660–8664 |
| `fill` | A function that loads made-up data into the empty app on a given port |
| `live_by_default` | Whether `up` copies the live database without being asked. Off unless set: then only `up --live-data` reads the live app |
| `live_settings` | Environment variables a live copy takes from the live app, with their values otherwise |
| `limit` | How many previews may run at once, 5 unless set |

The rest follows from the app's name: projects (`pantry-preview-…`), images, labels, the cleanup job (`com.pantry.preview-gc`) and its log. Every command looks only at its own app's names and ports, so previews of several apps run side by side.

While `up` runs, it holds a lock in `~/.cache/app-previews/`. `gc` and `down --all` also delete database volumes that a killed `up` left without a preview, and the lock tells them which ones are still starting.

The unit tests need no Docker: run `mise run check` from `packages/`.
