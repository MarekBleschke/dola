# Grocery lists hold copied values, with no references to plans or recipes

A saved grocery list holds copied values each time a plan is added: ingredient names, amounts, units and recipe shares, including copied recipe and plan names as provenance. Entries and shares have no references back to plans or recipes, so changing, renaming or deleting a source cannot change a shop already in progress. Unlike a meal's live recipe reference (see [ADR 0001](0001-sqlite-single-source-of-truth.md)), a grocery list must remain independent of its sources.

## Considered Options

- **Compute the list from the plan each time**: edits to a plan or recipe silently change a list the shopper may already be using.
- **Copy values but retain references to plans and recipes**: deletion would require restrictions or dangling-link rules, even though shopping needs no live source record.

## Consequences

- Copies are editable: shoppers can change any grocery item's name, amount and unit or remove it, regardless of how it was added. Changing an amount scales the copied recipe shares; it never changes a source recipe or plan.
- Copied plan names on shares are provenance, not links. Renaming a source plan or recipe does not rename these copies.
- A list cannot refresh from its sources. Adding a plan takes a fresh copy and adds entries; adding the same plan again is allowed and adds its amounts again.
- Recipes are known on a list by copied name, so recipes with the same name share a By recipe heading, including when they came from different plans.
