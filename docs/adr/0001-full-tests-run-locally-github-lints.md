---
status: accepted
---

# Full tests run locally, GitHub only lints pull requests

Agents already run the tests before opening a pull request, so running them all again on GitHub meant waiting twice, for up to 8 minutes against about 3 locally. It also used most of the monthly Actions budget and failed at random in browser tests. This applies to every app:

- **Before a pull request**, `mise run check:all` passes locally in each app it changes, with the latest `main` merged in.
- **On a pull request**, GitHub runs only `mise run check:quick` (lint and types, and for Ziva [the comparison of its CLI with the API](../../apps/ziva/docs/adr/0013-cli-commands-designed-by-hand-kept-in-step-by-a-check.md)). The target is under 2 minutes.
- **On `main`**, GitHub runs every test after a merge, where nobody waits for it. A newer merge cancels the older run. Failed browser tests are retried there, never locally.

## Considered Options

- **Every test on pull requests, with caches**: caches remove the compiling and installing, but Ziva's browser tests alone still take about 6 minutes.
- **Unit tests on pull requests too**: they take seconds locally and would push GitHub past 2 minutes.
- **No GitHub tests at all**: cheapest, but nothing would catch two pull requests that break `main` together, or a failure that only happens on Linux.
- **A git hook that blocks untested pushes**: more to maintain. Add one if agents skip the rule.

## Consequences

- Nothing enforces the local run: a green pull request says only that it lints and type-checks.
- A problem that only shows on GitHub's Linux machines is found after the merge.
- Apps share code in `packages/` ([ADR 0002](0002-apps-share-libraries-from-packages.md)): a change there runs `check:all` locally, and the workflows on GitHub, for every app.
