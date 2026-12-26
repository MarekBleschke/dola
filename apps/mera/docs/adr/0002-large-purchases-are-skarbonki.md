# Save for large purchases in skarbonki, not in a separate FWD plan

FWD tracks the same money twice: as the balance of the FWD skarbonka in Salda, and as an amount set aside for each FWD item, which the owner updates by hand. Nothing checks that the two agree. Each large purchase will instead be a skarbonka of its own, with an optional target amount, target month and note, and the FWD plan will be removed. What is set aside for a purchase is then the skarbonka's balance, and buying it is a balance change.

FWN stays a plan. It is one shared pot with a yearly list of costs, not a set of separate savings goals.

## Considered options

- **Link FWD items to Salda.** Buying an item would record a withdrawal from the FWD skarbonka. This keeps two amounts to hold in step, and adds a link between the plans and the ledger.
- **One FWD skarbonka with a target.** This loses how much is saved for each purchase.
- **One budget entry shared between several skarbonki**, by splitting it or by transfers. Each skarbonka has its own budget entry instead. That needs nothing new, and suits saving for about five things at once.
- **Migrate the FWD items automatically.** Mera has no link between the FWD list and the FWD skarbonka, and doesn't know which accounts back each item. The owner moves them by hand while both exist, and a later release removes FWD.

## Consequences

- Targets belong to the whole skarbonka, not to a month, so finished months show only balances.
- There is no list of purchases made. A skarbonka is deleted from the month after its purchase and stays in the earlier months. The purchases listed in FWD are deleted with it.
