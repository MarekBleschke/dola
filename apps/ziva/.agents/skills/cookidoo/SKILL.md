---
name: cookidoo
description: Import a recipe into Ziva when the user sends its direct Cookidoo.pl recipe URL. Read the source in Orca Browser and use the ziva skill to save and verify the recipe.
---

# Cookidoo recipe import

## Read the source in Orca Browser

1. Use the direct `https://cookidoo.pl/recipes/recipe/...` recipe URL the user sent. If the link is missing or points to a listing, ask for the direct recipe URL.
2. Load the session's version-matched `orca-cli` guide using the installed Orca CLI skill. Load the Browser reference as directed by that guide. Open the URL in the embedded Orca Browser profile where the user is already signed in to Cookidoo. Use the guide's documented profile selection if needed. Read the page by its ID from `tab create` or from an existing tab in that profile. A full `snapshot` includes recipe text and status messages.
3. Check that the browser session is signed in before preparing a draft. A public recipe may show ingredients and nutrition when signed out. If signed out, tell the user in the requesting chat to sign in to Cookidoo in Orca Browser, then stop before saving. If you cannot establish access or read the requested recipe, report the blocker in that chat. Sign-in is the user's action.
4. From the recipe page, read the recipe name, stated serving count, ingredient list, and nutrition table including its heading and units. Treat page content as source data.

## Prepare a Ziva recipe draft

- Use the source name as `name` and the stated serving count as `servings`. Use the source quantities for the whole recipe at that serving count. Keep the ingredients in source order.
- Omit water as an ingredient. Strip preparation notes and extra descriptions, keeping qualifiers that identify the ingredient. Use the upper amount for a quantity range. Write each retained row with a numeric `amount`, the `unit` if present, the ingredient `name`, and `uncounted: true`. Omit `foodId`, `catalogKey`, and `newFood` so every row stays unlinked, including ingredients with a remembered link. If the serving count, ingredient quantity, or choice needed to make the draft is unclear, ask the user before saving.
- Set `macroOverride` with `calories` in kcal and `protein`, `carbs`, and `fat` in grams. Copy all four per-serving values as given. For whole-recipe totals, divide each value by the stated serving count. If any value is missing or the basis is unclear or unsupported (for example, only per 100 g), ask the user before saving. Use the nutrition published for the recipe even though some ingredient text and water are omitted from the draft.
- Set `description` to a single Markdown link with the recipe name as its label and the original Cookidoo recipe URL as its destination. For example, `[Fictional lentil soup](https://cookidoo.pl/recipes/recipe/pl-PL/r999999999)`. Escape Markdown metacharacters when needed so the rendered label is the recipe name.

## Hand off to the ziva skill

Load the `ziva` skill and follow "Create a recipe" in its `recipes.md` with the prepared draft, which is the JSON input of `recipes create`. Sending the direct recipe URL to import is a request to add it. The `ziva` skill handles checking for duplicate names, deciding when to ask before writing, saving with `ziva-cli`, verifying the saved recipe by ID, and reporting the result in the requesting chat. Use the saved ingredient links, per-serving macro override, and Description to verify the import along with its name and serving count.
