# Domain Docs

How the engineering skills should consume this repo's domain documentation when exploring the codebase.

## Before exploring, read these

This repo is **multi-context**: one context per app under `apps/<app>/`, or one per module once an app has several (ziva has meal prep and intake, mera plans and ledger).

- **`GLOSSARY-MAP.md`** at the repo root: it points at every context's `GLOSSARY.md`. Read the ones for the app or module you're working in; a module's glossary names the terms it borrows from another.
- **`apps/<app>/docs/adr/`**: read ADRs that touch the area you're about to work in.
- **`docs/adr/`** at the repo root: decisions that span apps.

If any of these files don't exist, **proceed silently**. Don't flag their absence; don't suggest creating them upfront. The `/domain-modeling` skill (reached via `/grill-with-docs` and `/improve-codebase-architecture`) creates them lazily when terms or decisions actually get resolved.

## File structure

```
/
├── GLOSSARY-MAP.md
├── docs/adr/                          ← cross-app decisions
└── apps/
    ├── ziva/
    │   ├── internal/mealprep/GLOSSARY.md   ← one glossary per module
    │   ├── internal/intake/GLOSSARY.md
    │   └── docs/adr/                  ← ziva's decisions
    └── mera/
        ├── internal/plans/GLOSSARY.md
        └── internal/ledger/GLOSSARY.md
```

A new app adds `apps/<app>/GLOSSARY.md` and `apps/<app>/docs/adr/`, and a row in `GLOSSARY-MAP.md`. When an app gets a second module, its glossary splits into one per module, at `apps/<app>/internal/<module>/GLOSSARY.md`, each with its own row.

## Use the glossary's vocabulary

When your output names a domain concept (in an issue title, a refactor proposal, a hypothesis, a test name), use the term as defined in that app's or module's `GLOSSARY.md`. Don't drift to synonyms the glossary explicitly avoids.

If the concept you need isn't in the glossary yet, that's a signal: either you're inventing language the project doesn't use (reconsider) or there's a real gap (note it for `/domain-modeling`).

## Flag ADR conflicts

If your output contradicts an existing ADR, surface it explicitly rather than silently overriding:

> _Contradicts ADR-0007 (event-sourced orders), but worth reopening because…_
