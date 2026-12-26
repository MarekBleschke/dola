# Meal prep

ziva's meal prep module: a library of recipes and the foods they are made from, plans made from them, prep guides and macros for cooking, and saved grocery lists for shopping. What was actually eaten is the [intake module's](../intake/GLOSSARY.md) language.

## Language

### Recipes

**Recipe**:
A dish in the library that plans can use, made up of a recipe name, a serving count, macros, ingredients, tags and, if wanted, a description. It keeps its identity when renamed.

**Recipe name**:
What a recipe is called. It's written by hand and can change at any time.
_Avoid_: title

**Description**:
The free-form markdown text on a recipe that explains how to cook it.
_Avoid_: instructions

**Serving**:
The unit a recipe is counted in, sized however that recipe says. A recipe's serving count and a meal's servings can both be fractions.
_Avoid_: portion

**Macros**:
The calories, protein, carbs and fat in a single serving of a recipe. Wherever meals are added up, they're multiplied by the servings. A recipe's macros are its computed macros unless it has a macro override.

**Computed macros**:
A recipe's macros worked out from its counted ingredients: what they add up to, divided by the recipe's serving count.

**Macro override**:
Four values (calories, protein, carbs and fat) typed by hand that replace a recipe's computed macros as a single set. Restoring the computed macros discards the override.
_Avoid_: manual macros

**Variant group**:
A named set of recipes that are versions of the same dish, made and deleted on its own, holding any number of recipes, none included. Its name is its own, unique ignoring case, and changes no recipe name; recipes outside any group stand alone. Deleting it either leaves its recipes as stand-alone recipes or deletes them with it, as chosen at the time.
_Avoid_: recipe family, dish

**Variant**:
A recipe in a variant group, belonging to no other group. It is a full recipe with its own ingredients, serving count, description and macros, and its variants are equals with no main one, ordered by calories per serving. A version that only scales every ingredient alike is not a variant but the same recipe in other servings.
_Avoid_: version, sub-recipe

**Recipe book**:
A named collection of recipes and variant groups put together by hand, such as "Weeknight dinners". Books form a flat list, have a name unique ignoring case, can be empty, and are independent of recipe tags. A recipe can be in none, one or several books and is the same recipe in each. A variant can be filed on its own, without its group, and then shows as any recipe does; duplicating it as a variant files no copy. A variant group is filed whole: the book holds whichever variants the group has at the time, none included. A variant filed both ways shows once, inside its group, and counts once; taking either out of the book leaves the other. Deleting a book keeps its recipes and variant groups.
_Avoid_: cookbook, collection, folder

**All recipes**:
The view of the whole recipe library, with every recipe and variant group, whether or not a recipe book holds them.

### Foods

**Food**:
A thing to eat with calories, protein, carbs and fat per 100 g (or 100 ml) and maybe a barcode, created by hand or copied out of the catalog the first time a catalog product is used in a saved recipe or intake entry. Once it exists it is the user's own copy to edit, and the catalog never changes it again; using the same catalog product again reuses it.
_Avoid_: product, item

**Food library**:
The user's own foods, where they are looked through, edited, created by hand and deleted. Catalog products are not added to it from here; they join it by being used.
_Avoid_: my foods, pantry

**Catalog**:
The read-only reference of packaged and generic foods, built from Open Food Facts, USDA and the list of basic foods. Its products are searched by name or barcode, after the user's own foods, when adding an ingredient or an intake entry, and can be used there directly. It holds no data of the user's.
_Avoid_: food database

**Basic food**:
An unbranded everyday food in the Catalog, such as "Marchew" or "Ryż biały, ugotowany", with a Polish name, the other words it is found by and its usual portions, chosen by hand rather than taken from a source as it is. Its name means the raw or dry food unless it says otherwise. Like any catalog product it becomes a food once used.
_Avoid_: generic food (USDA's own entries, with English names), plain food, staple

**Portion**:
A named measure on a food, given in grams or ml, such as "łyżka = 10 g", "szt = 60 g" or the package's serving size. It lets an ingredient in that unit count towards macros.
_Avoid_: household measure, serving (a serving belongs to a recipe)

### Groceries

**Ingredient**:
A row in a recipe holding an amount, an ingredient name and possibly a unit, sized for that recipe's serving count. Ingredients pasted in as text, one per line, are read the way quick add reads one line.
_Avoid_: ingredient line

**Custom ingredient**:
An ingredient added by hand with a name, amount and unit, rather than picked from a search. If it is given macros per 100 g or ml (and, for another unit, the grams or ml in one of it), they become a new food it is linked to; without them it is an ingredient like any typed one.

**Linked ingredient**:
An ingredient that names a food. It is counted in the recipe's computed macros when its unit is g, ml or one of that food's portions. Otherwise it is not counted, and that raises a warning.

**Unlinked ingredient**:
An ingredient that names no food, such as salt, or one whose food was deleted (it keeps its name). It is left out of the computed macros without a warning.

**Remembered link**:
The food an ingredient name, ignoring case, was most recently linked to in any recipe. When a recipe is saved, each ingredient new to it (typed, quick-added or pasted) that is unlinked links to its name's remembered food. Unlinking by hand doesn't forget it, and the ingredient stays unlinked; deleting the food forgets it, falling back on the name's earlier link.
_Avoid_: auto-link memory

**Ingredient name**:
The thing an ingredient calls for. Differences in case don't count, so "Milk" and "milk" are the same ingredient name.
_Avoid_: item

**Grocery list**:
A saved, stand-alone list of things to buy, created empty, from a plan or from a recipe, with more plans and recipes added as needed. Adding a recipe brings in all its ingredients, scaled to the servings asked for; adding it again adds its amounts again. It has an editable name, a creation date, a stored custom order and stored grocery checks, and stays as it was when plans or recipes change.

**Custom order**:
The hand-arranged sequence of a grocery list's items, stored on the server for that list and shared across devices. Several items can be moved at once; they land one after another, keeping their order among themselves.

**Grocery item**:
A thing to buy on a grocery list, from a plan, from a recipe or added by hand, combined with others of the same name and unit, ignoring differences in name case. Its name, amount and unit are editable, and it shows the recipe names it came from, with the plan name for those from a plan, or that it was added by hand. Items pasted in as text, one per line, are added by hand too. Grocery items never come from foods: a linked ingredient reaches the list by its ingredient name, and items added by hand are only ever typed.
_Avoid_: aggregated item, imported item

**Recipe share**:
The amount of a grocery item that came from a recipe, with the recipe name copied when the plan or recipe was added to the list, and the plan name too when it came from a plan. Shares with the same recipe name belong together in By recipe, whether or not they came from a plan. It is in the grocery item's unit and scales with changes to the item's amount.

**Grocery check**:
The mark saying a grocery item is in the cart, with the time it was made, stored on the server per grocery list and shared across devices. The cart lists the item checked last first. Adding a plan or recipe that needs more of the item makes it unchecked again.
_Avoid_: ticked item, done

**Select mode**:
The state of a grocery list's Custom view in which grocery items can be picked into a selection. It is entered from Select in the list actions and left with Done. Switching view or leaving the list ends it.

**Selection**:
The grocery items picked in select mode to move together in a grocery list's custom order, on one device. Checked items can't be picked, and one that is removed or checked on another device drops out.

**Device**:
One browser running ziva, on a phone or a computer alike, with its own offline copy and waiting changes. Grocery checks, list keys and list text are made on a device.
_Avoid_: phone, client

**Waiting change**:
A change to a grocery list made on a device and kept there until the server has it, such as a waiting check (a grocery check) or a waiting add (a grocery item added with quick add or pasted, kept as typed until the server reads it), a waiting plan add (a plan added as the grocery items the device showed for it, from its saved copy of the plan's view) or a waiting recipe add (the same for a recipe, in the servings asked for). Every grocery list function works through waiting changes. A grocery list's waiting changes are sent in the order they were made, each carrying only what it changed, and are applied on top of the list as it is then, without conflict detection. The device shows them as made; the server's merging of grocery items happens once it has them. An item a waiting add, waiting plan add or waiting recipe add brings in is a full grocery item on the device that can be checked, edited and moved like any other; until the device learns the item's id, its changes name it by the key of the add that brought it in. A waiting change the server refuses is kept with its reason until dismissed and not sent again; it no longer counts as a waiting change and doesn't hold up the ones after it.
_Avoid_: pending change, queued item

**List key**:
The name a device gives a grocery list it creates, before the server has it. The server creates the list under it once and takes it wherever the list's id goes, so the waiting changes made behind the creation reach that list.
_Avoid_: temporary id, local id

**Offline copy**:
The grocery lists a device keeps so every grocery list function works on them without the server, as they were when the device last saved them, together with every plan's groceries and every recipe's ingredients so either can be added to a list. It is kept until a newer read replaces it, however old, though the browser may clear it unless it has agreed to keep it.
_Avoid_: cache, backup

**List text**:
A grocery list written out as plain text on the device it is shown on: the list's name, the items to buy in that device's view mode, then the items in the cart. It is shared or copied from the list's actions, includes the device's waiting changes, and never passes through the server.
_Avoid_: export, integration

### Plans

**Plan**:
A sequence of days holding meals, under a plan name, which yields a prep guide and macros and can supply items to a saved grocery list.
_Avoid_: week

**Plan name**:
What a plan is called. It's written by hand and can change at any time.

**Current plan**:
The plan picked by hand as the default for cooking and adding groceries to a list. There's never more than one, and since plans have no calendar dates, the date never decides it.
_Avoid_: active plan, this week's plan

**Meal**:
An entry in a day of a plan: a meal type, a number of servings, and a recipe or a placeholder. Meal type alone decides where it sits in the day.

**Meal type**:
The slot a meal takes in a day, such as breakfast or a post-workout shake, picked from one ordered list that all plans share. That list sets the order of meals everywhere, a rename applies everywhere, removing a type in use sends its meals to a different one, and the last type can't be removed.

**Placeholder**:
A meal that has a name in place of a recipe, because no recipe has been picked yet or because its recipe was deleted and it kept the name. It raises a warning and adds nothing to groceries or macros.
_Avoid_: missing recipe

**Incomplete day**:
A day of a plan with at least one placeholder or recipe with unknown macros. Those meals count as 0 in its macros, so the total is lower than what will be eaten. A day with no meals is not incomplete.

**Total servings**:
How much of a recipe a plan makes: the servings of all its meals using that recipe, added up. When the sum doesn't divide evenly by the recipe's serving count, there are leftovers, which raises a warning.

**Prep guide**:
The plan as seen while cooking: its recipes in cook order, one whole recipe at a time, each with total servings, ingredients scaled to match, and description.

**Cook order**:
The sequence of a plan's recipes in its prep guide. Each plan has its own, and recipes left out of it come after, A–Z.
_Avoid_: recipe order
