# Meal types

Meal types are the slots of a day, such as breakfast. One ordered list serves every plan and intake day, so a rename or a new order shows everywhere. Change it only when the user asks to.

- `meal-types reorder` takes every ID once, so list first and move only what was asked.
- To delete one that meals use, the meals need another type. Run `--dry-run`, tell the owner the name and how many meals move, and ask which type they go to. Then delete as [the skill](SKILL.md) says. The last meal type can't be deleted.
