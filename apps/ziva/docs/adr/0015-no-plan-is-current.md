# No plan is current

The owner could mark one plan as current, the default for cooking and for adding groceries to a list. Plans have no calendar dates, so the date never decided it. The mark had to be moved by hand, nothing went visibly wrong when it was not, and so it came to mean whatever it last meant. We removed it: a plan is always named explicitly and none is a default. Plans are listed with the most recently edited first.

## Considered Options

- **Derive a default from the most recently edited plan**: the same concept with a fuzzier definition. The order of the list is a help in finding a plan, and nothing acts on it.

## Consequences

- Migration `0010-drop-current-plan.sql` drops the `is_current` column from `mealprep_plans` and the `mealprep_plans_one_current` index that kept at most one plan marked. The mark is discarded, not exported: which plan was current before the migration is not recoverable.
- `ziva-cli plans set-current` and `plans clear-current` are gone, and `current` is no longer a plan id anywhere: every command that names a plan takes a number, which an agent reads from `plans list`. There is no alias and no deprecation period, so an old habit fails rather than touching a plan nobody picked.
- The bare `/guide` route is gone, since it had no plan to show. A prep guide is reached only through `/plans/:id/guide`, and an old `/guide` bookmark lands wherever any unknown path does.
- The device's reachability probe read the current plan's view, so it moved to a `GET /health` of its own, with the worker's network-first cache renamed to a health bucket. The liveness check belongs to no module: [`packages/backend/httpserver`](../../../../packages/backend/README.md#the-server) registers it for every app, beside the version operation. Offline detection no longer depends on meal prep at all, and the probe's answer is small.
