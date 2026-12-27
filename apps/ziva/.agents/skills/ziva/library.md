# Recipe books and variant groups

A recipe book (`books`) is a collection made by hand: a recipe can be in several, and filing changes nothing about the recipe. A variant group (`variant-groups`) holds versions of one dish: a recipe is in at most one, so adding it to a group moves it from any other. A book can hold a whole group, and then has whichever recipes the group has.

- List before you create: a name already in use answers `name_taken`. Use that record if it is the one meant, else ask for another name.
- Find recipes with `recipes list`, whose rows name each recipe's variant group. `books get` names a book's contents by ID.
- Before moving a recipe that is already in another variant group, tell the user which one it leaves.

## Delete

Follow the delete rules in [the skill](SKILL.md). Deleting a book keeps its recipes and groups. Deleting a variant group also needs the owner's choice between keeping its recipes, standing alone, and deleting them: run `--dry-run`, tell them the recipes, the plans and the number of meals that would become placeholders, and ask. Never choose for them.
