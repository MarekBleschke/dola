# The common UI guide

How to build a screen of any app from the shared widgets in [`packages/ui`](../packages/ui/README.md). The apps are one family: the same controls, spacing, popups and row behaviour, with one main colour each. The owner approved the look and these rules.

It holds for every screen built from the library. Every screen in Mera and Ziva uses the shared widgets. Mera's own parts are in [its screens guide](../apps/mera/docs/screens.md); Ziva keeps app-specific parts in the app, including its barcode scanner and Intake’s calorie ring and macro progress bars.

Where a rule doesn't fit an app, a line under it says so. A rule without one holds in every app.

## Use the shared widgets

1. Look for the widget in the table below, then in the catalogue: run `mise run catalogue` from `packages/`. It shows every widget in every state. Props are described in the widgets' types, and [the library's README](../packages/ui/README.md#use-it-in-an-app) has examples.
2. If no widget fits, [add one to the library](../packages/ui/README.md#add-or-change-a-widget) and its catalogue, or add an option to one that is there. Don't style a control in the app.
3. A widget that only makes sense in one app, such as Ziva's barcode scanner, stays in that app until a second app needs it. Build it from shared widgets and the library's `ui-` colours and sizes.

| For | Use |
| --- | --- |
| A whole screen, with its title | `PageShell` |
| Getting from screen to screen | `MenuBar` |
| Following a direct link between views within a screen | `NavigationLink` |
| Switching between panels in a screen | `Tabs` |
| The screen's main figure, its state and its + | `SummaryCard`, `StatusPill`, `IconButton` of the kind `main` |
| A group of rows | `ListSection` |
| Rows that keep their order | `List` with `Row`s |
| Rows the user can reorder | `SortableList` with `SortableRow`s |
| A number edited in its row | `EditableValue` |
| A row's value that opens a popup | `ValueButton` |
| Adding or editing something | `Popup` with a `TextField`, `TextArea`, `NumberField`, `Dropdown` or `Checkbox` |
| Choosing a month in a screen heading or form | `MonthPicker`, with `withArrows` in a heading to step from month to month, and a `clearLabel` where the month is optional |
| Keeping a search field in reach while a popup's results scroll | `PopupTop` |
| Ticking an item at the start of a row | `TickCircle` |
| Choosing several items from a short list | `ChipGroup` |
| Deleting | `InlineDelete`, or `DeletePopup` for something larger |
| An action other than deleting that asks first | `InlineConfirm` |
| An action | `IconButton`, or `Button` where it needs words |
| A lesser action among a row's small texts, such as under its value | `Button` of the kind `text` |
| Choosing one of a few on the spot, such as a month of a year | `Button`s with `isPressed` |
| A link in a text, such as to where an error can be fixed | `TextLink` |
| Several lesser actions | `Menu` |
| How something is going, an error, what needs attention but blocks nothing, an empty list | `Message` |
| An icon | one of the library's icons |

### The lint rule

`shared-ui/only-shared-widgets` rejects raw `<button>`, `<input>`, `<select>`, `<textarea>` and `<dialog>`, and direct imports of Base UI and dnd-kit. Mera and Ziva have it switched on.

An exception is for a control inside a widget that belongs to one app only. It needs a written reason, or lint fails:

```tsx
{/* eslint-disable-next-line shared-ui/only-shared-widgets -- Only a grocery row has a round tick */}
<input type="checkbox" aria-label={`${item.name} in the cart`} checked={checked} onChange={toggle} />
```

## Look

- **One main colour per app.** It carries selection, totals, the finished lock and main buttons, including those in popups. The library also marks section bars and moved rows with it. Don't use it for anything else.
- **Both themes in every app**, following the system. Check each screen in both.
- **Red is for problems and for deleting. Amber is for what needs attention but blocks nothing.** In a `StatusPill` these are `danger` and `caution`, and in a `Message` `error` and `caution`.
- **Sizes come from the library.** Rows are at least 48 px high, controls 40 px and icon buttons 38 px. In popups, controls are 44 px and icon buttons 40 px. An app's own widget uses the same sizes, such as `min-h-ui-control`, which grow in popups by themselves.
- **Common actions are icon buttons.** Use text where an icon would be a guess, such as Copy day.
- **Numbers** are right-aligned, with equal-width digits and grouped thousands. The grouping comes from the app's number format. A missing value is a dash: pass `null`, not 0 or an empty text.
- **Phone first.** No screen scrolls sideways at phone width. Adapt to wide screens through styles only.

## Layout

From top to bottom:

1. **Menu bar:** one-word labels on one line, with the current one filled.
   - Ziva: it replaces the home page and the back links. One is left: a recipe opened from a recipe book has a link back to that book under its title.
2. **Title**, then **what the screen is for:** the month and its lock, or the year on a yearly screen. A screen without a date has nothing here. Use the shared `MonthPicker` for the month, with its `withArrows` where the user goes from month to month. The lock is an icon button that is filled with the main colour once the month is finished. A finished month shows no control that edits, the + included.
   - Ziva: Intake keeps its week strip, and nothing has a lock.
3. **Summary card:** a label, one big figure, a note or a status pill, and a round +.
   - Ziva: for recipes and intake. A grocery list shows its count. The Groceries screen reports whether the browser keeps its offline copy, may clear it, or does not support a request to keep it.
4. **Sections:** tinted bars, not cards. A bar holds an uppercase title, notes and the total. Leave out an empty section.
   - Ziva: Intake shows empty meal types too, as each has its own +. Their totals go on a line under the title (`notesBelow`), so that every meal type looks the same.
5. **Rows:** a grip, the name with a muted line under it, the value with an optional second line, actions, then notes. The muted line can end with an icon and a name, which is cut to one line (`detailMark`). Rows have no pencil or bin icon, because tapping the name opens the popup that edits and deletes.
   - Ziva: a grocery row starts with its tick circle and amount. An intake entry copied from a recipe ends with a link to that recipe.

## Editing

- **Values read as text.** A tap turns one into a field. Enter or leaving the field saves it, and Escape undoes the edit.
  - Mera: a balance on Salda is the sum of its transactions, so a tap opens the popup "Saldo: {name}" with them, in a finished month too.
  - Mera: the charge on Opłaty is only text, as an opłata has one for each month it is paid, or one worked out from its weekly amount. They change in the popup.
- **Every number field of an app reads typed text by one rule**, and refuses what it can't read with an error, never a guess. What a field shows for a saved value reads back as the same value.
  - Ziva: commas that group thousands correctly are grouping, so `1,200` is 1200 and `1,234.5` is 1234.5. A group can't start with 0. Any other single comma without a period is a decimal comma, so `13,5` is 13.5 and `0,125` is 0.125. Anything else, such as `1,2,3`, is refused. Read every field with `readNumber` in `web/src/numbers.ts`, and check the field's own limits after it.
- **Values on a screen save by themselves**, with no Save button.
  - Ziva: each recipe Basics, Ingredients and Description popup has one Save for that section. Moving an ingredient changes the open draft and is saved with the rest of the section. A revision check prevents overwriting a recipe or food changed after its popup opened. The popup then keeps what was typed, says what happened and offers "Show the latest version". Only choosing that replaces what was typed. A recipe popup also keeps what was typed when the recipe was deleted meanwhile, and says so. Macros override the values calculated from ingredients only when all four values are filled in.
- **A wrong value keeps its field open**, with the error under it. The field is narrow, so keep the error short. While it is open, what would throw the text away or save another value over it is off, until the text is corrected or undone.
  - Mera: that is the month picker with its arrows and the lock on Budżet, the year buttons on FWN, and Budżet's suggestions. The menu bar isn't held by a wrong text, so leaving the screen drops it.
- **A changed value shows at once and is sent once.** Tapping something else saves it and still does what was tapped, so a save that runs doesn't switch the other controls off. A field nobody changed saves nothing.
  - Mera: the menu bar is the exception. It is off until every change is saved, so a tap on it with a changed amount open saves the amount, and a second tap leaves the screen. FWN's year buttons, the month picker with its arrows on Budżet, Salda and Opłaty, and the lock on Budżet and Salda work the same way, as they replace or lock everything on the screen.
- **A value that couldn't be saved stays in its row**, with what went wrong and what to do under it. The user checks it, sends it again, corrects it or gives it up. Until then the screen can't be left, because that would lose it.
  - Mera: on Budżet the amounts of different rows save side by side, so the other rows' amounts can still be changed and saved meanwhile. Adding, editing, moving and the suggestions wait for it, and the screen says so.
- **Any other change that couldn't be saved can be given up too**, once a check has shown that it wasn't saved. What was typed to add something stays in its popup, and a list goes back to the saved order.
- **Tapping a row's name opens its popup**, never an inline panel.
  - Ziva: a grocery item is edited in its row.
  - Mera: "Opłaty miesięczne" on Budżet has nothing to edit in a popup, so its name is a link to Opłaty for that month.
- **Adding goes through a popup** opened from the summary card's +.
  - Ziva: Intake has a + per meal type, and groceries have quick add.
  - Mera: a transaction belongs to one item, so "Dodaj transakcję" is in its "Saldo: {name}" popup on Salda. The form opens on top of it.
- **Deleting asks on the spot**, with a check and a ×. For a row, the question is in its popup, at the end of the buttons.
  - Ziva: grocery items go at once, with Undo. Deleting a plan, list or recipe asks in a `DeletePopup`.
- **In a locked month**, values stay readable and the editing controls disappear, the grips and the + included. Use a `List` with `Row`s, text values and no `onOpen`. A value may still open a popup that only shows how it adds up.
  - Ziva: nothing locks.

### Offline

Ziva keeps its PWA and offline contract:

- Every grocery-list action works from the device's saved copy. Changes show on the device at once, wait there, and are sent in the order they were made when the connection returns.
- Adding a plan or recipe to a grocery list can use its saved grocery contents, including while offline.
- Other screens keep their cached reads and need the server for edits.
- The offline status strip shows when the relevant data was last loaded and how many changes are waiting.

### Popups

Popups behave the same in every app:

- A popup is a sheet on phones and a centred dialog on wide screens.
- **Tapping outside never closes it**, so that a stray tap can't lose what was typed.
- One Save covers everything in it, values that read as text included. Cancel, × or Escape closes it without saving.
- A wrong value shows its error under its field. Where one message covers several fields, mark them with `error` set to `true` and put a `Message` after them.
- A short note says when a change applies, such as "from this month": the `hint` of its field.
  - Ziva: only where it matters, such as the daily goal.

## Back

The browser's Back and Forward go through the screens the user opened, each in the state its address holds.

- **Opening a screen adds a step**, from the menu or from a link in a text. The link of the current screen adds none.
- **Changing what a screen is for replaces the step**, such as another month or year, so Back returns to the previous screen and not to every month looked at. Going back to that screen shows the month it was left in.
- **Back saves a changed value in an open field first**, and stays on the screen until every change is saved, with a short message saying why. It doesn't leave by itself afterwards: the user presses Back again. A wrong text is dropped, as with the menu.
- **Back with a popup open closes it**, as its × does, and stays on the screen. Of two popups it closes the top one. The app does this with the library's `PopupOpened`.
- **Closing the tab, reloading or leaving the app** shows the browser's own warning while a change is unsaved, and never otherwise. What is typed in a popup doesn't count as a change yet.
- Ziva: not yet. Back leaves a screen whatever is open or unsaved in it.

## Reordering

Every list the user can reorder works the same, Ziva's plan days and recipe ingredients included.

- The grip lifts a row at once. Holding the row anywhere for 250 ms lifts it too.
- The lifted row gets an outline in the main colour, the others slide aside, and it flashes where it lands.
- A row moves only within its section, and the new order saves at once.
- The grip works from the keyboard: Space lifts and drops, the arrows move, Escape cancels.

## Words

- Text is short and concrete. Sections are nouns, such as "Fixed costs". Statuses are states, such as "Complete" or "Missing: Rent".
- Errors say what to do next, such as "Enter an amount, such as 12.50".
- Each app has one language: Ziva English, Mera Polish. Shared widgets hold no text, so the app passes it all in, spoken labels included.
- An icon button's spoken label names the item, such as "Edytuj: Czynsz" or "Delete: Rent". So do the labels of a row's name and grip.
