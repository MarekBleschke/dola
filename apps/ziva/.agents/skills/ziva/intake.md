# Intake

The intake is what was actually eaten, one intake day per date. Work out words such as "yesterday" or "last week" as dates in the user's time zone, and say which dates you took.

- `intake get` reads one day in full: every entry by meal type.
- `intake list` reads a range, one row per date with totals, the goal, the goal range status and `missingCalories`. Read a longer period than one range allows in several parts.

## Review a period

1. Read the period with `intake list`.
2. Sort the days before you judge them:
   - **Nothing recorded**: all totals are 0. Such a day still has a status, usually `below`. Treat it as unknown rather than as a day without food, unless the user says otherwise.
   - **Missing calories**: `missingCalories` is true, so the totals are lower than what was eaten. `below` may be wrong on such a day, while `above` still holds. Read it with `intake get`: the entries with `warnings` are the ones that add nothing.
   - **Still open**: today's totals can still grow.
3. Judge each other day by its `goalStatus`, which is what the app shows. Don't work out your own ranges. Calories and fat are `below`, `in` or `above`, protein is `below` or `in`, and carbs have no status. A day without a goal has no status.
4. Report patterns, and say which days you left out or counted with a caveat.

Ziva compares days one by one and has no totals or averages for a period. If you work out an average for the user, say that it is yours and which days are in it.
