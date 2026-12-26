# Migrations

Numbered SQL scripts that carry a Mera database from one schema version to the next. They're embedded in the `mera` binary, and `mera migrate` runs the ones a database hasn't had yet. Mera never runs them at startup.

`0000-baseline.sql` is the schema as it stood when numbered migrations began. The schema they lead to is `internal/platform/database/schema.sql`.

Read [the shared package's README](../../../packages/database/README.md#change-an-apps-schema) before adding one. It has the steps, the rules for a script and what the comparison with `schema.sql` can't see.
