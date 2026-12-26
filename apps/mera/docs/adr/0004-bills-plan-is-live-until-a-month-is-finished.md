# Budżet's amount for opłaty is live until a month is finished

Budżet gets a built-in entry, "Opłaty miesięczne", whose planned and recorded amount are both what the opłaty charge in that month. The owner uses Wydatki as estimates, so the entry counts as it is, and nobody enters or confirms it. Opłaty is one current list without a history, so a change to it would also change the amount of months long past. The amount is therefore worked out from the list while a month is open, and stored when the month is finished. Reopening the month makes it follow the list again.

The entry counts every opłata, also one paid from a skarbonka. The account or skarbonka of an opłata is for the owner's information only: it changes no balance in Salda and nothing in Budżet.

## Considered options

- **Dated versions of every opłata**, as budget entries have dated rules. Each month would keep its own list, but every edit would have to say from which month it applies, for a list the owner wants to keep simple.
- **A recorded amount that the owner enters**, as for every other entry. Budżet would show what was really paid, but the owner would have to enter it every month, and a month would wait for it, for a precision that an estimate doesn't need.
- **A live amount in every month.** This needs nothing stored, but raising the rent in June would rewrite the finished January to May.
- **Copying the amount into an ordinary entry.** Budżet would stay unaware of Opłaty, and the owner would have to copy it again after each change.
- **Leaving out opłaty paid from a skarbonka**, because the contribution to it is already in Budżet. The entry would then differ from the total on Opłaty, and an information-only link would change the budget.

## Consequences

- When a real payment differs, the owner corrects that month's charge in Opłaty. The same month of other years follows it. A weekly opłata has one amount for all its months, so one month of it can't be corrected.
- The opłaty count from the first day of a month, so a month without any income yet shows a negative "pozostaje".
- An open month from the past shows today's opłaty, not those of that time.
- An owner who budgets both the contribution to a skarbonka and the opłaty paid from it sees that money in both sections of Budżet.
- The ledger reads what is due through a port of its own, and never the list itself.
