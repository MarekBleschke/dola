# Intake

The intake is what was actually eaten, one intake day per date. Work out words such as "yesterday" or "last week" as dates in the user's time zone, and say which dates you took.

- `intake get` reads one day in full: every entry by meal type.
- `intake list` reads a range, one row per date with totals, the goal, the goal range status and `missingCalories`. Read a longer period than one range allows in several parts.

## Record a meal

1. Settle the date and the meal type. Get the meal types' IDs with `meal-types list`. Take the meal type from what the user says ("for breakfast"), and ask when neither their words nor the food make it clear.
2. Read the day with `intake get`. If what they name is there already, ask whether they ate it again.
3. Find what they ate, and use the first of these that fits:
   - **They have it often**: `intake list-recent` for the meal type, then `intake add-recent`. It repeats the earlier amount, so use it only when the amount is the same.
   - **A recipe**: `recipes list --query`, then `intake add-recipe` with the servings.
   - **A food or a Catalog product**: `foods search`, then `intake add-food` with a food's ID or a product's `key`. The unit is g or ml as its `basis` says, or the name of one of its portions.
   - **A food that isn't there, with macros from its label or the user**: `intake add-new-food`, which also adds it to the user's foods.
   - **Only calories are known**: `intake add-calories`.
4. Verify in the returned day: the new entry is the last one in its meal type. Check its amount and `macros`, and report it with the day's totals.

Ask first when:

- several foods or recipes fit, or one fits only roughly. Name them with their calories;
- the amount or servings are missing. "A bowl" is not an amount, unless the food has a portion of that name;
- nothing in Ziva fits and the user gave no calories. You may offer an estimate, but save it only once they agree.

Several things eaten are several commands. If one fails, say what was recorded and what wasn't.

## Copy what repeats

Copying adds to what is on the date and replaces nothing, so copying twice adds twice. Read the target date first, and ask when it already has entries that the copy would repeat.

- `intake copy-day` and `intake copy-meal` copy entries exactly as they are. The date after the command is the one that gets the copy; `--from` is the one copied.
- `intake copy-plan-day` copies one day of a plan. Take the day's `id` from `plans get`, never its position.
- `intake copy-plan` puts a whole plan onto consecutive dates and returns only the first. Tell the user the first and last date before you run it, and verify with `intake list`.

A plan's placeholders become entries without calories, which add nothing. Name them, and set their calories with `intake edit-calories` once the user says what they ate.

## Correct a day

Take an entry's ID from `intake get`. An entry stays on its date: to put it on another one, copy or add it there and remove it here.

- `intake set-amount` changes a food entry, `intake set-servings` a recipe entry and `intake edit-calories` a calorie entry. They count from the entry's own copy, so a later change to the food or recipe doesn't show in it. To use the new values, add it again and remove the old entry.
- `intake type-calories` gives a recipe entry its calories when the recipe's macros are unknown (the entry has a warning). They are for all servings eaten. The entry becomes a calorie entry and can't be turned back.
- `intake move-entry` changes the meal type.
- `intake remove-entry` removes one entry and needs no confirmation. There is no undo.
- `intake clear-day` removes all entries of a date: ask first, as for any delete. Afterwards `intake get` shows the day without entries, not `not_found`.

After `outcome_unknown`, adding and copying have a `requestKey`: repeat the command with it. The others have none: read the day before you decide.

`result_deleted` means that every entry the command added was removed since. As long as one is left, a repeat returns the day.

## Review a period

1. Read the period with `intake list`.
2. Sort the days before you judge them:
   - **Nothing recorded**: all totals are 0 and `missingCalories` is false. Such a day still has a status, usually `below`. Treat it as unknown rather than as a day without food, unless the user says otherwise.
   - **Missing calories**: `missingCalories` is true, so the totals are lower than what was eaten. `below` may be wrong on such a day, while `above` still holds. Read it with `intake get`: the entries with `warnings` are the ones that add nothing.
   - **Only calories known**: a calorie entry saved without protein, carbs or fat counts them as 0, and `missingCalories` stays false. When protein or fat is `below`, look for such entries with `intake get` before you call it low.
   - **Still open**: today's totals can still grow.
3. Judge each other day by its `goalStatus`, which is what the app shows. Don't work out your own ranges. Calories and fat are `below`, `in` or `above`, protein is `below` or `in`, and carbs have no status. A day without a goal has no status.
4. Report patterns, and say which days you left out or counted with a caveat.

Ziva compares days one by one and has no totals or averages for a period. If you work out an average for the user, say that it is yours and which days are in it.
