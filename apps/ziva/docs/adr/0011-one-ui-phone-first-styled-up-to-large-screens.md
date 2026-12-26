---
status: accepted, supersedes ADR 0010
---

# One UI, phone first, styled up to large screens

ziva has one UI. It is designed for a phone first and serves every screen size. The desktop UI that [ADR 0010](0010-phone-ui-only-desktop-frozen.md) froze is removed: it lagged behind, while every API change still had to keep it working and its tests passing.

- **Layout adapts by styles alone.** Breakpoints and media queries widen the content column, centre sheets as dialogs and show hover and focus. They never change behaviour or the code path.
- **No device or screen-size detection** in the web code, the API or the server.
- **Offline copies and waiting changes on every device.** A computer keeps them exactly as a phone does.
- **One interaction model.** Grocery items are picked in Select mode, entered with Select and left with Done. Everything can be done with a tap or a click. Swiping and holding, keyboard shortcuts and hover are only additions on top, never a separate path.

## Considered Options

- **Keep the desktop UI frozen** (ADR 0010): two sets of screens and routes, and two interaction models for the same grocery list, for a UI that is rarely used.
- **Keep one code base but switch screens or behaviour by device**: a better fit for each screen, but features and fixes again land twice.
- **One UI, styled by size** (chosen): a feature exists everywhere as soon as it ships.

## Consequences

- Phone is the first-class citizen. A computer gets a wider centred column, not its own layouts such as two panes.
- Features only the desktop UI had are gone until they are added to the one UI. So are range and modifier-click selection and inline editing of grocery fields.
- Browser tests run at phone size. A few mouse-and-keyboard ones run at computer size, so that the large-screen styles can't silently break.
