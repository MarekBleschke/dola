# Daily goals

A daily goal is calories, protein, carbs and fat. The goal range around it, set by the tolerances, decides whether a day hit it.

Change goals or tolerances only when asked, with the values the user gave. Ask about any that are missing instead of making them up.

## Regular goal

Read every version with `goals list`: a date uses the latest one that starts on or before it.

Set one with `goals set`, the same every day or by weekday, from the date the user means. To change one weekday or one value, start from the values of the version in force and send the whole goal. A version that starts later stays and takes over on its date, so tell the user about it. A date in the past also changes what earlier days are compared with: confirm it first.

Verify with `goals list`.

## One date only

`goals set-day` gives one date its own goal, and `goals remove-day` returns it to the regular one. Both return the day: check its `goal` and `oneDayGoal`. To change one value of a day's goal, send its four values with that one changed.

## Tolerances

There is one set for all dates, so a change also changes the status of past days. Read it with `goals get-tolerances`, send all three with `goals set-tolerances`, and read it again to verify.
