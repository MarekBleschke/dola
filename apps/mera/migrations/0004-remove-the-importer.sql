-- The Excel importer has run, and Mera no longer has it. Its tables go: nothing refers to
-- them, as the ledger keeps its own facts about the import.
DROP TABLE history_imports;
DROP TABLE history_cutover_sign_offs;
