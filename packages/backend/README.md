# packages/backend

The backend code every app needs around its own modules: the HTTP server, startup and shutdown, the `migrate` command and the test of the layer rules. [The architecture document](../../docs/architecture.md#backend) has the rules it supports. [ADR 0002](../../docs/adr/0002-apps-share-libraries-from-packages.md) explains how apps depend on it.

| Package | Holds |
| --- | --- |
| `httpserver` | The server: host and cross-origin checks, API errors as problem JSON, the embedded UI, `/api/version` and `/api/health` |
| `cli` | The main function, serving with a graceful shutdown, and the `migrate` command |
| `layers` | The check that dependencies point inward, for a test |

An app's settings, name sorting, diagnostics and domain code stay in the app. Carrying a transaction in a context is in [`packages/database`](../database/README.md#one-transaction-across-stores).

## Use it in an app

Add the module to the app's `go.mod`, with [`packages/database`](../database/README.md#use-it-in-an-app), which it uses:

```
require github.com/MarekBleschke/dola/packages/backend v0.0.0-00010101000000-000000000000

replace github.com/MarekBleschke/dola/packages/backend => ../../packages/backend
```

The app's `Dockerfile` copies both packages from the `packages` build context, as [Ziva's](../../apps/ziva/Dockerfile) does.

### The main function

```go
func main() {
	cli.Main("pantry", func(ctx context.Context, args []string, stdout, stderr io.Writer) error {
		return command.Run(ctx, args, stdout, stderr, web.Dist())
	})
}
```

The first SIGINT or SIGTERM cancels `ctx`, and a second one ends the process. The exit status is 2 for `cli.ErrUsage`, 1 for any other error, and 0 for none or `flag.ErrHelp`.

### The server

```go
server := httpserver.New(httpserver.Options{
	App:          "pantry",
	Version:      version,
	APICache:     httpserver.NoStore,
	Frontend:     frontend,
	AllowedHosts: hosts,
})
shelvesapi.Register(server.API, shelves)
```

`App`, `Version` and `APICache` are required, and `New` panics without them.

`New` registers the two operations that belong to no module, so every app has them, untagged:

| Operation | Answers |
| --- | --- |
| `GET /api/version` | `Version`, so a client can tell whether the frontend it cached is older than the server |
| `GET /api/health` | `{"status": "ok"}`, the liveness check a client makes to find out whether the server is reachable |

The health check reads nothing: reaching it at all is the answer. Its body is as small as one can be while still having one, so a client that caches only answers with a body and a 200 status — a service worker, say — can keep it, and an answer served from that cache is itself the signal that the server is out of reach.

`APICache` is how long clients may keep the API's answers:

| Value | Header | For |
| --- | --- | --- |
| `httpserver.Revalidate` | `no-cache` | Answers a client may keep, but must check before each use |
| `httpserver.NoStore` | `no-store` | Answers that no cache may keep |

It covers every answer under `/api`, errors included, and every request the checks refuse. The UI has its own rules, the same in every app:

- Files under `assets/` have a hash in their name and are cached long term.
- Every other file is checked before each use.
- An unknown path opens the app.

### Serving

```go
return cli.Serve(ctx, cli.Service{
	App:    "pantry",
	Addr:   settings.Addr,
	DB:     settings.DB,
	OpenDB: database.Open,
	Handler: func(db *sql.DB, log *slog.Logger) http.Handler {
		return NewServer(frontend, db, settings.AllowedHosts...)
	},
	AllowedHostsHint: "PANTRY_ALLOWED_HOSTS",
	Stderr:           stderr,
})
```

`Serve` listens before it opens the database, so a wrong address creates no file. When `ctx` is cancelled, it finishes the requests in flight and closes the database last, which leaves one complete file.

The time limits are the same in every app and can't be set:

| What | Limit |
| --- | --- |
| Receiving a request's headers | 10 s |
| Receiving a whole request | 15 s |
| Answering, counted from the end of the headers | 15 s |
| An idle connection | 60 s |
| Finishing the requests in flight on shutdown | 15 s |

An answer over the limit never reaches the client, so a slow operation needs another design, not a longer limit. Keep the container's `stop_grace_period` longer than the shutdown limit.

### The `migrate` command

```go
if len(args) > 0 && args[0] == "migrate" {
	return cli.Migrate(cli.Migration{
		App:           "pantry",
		Migrate:       database.Migrate,
		DefaultDB:     defaultDB,         // used when neither --db nor PANTRY_DB names a database
		DefaultDBHelp: "data/pantry.db",  // the same, as the usage says it
	}, args[1:], stdout, stderr)
}
```

It takes `--db <path>` and `--json`. [The update tool](../update/README.md#what-an-app-provides) reads the JSON line, so its keys only grow.

### The layer test

Put one test in the app's `internal` folder:

```go
func TestDependenciesPointInward(t *testing.T) {
	layers.Rules{
		Root: "github.com/MarekBleschke/dola/apps/pantry/internal",
		Pure: []string{"platform/diagnostics"},
		Exempt: map[string]string{
			"history": "a one-off import, removed after it has run",
		},
	}.Check(t)
}
```

- **`Pure`** lists the platform packages that the domain and the use cases may import. They must not reach third-party code through them.
- **`Exempt`** lists packages whose own imports aren't checked, each with the reason. The rules still hold for packages that import them, so only `command` can use an exempt package. An exemption for a package that no longer exists fails the test.

Every other top-level folder in `internal` is a module, and must have `domain`, `app`, `store` and `api`. `command` must exist too. Test files may import anything.

## Change it

Run `mise run check` from `packages/`, then `mise run check:all` in every app.
