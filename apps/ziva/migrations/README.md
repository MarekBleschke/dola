# Migrations

Numbered SQL scripts that carry a ziva database from one schema version to the next. They're embedded in the ziva binary, and `ziva migrate` runs the ones a database hasn't had yet. ziva never runs them at startup.

`0000-baseline.sql` is the schema as it stood when numbered migrations began. The schema they lead to is `internal/platform/database/schema.sql`.

Read [the shared package's README](../../../packages/database/README.md#change-an-apps-schema) before adding one. It has the steps, the rules for a script and what the comparison with `schema.sql` can't see.
