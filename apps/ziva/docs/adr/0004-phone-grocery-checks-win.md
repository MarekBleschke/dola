# The phone's grocery checks win, without conflict detection

_"Phone" in this record is now called "device" (see the meal prep glossary)._

The server always accepts the grocery checks the phone sends. Each check applies to every entry behind its grocery item, ids that no longer exist are skipped, and the grocery list gets a new version. The phone no longer sends the version it last read, and there is no conflict response or dialog. When the same grocery item changed elsewhere in the meantime, the phone's check wins.

ziva has one user. Conflict detection guarded against a second person's changes, but in practice it raised conflicts against the phone's own writes: when the server saved the checks and the reply was lost, the phone sent them again with the old version and was told the list had changed elsewhere. Any rename or added item on another device raised the same dialog, although the checks would have applied cleanly. The dialog covered the grocery list in the shop and both of its choices needed the server, so a weak connection could leave the shopper unable to check anything. A rare wrong check is easy to fix; a blocked grocery list in the shop is not.

## Considered Options

- **Keep the version check, but rebase after a lost reply**: removes the false conflict from lost replies, but changes made elsewhere still raise a blocking dialog.
- **Newer change wins, by time per grocery item**: needs a change time per item and trusted clocks on every device, for a single user.

## Consequences

- Setting grocery checks is idempotent: sending the same checks twice is the same as sending them once, so a lost reply is resolved by sending again.
- A stale check can undo a newer change to the same grocery item. This includes adding a plan that unchecked the item because more is needed: a waiting check from the phone marks it checked again.
- The grocery list's version stays; it is no longer consulted when saving checks.
