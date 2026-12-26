# Change the basic foods list

[`tools/catalog/basic_foods.json`](../tools/catalog/basic_foods.json) lists the basic foods: everyday foods with Polish names that the Catalog search puts first ([ADR 0012](adr/0012-basic-foods-come-from-a-list-in-the-repo.md), [glossary](../internal/mealprep/GLOSSARY.md)). The owner asks an agent to change it; this is how.

Everything runs from `apps/ziva/`, and needs a Catalog built with `mise run catalog:build` since basic foods were added. To leave the default one alone, pass `-- --db <copy>` to `catalog:basic` and `catalog:median`, and set `ZIVA_CHECK_CATALOG=<copy>` for `catalog:check`.

## An entry

```json
{"id": "marchew", "name": "Marchew", "also": ["marchewka", "marchewki"], "macros_from": "usda_sr_legacy:170393", "portions": {"szt": 61}}
```

| Field | Content |
| --- | --- |
| `id` | Permanent and unique: lowercase letters, digits and hyphens. Never change or reuse one: foods copied from the Catalog point at it. |
| `name` | What the user sees. The bare name is the raw or dry food; add ", gotowane", ", ugotowany" or ", pieczony" as its own entry when people weigh it cooked. |
| `also` | Other words it is found by: inflected forms that don't start like the name ("jaja", "marchewki"), synonyms, and broad words ("ser biały" on every twaróg). Search ignores case and diacritics and matches word beginnings, so "jabł" needs nothing. |
| `macros_from` | A USDA food, as `usda_sr_legacy:<id>`. |
| `macros` and `source` | Or its own `kcal`, `protein`, `carbs`, `fat`, with optional `fiber` and `alcohol`, per 100 g, and where they come from. |
| `per` | `"ml"` when its own macros are per 100 ml, as on Polish labels of milk and juice. Portions are then in ml. |
| `portions` | Grams of any of `szt`, `mała szt`, `duża szt`, `kromka`, `plaster`, `łyżeczka`, `łyżka`, `szklanka`, `kostka`. Only those that make sense for the food. |

**Order matters.** Foods that match a search equally well keep the list's order, so put the everyday kind first: "Mleko 2%" before the other milks, "Pierś z kurczaka" before the other cuts. A food whose name or `also` is exactly the search comes before all of them.

Dishes such as pierogi stay out. So do vague names ("Ser", "Mleko"): list the common kinds and give each the broad word in `also`.

## Macros

Never invent them. In this order:

1. **USDA SR Legacy**, which no longer changes. Find the food by its English name and check that it is the same thing: raw or cooked, with or without skin, not enriched or sweetened.

   ```sh
   sqlite3 "${XDG_DATA_HOME:-$HOME/.local/share}/ziva/catalog/catalog.sqlite" \
     "SELECT source_id, name, kcal_100g, protein_100g, carbs_100g, fat_100g FROM products
      WHERE source = 'usda_sr_legacy' AND name LIKE 'Carrots%'"
   ```

2. **A median of products sold in Poland**, for foods USDA lacks or has only in an American version (twaróg, kiełbasa, bread, flour):

   ```sh
   mise run catalog:median -- '^twarog( \w+)? chudy' --not 'serek|kanapk'
   ```

   Read the products it prints and narrow the patterns until every one is just that food, with nothing added. Use at least three. Copy the printed `macros` and `source`.

3. **A published source**, cited in `source` with its address, when there are too few products.

The list is refused when the calories don't roughly follow from the other macros. If that happens to a median, the products are too mixed: narrow the patterns.

## Portions

Use USDA's weights (`food_portion.csv` in the SR Legacy dump) where they fit Polish sizes. A US cup is 237 ml and a szklanka 250 ml, so multiply a cup by 1.06. Where USDA has none, or American sizes, use a usual Polish weight, such as the one on the package (a 250 g kostka of twaróg). A `kostka` is the whole block, or the square or cube for chocolate and sugar. Tell the owner which weights are estimates.

## Apply, check, install

```sh
mise run catalog:basic     # put the list in the existing Catalog; seconds, and a bad list changes nothing
mise run catalog:check     # run the fixed searches on it: the right food first, within 200 ms
mise run test:catalog      # the list's own rules
go test ./internal/mealprep/catalog   # the same searches without the full Catalog
```

The searches are in [`searches_test.go`](../internal/mealprep/catalog/searches_test.go). Add one when the owner reports a food that was hard to find.

Show the owner the changed foods in a table: name, origin, macros, portions. **Only after they agree**, put the Catalog in the live app. It needs no restart and is safe in a worktree:

```sh
mise run catalog:install
```

A food the user already has is a copy, so a changed list never alters it.
