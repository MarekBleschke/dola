---
status: accepted (for now)
---

# Every phone grocery change wins, field by field

_"Phone" in this record is now called "device" (see the meal prep glossary)._

Away from the home Mac the phone can't reach the server, and the grocery list is what's needed there. So every grocery list function on the phone works offline through waiting changes, not only checks and quick add. This extends [ADR 0004](0004-phone-grocery-checks-win.md) from checks to every grocery change. Each waiting change carries only what it changed. A list's changes are sent in the order they were made, and the server applies each one on top of the list as it is when it arrives, with no conflict detection. Changes to items or lists that no longer exist are skipped. A rename made offline and an amount changed on the Mac therefore both survive. ziva has one user, and a rare wrong change is easier to fix than a grocery list that's blocked in the shop.

## Considered Options

- **Whole-item or whole-list writes with revisions, as for plans and recipes**: every change made offline would come back as a conflict when a desktop edit happened in the meantime.
- **Keep editing online-only**: leaves the list read-and-check-only for the whole trip.

## Consequences

- A move records where items went (after a given item, at the top or at the bottom), not the whole order, so items added elsewhere keep their place.
- A list created offline has its own page and takes changes before the server knows it. Its creation is sent first, and the changes behind it follow.
- Adding a plan offline uses the phone's saved copy of that plan's groceries. The phone shows them merged into the list by name and unit, and a plan that needs more of a checked item unchecks it. On reconnect the list gets the items the phone showed, with their recipe shares, not the plan as it is by then. This is the copied-values rule of [ADR 0003](0003-grocery-lists-hold-copied-values.md) applied to the moment of adding. Adding a single recipe works the same way, from the saved copy of its groceries.
- Deleting a list offline deletes it on reconnect, whatever was added to it elsewhere.
- Apart from plan adds, the phone doesn't repeat the server's merging or parsing. Renames and quick adds show as typed until the server has them.
- A refused change is kept with its reason until dismissed. It is never sent again and doesn't hold up the changes after it.
