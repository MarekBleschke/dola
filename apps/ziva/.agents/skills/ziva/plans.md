# Plans

A plan is a sequence of days, each with meals in meal-type order. A meal is a recipe in a number of servings, or a placeholder with a name. `current` names the plan the owner cooks from, wherever a command takes a plan's ID.

## Read a plan

- `plans list` gives the plans with their counts, and marks the current one.
- `plans view` answers most questions. Ask only for the part you need with `--only`: `summary` (macros per day, per meal and on average), `groceries`, `guide` (the prep guide) or `warnings`. `plan` in the result says which plan it is.
- `plans get` reads the document itself: days, meals and cook order with their IDs, and the `revision`. Read it when you are going to change the plan.

## Prepare a plan

1. **Get the facts.** Ask what the owner wants where the request doesn't say: how many days, which meals, how many servings, which recipes. Read the slots with `meal-types list`, find recipes with `recipes list`, and read the goals with `goals get` when macros matter.
2. **Start the plan.** `plans create` makes an empty one. To start from a similar plan, `plans duplicate` it instead.
3. **Fill it in one save** with `plans edit`: all days, meals and the cook order at once. The save works as a whole or not at all.
4. **Verify**: read it with `plans get` and compare it with what you sent. Ziva puts each day's meals in meal-type order and keeps only planned recipes in the cook order.
5. **Check the macros and warnings.** Compare `plans view --only summary` with the goals, day by day. A meal with `macros: null`, or a placeholder, makes its day's total incomplete, so say so. Then read `plans view --only warnings`. A warning's `location` counts days and meals from 0, in the order of `plans get`. Tell the owner what is off or warned about, and ask before you change the plan to fix it.
6. **Make it current** with `plans set-current` only when the owner asks. `plans clear-current` leaves none current.

## Edit a plan

`plans edit` changes only the fields you name, among `name`, `days` and `cookOrder`, and needs the `revision` you read. `plans rename` changes the name alone, without a revision. Give an edit the plan's ID rather than `current`: the revision belongs to the plan you read, and another may be current by now.

A given `days` replaces **all** days of the plan, so start from the `days` that `plans get` returned and change what was asked:

- Keep the `id` of every day and meal that stays, also when it moves to another day.
- A meal without a recipe has `"recipeId": null` and a `placeholderName`.
- Leave `id` out only for a new day or meal. To copy one, leave the IDs out of the copy.
- A day or meal you leave out is deleted. Ask first when the request didn't say to remove it.

A day or meal without its `id` is a new one, so sending a plan back without IDs replaces everything in it. After the save, check that the IDs you meant to keep are still there.

## Delete a plan

Run `plans delete` with `--dry-run`. `effects` counts the days and meals that go, and `leavesNoCurrentPlan` says whether it is the current plan. Ask the owner, then run it with `--yes` and the plan's ID. Recipes and grocery lists stay.
