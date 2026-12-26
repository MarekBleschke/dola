# Ledger

Mera's ledger module: Budżet, Salda and finishing a month. FWN and Opłaty are [plans'](../plans/GLOSSARY.md) language.

## Language

**Ledger**:
The month-by-month record of the budget and of what the household owns and owes.

**Entry type**:
What a budget entry is in a given month: income, an expense or a contribution. It is worked out from where the month's amount goes, never stored, so it can differ from month to month. The app calls it "Typ".
_Avoid_: Direction, which says only whether an entry brings money in or takes it out; kind, which says whether it is fixed or variable

**Income**:
The type of a budget entry that brings money in. The app calls it "Wpływ".

**Expense**:
The type of a budget entry that takes money out without moving it to an item of Salda. The app calls it "Wydatek".

**Contribution**:
An amount that a budget entry moves in a month to an item of Salda: a skarbonka or any other item that isn't a debt. Once recorded, it is a transaction of that item, and changing either changes both. An entry whose amount in a month goes to such an item has the entry type contribution in that month, even while nothing is recorded. The app calls the type "Wpłata na saldo" and the amount "wpłata".
_Avoid_: Skarbonka contribution

**Fixed budget entry**

A budget entry with a recurring default for its monthly planned amount.

**Cadence**:
How often a fixed budget entry's default recurs: monthly or weekly.
_Avoid_: Frequency, period

**Weekly rate**:
The default of a weekly fixed budget entry for each payday. The month's planned amount is the weekly rate times the number of paydays in that month.

**Payday**:
The weekday on which a weekly fixed budget entry recurs.

**Variable budget entry**

A budget entry whose monthly amount is entered manually.

**Opłaty entry**:
The one built-in budget entry, "Opłaty miesięczne". It is always an expense, and both its planned and its recorded amount are the [amount due](../plans/GLOSSARY.md) in opłaty that month: an estimate that counts as final, which the user never enters. In a finished month it keeps the amount it had when the month was finished.

**Planned amount**

The amount intended for a budget entry in a given month.

**Recorded amount**

The amount entered or confirmed as what actually happened for a budget entry in a given month. The opłaty entry is the exception: its recorded amount is worked out.

**Monthly snapshot**

The set of balances and valuations for what the household owned and owed as of the last day of a calendar month.

**Skarbonka**:
A named amount of money set aside for a purpose and backed by one or more bank accounts or term deposits. The amount is tracked for the whole skarbonka across those places.
_Avoid_: Virtual account

**Target amount**:
How much a skarbonka is meant to reach. Optional, and the same in every month.
_Avoid_: Goal, limit

**Target month**:
The month by whose end a skarbonka is meant to reach its target amount. Optional, and the same in every month.
_Avoid_: Purchase month, deadline

**Suggested contribution**:
How much to add to a skarbonka this month so that it reaches its target amount by its target month: what was missing before this month's transactions, spread evenly over the months left through the target month. Once the target month has passed, everything still missing. Only a skarbonka with both a target amount and a target month has one.

**Balance**:
What an item of Salda holds, is worth or owes: the sum of its transactions. It changes only through them.
_Avoid_: Observed balance, expected balance

**Transaction**:
A dated amount that raises or lowers the balance of one item of Salda. The app calls it "Transakcja".
_Avoid_: Balance change, zmiana salda, correction

**Set amount**:
A way to record a transaction by giving the balance the item should have. The transaction holds the difference, and stays the same when other transactions change later.

**Opening transaction**:
The first transaction of an item, holding the balance it starts with, which can be zero. An item has no balance before it.

**Transfer**:
Two transactions that move one amount between two items, and are changed and deleted together. It joins two skarbonki that accounts or deposits back, or two items that count in net worth. A transfer to a debt repays it. The app calls it "Przelew".

**Pair**:
Two transactions of two items that are one change, with the same day and description, and are changed and deleted together. It is a transfer, or a skarbonka's deposit or withdrawal that is also recorded on an account or deposit that backs it. The app calls the second one "Także na koncie".

**Checked balance**:
A balance the user has confirmed for a month by setting its amount. It stops being checked when the balance changes, for as long as it differs from the amount that was set.

**Skarbonka coverage**:
The extent to which account and deposit balances can cover all skarbonki at month-end, using each balance once and only for skarbonki linked to it.

**Finished month**:
A month whose recorded budget and monthly snapshot are complete and whose completion the user has confirmed.

**Excel history**:
The months the owner kept in Excel workbooks before switching to Mera, imported once and kept as they were.

**Imported budget entry**:
A budget entry from the Excel history. It counts only in the months it was imported for. The API calls it historical.

**Excel totals**:
The totals of Salda that the Excel history has for a month. A month with them and no item values shows only those totals, which the API calls historical totals only.

**Entry balance**:
The balance a budget entry's amounts go to, set from a given month onward. Changing it also moves that month's recorded amount. Amounts recorded in other months stay where they went, and still name that balance. The ledger's code and API call it the destination.
_Avoid_: Balance for new contributions, balance of the recorded contribution

**Net worth**

The value of the household's assets less its outstanding liabilities, expressed in PLN for a monthly snapshot.
