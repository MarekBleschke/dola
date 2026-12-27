# Intake

ziva's intake module: the record of what was actually eaten each day, against a daily goal. Foods, recipes, variant groups, plans, meal types and placeholders are [meal prep's](../mealprep/GLOSSARY.md) language; intake copies from them and never changes them.

## Language

**Intake**:
The record of what was actually eaten, one intake day per calendar date, compared against the daily goal. It is separate from plans: copying a plan into it makes intake entries, and the plan stays as it was.
_Avoid_: diary, tracker, journal

**Intake day**:
One calendar date in the intake, holding intake entries grouped by meal type, with totals set against the daily goal in force on that date. Past intake days can be edited at any time.

**Intake meal**:
The intake entries of one meal type on one intake day, such as everything under Tuesday's breakfast. It is not meal prep's Meal, which is a single recipe or placeholder in a plan day.
_Avoid_: meal (on its own), meal group

**Intake entry**:
One thing eaten on an intake day in a meal type: a food with an amount, a recipe with servings, or a calorie entry. It counts towards the day's totals as soon as it is there. It holds copied values (names, macros, and the plan name when it came from a plan), so later changes to a food, recipe or plan never change it. It can change its amount or servings, or move to another meal type on the same day, but not to another date.
_Avoid_: log entry, eaten item

**Food entry**:
An intake entry for a food in an amount, given in the food's basis unit (g or ml) or in one of its portions. It copies the food's name, basis, macros per 100 and portions, and counts only from that copy: changing its amount or portion recalculates from the copy, and editing or deleting the food leaves it unchanged. Its food can be picked from the Catalog or typed as a custom food with macros: saving the entry makes that a food first (reusing the food a Catalog product was copied into before), and an entry that isn't saved makes no food.

**Custom food**:
A food typed by hand while adding a food entry, rather than picked from a search: a name, amount and unit, and macros per 100 g or ml (and, for another unit, the grams or ml in one of it). Saving the entry makes it a new meal prep Food, always new even when a Food has its name, which the entry then copies. Without macros it is not a food at all: its kcal are typed next, and it becomes a calorie entry. It is intake's counterpart of meal prep's Custom ingredient.
_Avoid_: custom entry, manual food

**Recipe entry**:
An intake entry for a recipe in a number of servings, which can be a fraction. It copies the recipe's name and its macros per serving (its override, else its computed macros), and counts only from that copy: changing the servings recalculates from the copy, and editing or deleting the recipe leaves it unchanged. When the recipe's macros were unknown, it adds nothing and warns until its kcal are typed by hand, which turns it into a calorie entry with the same name.

**Calorie entry**:
An intake entry typed by hand as a name and calories, and possibly protein, carbs and fat, with no food or recipe behind it. A placeholder copied from a plan becomes a calorie entry with its name and no calories yet, which adds nothing and warns until they are typed.
_Avoid_: quick add (that's how grocery items are typed)

**Recently used**:
The past intake entries of one meal type offered to add again: the latest entry of each food, recipe or calorie entry name (ignoring case), newest first, at most 20. Adding one again copies the food or recipe as it is now, in the same amount or servings, or the entry's own copy when the food or recipe is gone.
_Avoid_: favourites, history

**Intake copy**:
An intake day copied onto another date, or an intake meal copied onto another date, another meal type or both. It adds a new intake entry for each one copied, after what is already there, and removes nothing, so copying twice adds twice. It goes to the day after the copied one unless another date is chosen. The new entries hold exactly the values of the copied ones, plan name and missing kcal included, and are not read again from their foods or recipes, unlike adding a recently used entry. From then on the two are independent.
_Avoid_: duplicate, repeat, move

**Daily goal**:
The calories, protein, carbs and fat aimed for on a date. The regular goal is set in one of two ways: **same every day**, or **by weekday**, where each of the seven weekdays has its own four values. A change, including a switch between the two ways, applies from its date onward, and earlier intake days keep the goal they had. A single date can have a one-day goal instead. Days are only ever compared one by one: there is no total for the week, and nothing left over carries to another day.
_Avoid_: plan, target plan, weekly goal

**One-day goal**:
A daily goal set for a single date, past or future, used on that date instead of the regular one (same every day or by weekday). It can be set on a date that has no regular goal. Changing the regular goal leaves it in place, and removing it returns the date to its regular goal, if it has one.
_Avoid_: goal exception, override, day goal

**Goal range**:
The amounts that count as hitting a value of the daily goal, since the exact number is rarely eaten. Calories and fat are hit within a tolerance either side of the goal. Protein is a minimum: it is hit from a little under the goal, and no amount over it counts against the day. Carbs have no goal range: they are what is left of the calories, shown but never hit or missed. A day with a daily goal says for calories and fat whether they are below, in or above their range, and for protein whether it is below or in. A day without one says nothing.
_Avoid_: margin, buffer, limit

**Tolerance**:
How far from the daily goal a value can be and still be in its goal range. It can be changed.
_Avoid_: accuracy, error
