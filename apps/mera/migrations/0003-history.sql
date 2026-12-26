-- The importer's tables start with its module's name. Nothing refers to the sign-offs
-- table: no view, trigger, index or foreign key.
ALTER TABLE cutover_sign_offs RENAME TO history_cutover_sign_offs;
