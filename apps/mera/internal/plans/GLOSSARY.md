# Plans

Mera's plans module: the yearly plan for irregular expenses, and the recurring bills with what each month's payments come to. Budżet, skarbonki and balances are the [ledger's](../ledger/GLOSSARY.md) language; plans work out suggestions from them and never change them.

## Language

**Fundusz Wydatków Nieregularnych (FWN)** — A fund for irregular expenses, including recurring expenses outside the monthly routine and one-off expenses. Its money is held in one skarbonka.

**FWN plan**:
The expected recurring and one-off FWN expenses for a calendar year.

**FWN expense**:
A named expense in an FWN plan: recurring, with an annual cost, or one-off, with a cost in that year. A recurring expense copied into a new year is a separate expense.

**Opłaty miesięczne** — One current list of recurring bills and subscriptions, with the charges due in each calendar month. It keeps no history: a change applies to every month. Budżet's [opłaty entry](../ledger/GLOSSARY.md) takes its amount from it.

**Opłata**:
A recurring bill or subscription in Opłaty miesięczne, with its expected charge in each calendar month it is paid, its payment method, and optionally the account or skarbonka it is paid from. That link is for information only: an opłata never changes a balance in Salda.
_Avoid_: Rachunek, recurring bill

**Weekly opłata**:
An opłata paid every week, on the same weekday, in some or all calendar months. Its charge in a month is its weekly amount times the number of those weekdays in the month. Every other opłata is monthly.

**Weekly amount**:
What a weekly opłata costs each time, the same in all its months.
_Avoid_: Weekly rate, which is Budżet's

**Payment day**:
The day an opłata is paid: a weekday for a weekly one, and optionally a day of the month for a monthly one. In a month without that day it is the month's last day. It is for information only and never marks anything as paid.
_Avoid_: Payday, which is Budżet's

**Payment method**:
How an opłata is paid: by a manual transfer the user makes, or automatically (standing order, direct debit or card).

**Amount due**:
The sum of the charges of all opłaty in one calendar month, whatever they are paid from. The app calls it "Do zapłaty".
_Avoid_: Monthly cost

**Monthly average**:
The charges of all opłaty in the calendar year of the month looked at, spread evenly over twelve months. It is shown for comparison and is never the amount to pay.
_Avoid_: Monthly provision, rezerwa miesięczna
