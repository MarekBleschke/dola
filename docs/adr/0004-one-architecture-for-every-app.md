---
status: accepted
---

# Every app follows one architecture

Ziva has modules and layers, React Query and React Router. Mera grew as one flat Go package, with its own fetching and navigation. Nothing said which of them a new app should copy, and an agent moving between the apps had to learn two patterns. Ziva's structure is now the standard for every app, from its first version. [The architecture document](../architecture.md) holds the rules.

- **Backend modules:** code is grouped by module, with domain, app, store and api layers, even when there is one module. Dependencies point inward, modules don't import each other, and a test in each app enforces both.
- **Shared backend code:** the HTTP server, startup and graceful shutdown, the `migrate` command, carrying a transaction in a context, and the layer test. They work the same in every app, and a mistake in them can expose or lose data. Opening SQLite and migrations are [already shared](0003-numbered-migrations-in-every-app.md).
- **Not shared:** settings, name sorting, diagnostics and domain code. They differ with what an app does.
- **Frontend:** React Query and React Router in every app. Offline copies and save recovery stay each app's choice, because the apps need different ones.

## Considered Options

- **Leave Mera's frontend as it is**: cheaper now, but there would be two patterns to maintain. Changing it later is riskier, once Mera holds real data.
- **Start flat and add modules when an app grows**: less to set up, but Mera shows what it leads to. SQL and business rules ended up in its HTTP handlers, and it now has to be taken apart.
- **Keep the server code in each app**: no shared package to design, but the copies have already drifted. Mera and Ziva answer errors and set cache headers differently.
- **A template or generator for new apps**: faster to start from, but one more thing to keep up to date. [A checklist](../../AGENTS.md#adding-an-app) is enough for an app now and then.

## Consequences

- Mera moves to the standard before it replaces the owner's spreadsheet: its backend, which also builds the shared code, and its frontend. The temporary `history` package, its one exception left, was removed with the Excel importer.
- Mera's save queue stays, and works with React Query after the move.
- A small app starts with more packages than it needs on its first day.
- A change to the shared backend code has to pass every app's checks in the same pull request, as [ADR 0002](0002-apps-share-libraries-from-packages.md) requires.
