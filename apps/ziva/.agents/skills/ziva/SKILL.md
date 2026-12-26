---
name: ziva
description: Find, inspect, create, and edit recipes, and search foods in the user's Ziva library through ziva-cli.
---

# Ziva recipes

Use `ziva-cli` when the user asks to find, inspect, or save a recipe in Ziva, or look up an ingredient for a recipe. The CLI returns JSON.

## Find the recipe

Run a name lookup with a few useful words.

```sh
ziva-cli recipes list --name "lentil soup"
```

The search checks every recipe. Each query word must start a word in the recipe name, and the words can appear in any order. It ignores case and common Latin diacritics, so `plat ows` can find `Płatki owsiane`. The JSON array includes every match, including recipes with the same name. Each candidate has an `id`.

If more than one candidate could be the recipe the user means, ask which one using its exact name and ID. Do not pick the first result or infer the target from its position in the list. If there are no candidates, try another useful name fragment or ask the user for more detail.

## Read the recipe

Once one candidate clearly fits, read that recipe by ID.

```sh
ziva-cli recipes get 42
```

Use the returned recipe document as the source for its ingredients, servings, tags, description, and revision. The ID and revision identify the exact recipe version that was read.

## Search for a food

When the user asks to look up an ingredient, search the food library and Catalog through Ziva.

```sh
ziva-cli foods search "rolled oats"
```

The command returns the food-search API response as JSON. Each result has a `source` tag. For `source: "food"`, use `food.id` to identify the owner's food. For `source: "catalog"`, use `product.key` to identify the Catalog product. A Catalog product is read-only and becomes an owner's food when a recipe or intake entry uses it.

Check `catalogInstalled` when interpreting an empty search. `false` means Ziva has no Catalog installed and searched only the owner's foods. `true` means Catalog search was available, even if there were no matches. Use each result's source-specific identifier and keep the API's search result intact.

## Create and verify a recipe

A clear request to add a recipe authorizes saving it. Ask if details needed to write the intended recipe are missing. Use the same workflow when an import skill supplies a prepared draft and the user requested the import.

1. Prepare one JSON object using Ziva's `RecipeDraft`. Include the name, serving count, and ingredient rows in order. Ingredient amounts cover the whole recipe. To explicitly leave an ingredient unlinked, set `"uncounted": true` and omit `foodId`, `catalogKey`, and `newFood`. This prevents a remembered link from being applied. For source nutrition or a user-supplied override, use one `macroOverride` with `calories` (kcal), `protein`, `carbs`, and `fat` (grams) for one serving. Supply all four values together or omit the override. See the [create examples](create-examples.md) for complete drafts.
2. Run `ziva-cli recipes list --name "Proposed name"` before saving. Keep the candidate IDs for comparison if the write outcome becomes uncertain. If an existing recipe shares the proposed name (ignoring case and surrounding whitespace), ask whether to edit or make another recipe unless the user already asked for a separate recipe. Include matching names and IDs. A search result can also be a partial match, so check the returned names.
3. Save once with `ziva-cli recipes create < draft.json`. Read the ID from the returned document and run `ziva-cli recipes get ID`. Use the draft comparison below to verify what Ziva saved. Report the verified result and ID in the requesting chat. If verification fails or shows a difference, report what could be verified and what differs.
4. If the save times out, the response is lost, or the CLI otherwise cannot tell whether it committed, look up the name again before considering a retry. Compare the candidate IDs with the pre-save lookup and read new likely matches by ID. Apply the same draft comparison to each new candidate. If exactly one new recipe matches the draft, report it as the verified result. If the lookup is unavailable, the match is ambiguous, or there is still no confirmed result, explain what you found and ask the user before sending another create. If the server explicitly rejects the draft, use the JSON on standard error to report or resolve the validation problem before attempting a corrected save.

### Compare a saved recipe with its draft

Trim surrounding whitespace in the draft recipe name and each ingredient name and unit before comparing them. Compare the serving count, ingredient amounts and order, intended food links, macro override, and any supplied description. The Description keeps its whitespace.

If the draft supplies tags, trim each one and drop empty tags and case-insensitive duplicates. Keep the first nonempty spelling and its order. If the draft supplies a numeric `variantGroupId`, compare it to `variantGroup.id`. A supplied `null` should save with `variantGroup: null`.

## Edit a recipe

A clear edit request authorizes the save. Resolve the target by name and ID, read its full document, and use the revision from that read. Ask when the intended recipe or change is unclear.

Pass only the requested fields as a JSON object on standard input.

```sh
ziva-cli recipes edit --revision 3 42 <<'JSON'
{"name":"Weeknight lentil soup"}
JSON
```

Fields you can change are `name`, `servings`, `tags`, `macroOverride`, `ingredients`, `description`, and `variantGroupId`. Omit fields that should keep their values. A supplied field replaces its full value. To clear a Description, send `"description":""`. Use `[]` to clear tags or ingredients and `null` to clear the macro override or variant group. A macro override supplies all four per-serving values as `calories`, `protein`, `carbs`, and `fat`. When replacing ingredients, keep rows in the intended order. Use `foodId` for an existing food link and `uncounted:true` for a row that should stay unlinked.

A stale save exits with an error and returns a JSON object on standard output with `code: "revision_conflict"`, `status: 409`, the recipe ID, and the expected revision. It includes `currentRevision` when the conflict was detected during the read. Read the latest recipe, explain what changed and how the requested edit would apply to it, and discuss the revised edit with the user before saving again.

After a successful save, run `recipes get` with the same ID. Apply the draft comparison to the requested fields and report the recipe name, ID, and verified change in chat.

The server address comes from `ZIVA_BASE_URL` or the global `--base-url` option. If the command is missing or cannot reach Ziva, use the repository's `apps/ziva/docs/agent-cli.md` setup guide or ask the owner to check the agent's CLI installation and server address.
