---
status: superseded by ADR 0011
---

# Phone UI only, desktop UI frozen

ziva has two web UIs, a desktop one and a phone one, and every feature has been built in both. From now on, all UI work goes into the phone UI only, and the desktop UI is frozen: it gets no new features and no changes beyond keeping it working against the API. The desktop UI is expected to be removed later. The phone UI will then also serve large screens, with styles that adjust it to the screen size. Recipe variant groups are the first feature built this way: the desktop UI keeps treating recipes as plain recipes.

## Considered Options

- **Keep building every feature in both UIs**: each feature costs twice the UI work and twice the e2e tests, for a desktop UI that is rarely used.
- **Freeze desktop now, remove it later** (chosen): new work lands once. The desktop UI may lag behind the phone UI until it is removed.
- **Remove desktop now and make the phone UI responsive first**: the cleanest end state, but it holds up feature work until the phone UI has been reworked for large screens.

## Consequences

- API changes must stay compatible with the desktop UI: new fields are ignored, and existing behaviour isn't removed until the desktop UI is.
- Desktop e2e tests stay and must keep passing. New features add phone e2e tests only.
- Features exist only on the phone, so the desktop UI no longer shows everything ziva can do.
- Removing the desktop UI later, and adapting the phone UI to large screens, is its own piece of work and needs its own spec.
