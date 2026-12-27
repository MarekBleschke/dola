# Recipe create examples

These sample requests and lookup results use fictional recipes and IDs.

## Clear add

“Add Apple granola for two servings with 140 g oats and 200 g apples. Keep both ingredients unlinked. Per serving, use 321.5 kcal, 9 g protein, 42 g carbs, and 12.5 g fat.”

The name lookup returns no same-name recipe. The request authorizes one create using this draft.

```json
{
  "name": "Apple granola",
  "servings": 2,
  "ingredients": [
    {"amount": 140, "unit": "g", "name": "Oats", "uncounted": true},
    {"amount": 200, "unit": "g", "name": "Apples", "uncounted": true}
  ],
  "macroOverride": {"calories": 321.5, "protein": 9, "carbs": 42, "fat": 12.5}
}
```

If create returns ID 41, read it with `ziva-cli recipes get 41`. Confirm that both rows are unlinked and that the serving count and four per-serving values match. Reply in the requesting chat with the recipe name, ID, and verified result.

## Same-name recipe

The same add request returns an existing Apple granola, ID 17. Ask “Should I edit Apple granola (ID 17) or create a separate recipe?” Wait for the answer before sending a write. If the user already said “Make a separate Apple granola recipe,” proceed with the create and verify the returned ID.

## Uncertain create response

“Add Carrot dip with 300 g carrots for four servings. I don't want the carrots linked.”

```json
{
  "name": "Carrot dip",
  "servings": 4,
  "ingredients": [
    {"amount": 300, "unit": "g", "name": "Carrots", "uncounted": true}
  ]
}
```

Suppose the first lookup found no match and the create then failed with `outcome_unknown`. Look up Carrot dip again. If it finds one new candidate with ID 52, read ID 52 and compare the saved draft fields. If they match, report that Carrot dip was saved and verified as ID 52, with no second create. If there are multiple possible matches or the lookup leaves the outcome unclear, explain the uncertainty and ask before attempting another save.
