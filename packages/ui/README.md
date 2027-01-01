# packages/ui

Shared widgets, colours and icons for the apps' screens: React and Tailwind 4, with light and dark themes and one main colour per app. The look was approved. [ADR 0002](../../docs/adr/0002-apps-share-libraries-from-packages.md) explains how apps depend on it. [The common UI guide](../../docs/ui-guide.md) says which widget to use for what, and how a screen should look and behave.

## See every widget

Run from `packages/`, after `mise trust mise.toml && mise install`:

| Task | Action |
| --- | --- |
| `mise run catalogue` | Print a local URL with every widget in every state. Edits show without a restart |
| `mise run catalogue:phone` | Open the same page to a phone over Tailscale. Ctrl-C stops it and releases the port |

The page switches between the light, dark and system themes, and between both apps' main colours. Hover and keyboard focus show on the widgets themselves.

Both commands pick an available port from 8660–8664. If all five are in use, stop a catalogue and try again. If a phone catalogue was killed, check `tailscale serve status` for its port and remove just that route with `tailscale serve --https=<port> off`.

## Use it in an app

1. Add `"@marekbleschke/ui": "file:<path to packages/ui>"` to the app's `dependencies`, and install the library's `peerDependencies` at their declared versions. Run `npm install`. The library's dropdown, popup and menu are built on Base UI, and its sortable list on dnd-kit. The app installs these peers but does not import Base UI or dnd-kit directly.
2. Import the styles after Tailwind, then set the app's main colour, light value first:

   ```css
   @import "tailwindcss";
   @import "@marekbleschke/ui/styles.css";

   @theme {
     --color-ui-main: light-dark(#973e16, #fe9e79);
     --color-ui-main-hover: light-dark(#7f2c00, #ffbca2);
     --color-ui-main-tint: light-dark(#ffece4, #31221d);
     --color-ui-on-main: light-dark(#fff, #20120d);
   }
   ```

   All four are required. The import removes Tailwind's own palette. Don't repeat `--color-*: initial` after it, because that would remove the library's colours too.
3. Keep the page's own layers below what opens over it: set `isolation: isolate` on the app's root element, and `position: relative` on `body`, which iOS Safari needs to dim the whole screen.
4. Make the app's React, Base UI and dnd-kit the only ones. Vite needs `resolve: { dedupe: ["react", "react-dom", "@base-ui/react", "@dnd-kit/core", "@dnd-kit/sortable"] }`. `tsconfig.json` needs `paths` for `react` and `react/*` that point at the app's own `node_modules/@types/react`, for `react-dom` at its `node_modules/@types/react-dom`, and for `@base-ui/react/*` and `@dnd-kit/*` at the same paths in its `node_modules`.
5. In the Dockerfile, copy `ui/package.json` from the `packages` context before `npm ci`, and `ui/src/` before the build. Keep the repository's layout so the path resolves.
6. Add `packages/ui/package.json` to the sources of the app's `web:deps` task.
7. Switch on the [lint rule](#lint-rule).

[Mera](../../apps/mera/) and [Ziva](../../apps/ziva/web/) are examples of steps 1 to 7.

```tsx
import { Button, CopyIcon, IconButton } from "@marekbleschke/ui";

<Button kind="main" type="submit">Save</Button>
<IconButton label={`Copy: ${bill.name}`} icon={<CopyIcon />} onClick={copy} />
```

The themes follow the system. An app can fix one by setting `color-scheme` on `:root`.

### Lint rule

It rejects raw controls, direct imports of Base UI and dnd-kit, and exceptions without a reason. [The guide](../../docs/ui-guide.md#the-lint-rule) shows how to write an exception. The app's `eslint.config.js` includes it:

```js
import { sharedWidgetsOnly } from "@marekbleschke/ui/lint";

export default tseslint.config(
  // ...
  sharedWidgetsOnly("error"),
);
```

[Mera's](../../apps/mera/eslint.config.js) and [Ziva's](../../apps/ziva/web/eslint.config.js) configs have it on.

### Numbers

`NumberField` and `EditableValue` work with numbers, and the app passes a `format` that reads and shows them in its language. There is one format per kind of number, such as amounts. An amount is a `NumberField` with an amount format and a unit. [The catalogue's formats](catalogue/formats.ts) show a Polish and an English one.

A field that is unmounted loses the text it kept, such as one that can't be read, in a popup that closes. To keep it, hold it in the app and pass `typed` with `onTyped`. `onTyped` gets the text as it is typed, and `undefined` when the field is left on a number it can read. Without both, the field keeps it itself.

### Values edited in a row

`EditableValue` hands over each changed value once, after Enter or when the field is left. A field left as it was opened hands over nothing, even when a newer value came in meanwhile. A press elsewhere leaves the field as it ends, just before its click, so that nothing moves away from under the pointer. The rest is up to the app:

- Show the new value at once, before it is saved, or the old one comes back.
- Keep the other values editable while one saves. Send the changes one after the other, and only the newest of those that wait for the same value.
- Drop the answer of a read that started before the one on the screen, or old data replaces newer.
- Keep a value whose save fails in its row, with a message in the row's `notes` and a way to correct it, send it again or give it up.
- Hold what would throw away a wrong text, such as a change of the month. `onWrong` tells when a field holds one.
- Switch the `MenuBar` off until every value is saved or given up. Do it in a layout effect: a tap on the menu first saves the open value, and its click follows at once.

Mera's [`saves.ts`](../../apps/mera/web/src/saves/saves.ts) is an example. Dropping the answer of an older read is in its [`reads.ts`](../../apps/mera/web/src/reads/reads.ts).

`disabled` is for a short while, such as until a failed save is settled: the value keeps the focus, and a field that is open stays open.

### Popups

A `Popup` is open while it is rendered. It is a sheet on phones and a centred dialog on wide screens.

```tsx
{editing && (
  <Popup title="Edit: Rent" closeLabel="Close" onClose={close} onSubmit={save}
    actions={<><Button kind="main" type="submit">Save</Button><Button onClick={close}>Cancel</Button></>}>
    <TextField label="Name" value={name} onChange={setName} error={nameError} />
  </Popup>
)}
```

- A press outside never closes it, so that a stray tap can't lose what was typed. There is no option for it.
- Closing it returns the focus to what opened it, unless that is a text field, because a phone's keyboard would open.
- It isn't sent while an `EditableValue` in it holds a wrong value.
- A widget inside that uses Escape itself calls `preventDefault()` on the key event, and the popup then stays open.
- An app that wants the browser's Back to close popups puts a `PopupOpened` around its screens. It is told when any popup opens, the `MonthPicker`'s included, how to close it, and when it is gone. Without it, popups and the browser's history don't know about each other. Mera's [`navigation.ts`](../../apps/mera/web/src/navigation/navigation.ts) is an example.
- To delete something, use `InlineDelete`, which asks on the spot. `InlineConfirm` does the same for other actions. For something larger, such as a whole plan, use `DeletePopup`.

### Screens and lists

A screen is a `PageShell`, with the app's `MenuBar` as its `menu`. The menu bar takes plain addresses and needs no router: pass a function that opens an address as `onNavigate`, such as React Router's `navigate`. Its `disabled` keeps the user on the screen, such as while a save runs.

```tsx
<PageShell title="Bills" menu={<MenuBar label="Screens" links={links} onNavigate={navigate} />}>
  <SummaryCard label="Left · March 2026" figure="£120.00" status={<StatusPill kind="ok">Complete</StatusPill>}
    actions={<IconButton kind="main" label="Add a bill" icon={<PlusIcon />} onClick={add} />} />
  <ListSection title="Fixed costs" total="£784.50">
    <SortableList ids={bills.map(({ id }) => id)} onReorder={saveOrder} texts={texts}>
      {bills.map((bill) => (
        <SortableRow key={bill.id} id={bill.id} gripLabel={`Move: ${bill.name}`} name={bill.name}
          openLabel={`Edit: ${bill.name}`} onOpen={() => edit(bill)} value={show(bill.amount)} />
      ))}
    </SortableList>
  </ListSection>
</PageShell>
```

- Every part of a `Row` is optional. A `value` or a `figure` of `null` is missing, and shows as a dash.
- `detail` is the muted line under the name. `detailMark` ends it with a small icon and a name, such as where money goes. The name is cut to one line, and `detail` is not.
- `onReorder` gets the new order and the rows that moved. Show that order at once, before it is saved, or the row jumps back.
- `onLift` says which row was just lifted, before any move: close what a row has open, so a tall row doesn't travel with the drag.
- Rows in a list's `group` move as one block. A `SortableRow` without a `gripLabel` can't be lifted, and only makes room for the others.
- `disabled` switches reordering off for a while, and keeps the grips and the focus. Where nothing can move at all, such as in a locked month, use a `List` with `Row`s.
- `texts` is what a screen reader says while a row moves.
- A row can't move from one list to another.

## Add or change a widget

1. Write it in `src/` and export it from `src/index.ts`.
   - Give it small, typed props, and no `className` or `style`. If an app needs another look, add it here as a named option.
   - Keep fixed text out, spoken labels included: the apps use different languages.
   - Use only `ui-` colours and sizes from `src/styles.css`. Name any new one the same way, so that it can't replace an app's.
   - Don't name an app. What differs between apps is passed in.
2. **Every new widget goes in the catalogue**, in every state: add it to `catalogue/examples.tsx`. Whole screens go in `catalogue/screens.tsx`, and show in frames. The type check fails while one is missing. Icons list themselves. Add a new colour to the list there too. Then add the widget to [the guide's table](../../docs/ui-guide.md#use-the-shared-widgets).
3. Test behaviour with Vitest beside the widget, and what needs a real browser with Playwright in `e2e/`, which runs against the catalogue.
4. Run `mise run check` in `packages/` and `mise run check:all` in every app. The library has no versions, so a change reaches them all at once.
