# Foods are copied out of a read-only Catalog

Product data (macros per 100 g or 100 ml, barcodes) comes from a Catalog built from Open Food Facts and USDA FoodData Central. The Catalog is a separate, read-only SQLite file that ziva only searches. When a product is used, ziva copies it into its own database as a Food, and from then on that Food is the user's to edit. The full Catalog is about 1.5 GB, which is too big to treat as ziva data or include in its backups, and a lookup has to answer without depending on a third-party service.

## Considered Options

- **Import the Catalog into ziva's database**: makes the database and its backups 1.5 GB, and every Catalog rebuild becomes a migration of user data.
- **Look products up through the Open Food Facts web API**: no local file, but scanning then depends on an outside service and its rate limits, there is no USDA data, and name search is worse.

## Consequences

- Rebuilding or replacing the Catalog never changes a Food that already exists. A Food is not refreshed from the Catalog.
- ziva's own database stays the only source of truth for user data (ADR 0001). The Catalog is reference data that can be rebuilt at any time and is not backed up.
- Foods the user creates by hand live alongside copied ones, with nothing in the Catalog behind them.
