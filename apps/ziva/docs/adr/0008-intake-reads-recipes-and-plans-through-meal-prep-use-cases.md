# Intake reads recipes and plans through meal prep's use cases

Intake owns read ports for everything it copies from meal prep, and never imports meal prep's code. The spec said intake's store answers those ports with SQL over the shared database. That holds for meal types and Foods, but not for recipes and plans: intake's recipe and plan ports are answered by small adapters in `internal/command` (`intake_recipes.go`, `intake_plans.go`) that call meal prep's use cases (`Recipes.Search`, `Recipes.Get`, `Plans.Get`) and only map their results into intake's types. A recipe entry copies the recipe's effective macros per serving: its macro override, else its computed macros from linked ingredients, which depend on each food's basis, portions and the kg/L unit rules. That rule is meal prep's, and repeating it in SQL would make two implementations that drift apart.

## Considered Options

- **SQL in intake's store, as the spec says**: keeps every read port in one place, but duplicates the computed-macros counting (units, portions, kg and L) in SQL, which would silently disagree with what meal prep shows the moment either changes.
- **Store the effective macros on each recipe**: SQL could read them, but every food edit or deletion would have to rewrite every recipe that links it, turning a derived value into stored state.

## Consequences

- `internal/command` is the only layer that sees both modules; the adapters live in package `command` itself, because a subpackage would count as a module adapter and may not import meal prep (`internal/architecture_test.go`).
- Intake's domain, app, store and API stay free of meal prep imports, and intake's tests answer the recipe and plan ports with fakes.
- Recipe search in intake is meal prep's recipe search: the same word-prefix name rule Foods use, run by meal prep, not by the adapter.
- Meal types and Foods keep the spec's SQL read ports, since copying them needs no meal prep rule.
- Intake creates Foods the same way it reads recipes: a food entry naming a Catalog product or a new Food is resolved by meal prep's `Foods.Resolve`, called from the `intakeFoods` adapter in `internal/command/intake_foods.go`, never by SQL in intake's store. The Food and the entry are saved in one SQLite transaction: the adapter opens it with meal prep's `Transactions`, which carries it in the context with `database.WithTx` (`internal/platform/database`), and intake's entry store joins it (`database.TxFrom`), so a refused entry leaves no Food behind.
