# Plans

A plan is a sequence of days, each with meals in meal-type order. A meal is a recipe in a number of servings, or a placeholder with a name. `current` names the plan the owner cooks from, wherever a command takes a plan's ID.

## Read a plan

- `plans list` gives the plans with their counts, and marks the current one.
- `plans view` answers most questions. Ask only for the part you need with `--only`: `summary` (macros per day, per meal and on average), `groceries`, `guide` (the prep guide) or `warnings`. `plan` in the result says which plan it is.
- `plans get` reads the document itself: days, meals and cook order with their IDs, and the `revision`. Read it when you are going to change the plan.

## Prepare a plan

1. **Get the facts.** Ask what the owner wants where the request doesn't say: how many days, which meals, how many servings, which recipes. A meal's servings are what everyone eats of it together, so one person usually has 1. Recipes' macros are per serving. When more servings would bring a day closer to the goal, propose it. Read the slots with `meal-types list`, find recipes with `recipes list`, and read the goals with `goals list` when macros matter.
2. **Start the plan.** `plans create` makes an empty one. To start from a similar plan, `plans duplicate` it instead.
3. **Fill it in one save** with `plans edit`: all days, meals and the cook order at once. The save works as a whole or not at all. Recipes left out of the cook order come after it, A-Z; in the prep guide they have `placed: false`.
4. **Verify**: read it with `plans get` and compare it with what you sent. Ziva puts each day's meals in meal-type order and keeps only planned recipes in the cook order.
5. **Check the macros and warnings.** Compare `plans view --only summary` with the goals, day by day. A meal with `macros: null` or `placeholder: true` adds nothing, so its day's total and `averagePerDay` are too low: say so. Then read `plans view --only warnings`. A warning's `location` counts days and meals from 0, in the order of `plans get`. `leftovers` means that a recipe's servings in the plan aren't a multiple of what it makes. The groceries and prep guide still count exactly the planned servings, so it needs no fix: mention it. Tell the owner what is off or warned about, and ask before you change the plan to fix it.
6. **Make it current** with `plans set-current` only when the owner asks. `plans clear-current` leaves none current.

## Change a plan

Use the smallest change that does what was asked:

- **One day or meal: a small command.** To swap a dish, change its servings, or add, move or remove one meal or day, use the commands in the next section. They need no revision and leave everything else as it is, also what the owner is changing in the app at the same time.
- **Several days or meals, or the cook order: one `plans edit`.** It is saved as a whole or not at all. A row of small commands could stop halfway.

### One day or meal

Read the IDs of days and meals with `plans get`, and the meal types with `meal-types list`. Each command returns the whole plan as it became, except `remove-day`.

- `plans edit-meal` changes only what you name: the recipe, the servings, the meal type or the day. A recipe takes the place of a placeholder, and `--placeholder` that of a recipe. The meal keeps its ID, so move one this way rather than removing and adding it.
- `plans add-meal` adds a meal to a day. Ziva puts it in meal-type order. `addedId` in the result is its ID.
- `plans add-day` adds a day with its meals in one go, at the end unless you say where. `addedId` is the day's ID. To copy a day, send its label and meals without their IDs.
- `plans rename-day` and `plans move-day` leave the day's meals alone.
- `plans remove-meal` needs no confirmation when the user asked for it.
- `plans remove-day` takes the day's meals with it. With meals on it, it needs `--yes`: run it with `--dry-run`, tell the owner the day's label and how many meals go, and ask first.

A recipe that no meal uses any more leaves the cook order. One that is new to the plan comes after those in the cook order, until you set the order with `plans edit`.

`not_found` names the day or meal that the plan doesn't have. Someone may have removed it since you read the plan: read it again, and tell the user what is there now.

A small change raises the plan's revision, so read the plan again before a `plans edit` that follows it.

### Several days, or the cook order

`plans edit` changes only the fields you name, among `name`, `days` and `cookOrder`, and needs the `revision` you read. `plans rename` changes the name alone, without a revision. Give an edit the plan's ID rather than `current`: the revision belongs to the plan you read, and another may be current by now.

A given `days` replaces **all** days of the plan, so start from the `days` that `plans get` returned and change what was asked:

- Keep the `id` of every day and meal that stays, also when it moves to another day.
- A meal without a recipe has `"recipeId": null` and a `placeholderName`.
- Leave `id` out only for a new day or meal. To copy one, leave the IDs out of the copy.
- A day or meal you leave out is deleted. Ask first when the request didn't say to remove it.

A day or meal without its `id` is a new one, so sending a plan back without IDs replaces everything in it. After the save, check that the IDs you meant to keep are still there.

## Delete a plan

Run `plans delete` with `--dry-run`. `effects` counts the days and meals that go, and `leavesNoCurrentPlan` says whether it is the current plan. Ask the owner, then run it with `--yes` and the plan's ID. Recipes and grocery lists stay.
