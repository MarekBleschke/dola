# Foods

Use `foods search` to look up an ingredient in the owner's food library and in the Catalog.

Each result has a `source`:

- `food`: one of the owner's foods. Its ID is `food.id`, which an ingredient takes as `foodId`.
- `catalog`: a read-only Catalog product. Its key is `product.key`, which an ingredient takes as `catalogKey`. It becomes one of the owner's foods once a recipe or intake entry uses it.

When a search finds nothing, check `catalogInstalled`. `false` means that only the owner's foods were searched.
