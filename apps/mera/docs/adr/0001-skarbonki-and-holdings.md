# Track skarbonki across accounts and lokaty

[ADR 0002](0002-large-purchases-are-skarbonki.md) replaces the FWD plan described here with a skarbonka for each purchase. [ADR 0003](0003-salda-balances-are-sums-of-transactions.md) replaces how the month-end review works out balances.

The current Salda design links a fund to one account. The household sometimes keeps money for several purposes in one account or money for one purpose across an account and a lokata. Salda will record one monthly amount per skarbonka and link it to the holdings that back it, so the household can check coverage without tracking the exact split.

## Salda

- **Konta i lokaty** shows the name and full balance of each account and lokata. They are never assigned to another holding; only skarbonki link to them.
- **Skarbonki** shows one amount per purpose, including FWN and FWD. Changes to the backing accounts or lokaty apply from the selected month onward and preserve the links in earlier months.
- **Gotówka** shows the name and amount of each cash holding.
- **Inwestycje i emerytura** shows the name and current value of each investment or retirement holding.
- **Majątek trwały** shows the name, latest valuation, and valuation date. The valuation carries forward until revised.
- **Zobowiązania** shows the name and positive outstanding amount of each debt.

**Majątek netto** counts the full balances and valuations of the assets once and subtracts outstanding debts. A skarbonka describes part of those balances.

## Month-end review

The recorded amount in Budżet is a contribution for that month. Salda starts with the latest confirmed skarbonka balance, and adds subsequent recorded contributions and balance changes. The FWN and FWD plans have no effect on it: an FWD purchase leaves the FWD skarbonka's expected balance unchanged, and the user records the withdrawal as a balance change in Salda, or through the observed balance. For a manually tracked skarbonka, Salda offers the previous amount. The user can adjust the resulting balance before finishing the month.

Coverage checks all skarbonki together using each observed holding balance once and only for the skarbonki linked to that holding. Salda shows **bez przypisania** for spare money and **brakuje** when the links cannot cover the skarbonki. Both can occur when spare money is held somewhere that a short skarbonka cannot draw from.

**Zamknij miesiąc** confirms the reviewed skarbonka amounts together. Finishing requires the month-end amounts and explicit acknowledgement of any coverage shortage. The finished month still shows the shortage.
