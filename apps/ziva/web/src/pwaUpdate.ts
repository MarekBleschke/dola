// How a redeployed frontend reaches an installed app. The worker activates at
// once (sw.ts), but the page already open was loaded from the old precache, so
// this reloads it, at a moment when that loses nothing. An installed PWA is also
// resumed from the background without a navigation, and only navigations make the
// browser look for a new sw.js, so coming to the foreground checks for one.

export const updateCheckInterval = 60_000;
// Long enough for a blur's own handler to start the save that the reload must not interrupt.
const settleDelay = 250;

export function shouldCheckForUpdate(now: number, lastCheck: number | undefined, interval = updateCheckInterval) {
  return lastCheck === undefined || now - lastCheck >= interval;
}

// Fields whose focus means something is being typed. Buttons, checkboxes and the
// like hold nothing a reload could lose.
const notTyped = new Set(["button", "checkbox", "color", "file", "image", "radio", "range", "reset", "submit"]);

export function isEditable(element: Element | null) {
  if (!element) return false;
  if (element instanceof HTMLTextAreaElement || element instanceof HTMLSelectElement) return true;
  if (element instanceof HTMLInputElement) return !notTyped.has(element.type);
  return element.closest('[contenteditable]:not([contenteditable="false"])') !== null;
}

export type ReloadBlockers = {
  // A field is focused.
  editing: boolean;
  // A pointer is down: a tap, a swipe, or a drag being held.
  pointerDown: boolean;
  // Code holds the reload off, because it has unsaved state (see holdReload).
  held: boolean;
  hidden: boolean;
};

// A hidden page has no gesture in progress, however its last pointer event ended.
// A focused field still blocks, because what was typed in it is still unsaved.
export function reloadBlocked({ editing, pointerDown, held, hidden }: ReloadBlockers) {
  return editing || held || (pointerDown && !hidden);
}

// Reloads the page once a new worker takes control of it, unless the page had no
// worker to begin with: then the first worker merely claiming it is the install,
// and the page is as new as it will get.
export function createReloadGate({ hadController, blocked, reload }: {
  hadController: boolean;
  blocked: () => boolean;
  reload: () => void;
}) {
  let controlled = hadController;
  let waiting = false;
  let reloaded = false;
  function retry() {
    if (!waiting || reloaded || blocked()) return;
    reloaded = true;
    reload();
  }
  return {
    // The page was loaded without a worker although one was already active (a
    // hard reload does that), so the next worker to claim it is an update, not
    // the install: it brings a different bundle from the one the page loaded.
    workerWasActive() {
      controlled = true;
    },
    controllerChanged() {
      if (!controlled) {
        controlled = true;
        return;
      }
      waiting = true;
      retry();
    },
    retry,
  };
}

// Unsaved state that lives outside a focused field (a draft behind a Save
// button, say) holds the reload off while it exists. See useReloadHold.
const holds = new Set<symbol>();
const released = new Set<() => void>();

export function holdReload() {
  const hold = Symbol("reload hold");
  holds.add(hold);
  return () => {
    if (holds.delete(hold)) released.forEach((listener) => listener());
  };
}

type Registration = Pick<ServiceWorkerRegistration, "update" | "active">;
let requestCheck: (() => void) | undefined;

// Asks for an update check now, subject to the throttle. It does nothing where no
// worker is being watched (development, tests).
export function checkForUpdate() {
  requestCheck?.();
}

// Whether a new frontend will be loaded without the user doing anything.
export function watchingForUpdates() {
  return requestCheck !== undefined;
}

export function watchForUpdates({ serviceWorker, registration, reload, now = Date.now }: {
  serviceWorker: EventTarget & Pick<ServiceWorkerContainer, "controller">;
  registration: Promise<Registration>;
  reload: () => void;
  now?: () => number;
}) {
  const pointers = new Set<number>();
  let timer: ReturnType<typeof setTimeout> | undefined;
  let lastCheck: number | undefined;
  let checking = false;

  const gate = createReloadGate({
    hadController: serviceWorker.controller != null,
    blocked: () => reloadBlocked({
      editing: isEditable(document.activeElement),
      pointerDown: pointers.size > 0,
      held: holds.size > 0,
      hidden: document.hidden,
    }),
    reload,
  });

  function retryAfterSettling() {
    clearTimeout(timer);
    timer = setTimeout(gate.retry, settleDelay);
  }

  // A device that is offline, or a server that is down, is no reason to complain.
  // Such a check doesn't count against the throttle, so reconnecting a moment later
  // can still find the update; one check at a time keeps them from piling up.
  function check() {
    if (checking || !shouldCheckForUpdate(now(), lastCheck)) return;
    checking = true;
    const started = now();
    registration
      .then((registered) => registered.update())
      .then(() => { lastCheck = started; }, () => undefined)
      .finally(() => { checking = false; });
  }
  requestCheck = check;
  registration.then((registered) => {
    if (registered.active) gate.workerWasActive();
  }, () => undefined);

  const listeners: [EventTarget, string, EventListener, boolean?][] = [
    [serviceWorker, "controllerchange", gate.controllerChanged],
    [document, "pointerdown", (event) => pointers.add((event as PointerEvent).pointerId), true],
    [document, "pointerup", onPointerEnd, true],
    [document, "pointercancel", onPointerEnd, true],
    [document, "focusout", retryAfterSettling],
    [document, "visibilitychange", () => {
      if (document.hidden) {
        pointers.clear();
        gate.retry();
      } else {
        check();
      }
    }],
    // A page restored from the back/forward cache gets no visibilitychange.
    [window, "pageshow", (event) => {
      if ((event as PageTransitionEvent).persisted) check();
    }],
  ];
  function onPointerEnd(event: Event) {
    pointers.delete((event as PointerEvent).pointerId);
    retryAfterSettling();
  }
  for (const [target, type, listener, capture] of listeners) target.addEventListener(type, listener, capture);
  released.add(retryAfterSettling);

  return () => {
    for (const [target, type, listener, capture] of listeners) target.removeEventListener(type, listener, capture);
    released.delete(retryAfterSettling);
    clearTimeout(timer);
    if (requestCheck === check) requestCheck = undefined;
  };
}
