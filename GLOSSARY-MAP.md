# Glossary map

Each app has its own language. Read the glossary of the app you are working in; an app with several modules has one glossary per module, beside the module's code.

| Context | Glossary | ADRs |
| --- | --- | --- |
| ziva: meal prep (recipes, foods, plans, grocery lists) | [apps/ziva/internal/mealprep/GLOSSARY.md](apps/ziva/internal/mealprep/GLOSSARY.md) | [apps/ziva/docs/adr/](apps/ziva/docs/adr/) |
| ziva: intake (what was eaten each day) | [apps/ziva/internal/intake/GLOSSARY.md](apps/ziva/internal/intake/GLOSSARY.md) | [apps/ziva/docs/adr/](apps/ziva/docs/adr/) |
| mera: plans (FWN, Opłaty) | [apps/mera/internal/plans/GLOSSARY.md](apps/mera/internal/plans/GLOSSARY.md) | [apps/mera/docs/adr/](apps/mera/docs/adr/) |
| mera: ledger (Budżet, Salda, finished months) | [apps/mera/internal/ledger/GLOSSARY.md](apps/mera/internal/ledger/GLOSSARY.md) | [apps/mera/docs/adr/](apps/mera/docs/adr/) |

## Relationships

- **ziva intake → meal prep**: intake copies foods, recipes (with their macros per serving) and plans into intake entries and never changes them; both modules share meal prep's meal types.
- **mera ledger → plans**: Budżet's opłaty entry takes its planned amount from the opłaty due that month. Opłaty change nothing in Budżet's recorded amounts or in Salda.

Decisions that span apps go in [docs/adr/](docs/adr/) at the repo root.
