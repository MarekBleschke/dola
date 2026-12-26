# Basic foods come from a list in the repo

Neither Catalog source has usable plain foods in Polish. Open Food Facts is made of scanned packages, so "marchew" finds juices and "jajko" finds sandwiches, and USDA has reliable generic foods, but only in English. We keep a list of a few hundred basic foods in the repo, with Polish names, word forms and portions. The Catalog build adds it after the downloaded sources, and search puts basic foods first, then products sold in Poland, then the rest.

## Considered Options

- **Better ranking only**: nothing to maintain, but no ranking finds a plain food the sources lack or name in English.
- **Translate all of USDA's generic foods**: covers thousands of foods, but most are American or too specific ("Egg, whole, raw, frozen, salted, pasteurized") and would crowd the results again.
- **Ship them as the user's own foods**: they would fill the Food library with foods never eaten, and an update to the list would either overwrite the user's edits or never arrive.

## Consequences

- Downloading newer sources never changes the list. An entry either names a USDA food, whose macros are read at build time, or holds fixed macros with a note of where they came from. For Polish foods USDA lacks, that is usually the median of several matching products.
- The build fails when an entry names a USDA food that is gone, rather than dropping the basic food.
- Each entry has an id that never changes or gets reused, because foods copied from it are recognised by it. As with any product, a change to the list never reaches a food already copied ([ADR 0007](0007-foods-copied-from-a-read-only-catalog.md)).
- Word forms are listed per entry, so there is no Polish stemmer. Branded products are still found only by the words in their names.
