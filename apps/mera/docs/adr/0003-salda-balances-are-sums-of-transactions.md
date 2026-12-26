# Salda's balances are sums of transactions

Until now the owner typed each balance once a month, and Mera compared it with the one it expected from Budżet's contributions and the skarbonki's balance changes. That gave a balance two sources, and a change other than those had no record. Every balance in Salda will instead be the sum of its transactions, and a transaction the only way to change one. This replaces the expected and observed balances of [ADR 0001](0001-skarbonki-and-holdings.md). Skarbonki, what backs them and their coverage stay as they are.

The owner can still give the balance an item should have. Mera then records the difference as a transaction, which takes the place of the reconciliation difference.

## Considered options

- **Keep typed balances beside transactions.** This keeps the comparison with the bank, but also two ways to change a balance.
- **Let a set amount hold**, by recalculating its transaction when others change. History would then change by itself.
- **A permanent history**, corrected only by opposite transactions. In a household's ledger it would fill with typos and their reversals. Transactions can be edited and deleted while their month is open.
- **Keep a contribution's transaction apart from Budżet's recorded amount.** There would be two answers to what actually happened. They are one amount, editable in both places.

## Consequences

- Each month's balance builds on the one before. So months are finished in order, only the latest finished month can be reopened, and nothing that moves a balance can change before a finished month.
- Every balance carries forward, so a missing one no longer shows that the owner forgot to compare it with the bank. Finishing a month lists the balances that weren't checked, but doesn't require it.
- The typed balances are converted once: the first becomes an opening transaction, and every later difference a transaction of its own. The balances stay the same, but the conversion can't be undone except from a backup.
- Money taken from a skarbonka also leaves an account. Mera offers to record both together, but doesn't require it.
