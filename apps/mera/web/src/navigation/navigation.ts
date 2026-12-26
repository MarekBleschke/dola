import { useCallback, useEffect, useEffectEvent, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useBlocker, useLocation } from "react-router";
import type { createBrowserRouter } from "react-router";
import { monthValue } from "../calendar/calendar";
import { monthIn, screenIn, withMonth } from "./address";

// What a history step holds beside its address.
type StepState = {
  // Another one each time a month is opened. Going from screen to screen keeps it.
  visit?: string;
  // How many popups are open in it. Each has a step of its own, so that Back can close it even
  // where Mera has no earlier step.
  popups?: number;
};

const stateOf = (location: { state: unknown }) => (location.state ?? {}) as StepState;

function thisMonth(): string {
  const now = new Date();
  return `${now.getFullYear()}-${monthValue(now.getMonth() + 1)}`;
}

type Destination = { to: string; state: StepState; replace: boolean };

// Leaves the open field, as a tap on the menu does: a changed amount is saved, and the screen has
// reported it as busy by the time this returns. A wrong text stays in its field, unsaved.
function leaveField() {
  const field = document.activeElement;
  if (field instanceof HTMLInputElement) flushSync(() => field.blur());
}

// Where the user is in Mera, which the address holds, and how to go elsewhere.
export function useNavigation(router: ReturnType<typeof createBrowserRouter>) {
  const here = useLocation();
  // Where the user goes next, shown at once, while the steps of popups are still being left.
  const [pending, setPending] = useState<Destination>();
  const { search } = pending ? new URL(pending.to, location.href) : here;
  const { visit = "" } = pending?.state ?? stateOf(here);
  // The month Mera was opened in, for an address without one.
  const [openedIn] = useState(thisMonth);
  const [busy, setBusy] = useState(false);
  // The same, for what the browser asks between two renders.
  const isBusy = useRef(false);
  // Whether Back or Forward was held back, until the user goes on.
  const [isHeldBack, setHeldBack] = useState(false);
  const screen = screenIn(search);
  const month = monthIn(search) ?? openedIn;

  // What closes each open popup, the top one last.
  const popups = useRef<(() => void)[]>([]);
  const destination = useRef<Destination>(undefined);
  const isSettling = useRef(false);
  // Until the browser is back on the step that Back or Forward was held on.
  const undone = useRef<Promise<void>>(undefined);

  // Brings the steps in line with the open popups, then goes where the user is going. The browser
  // takes a step back in its own time, so this does one thing after the other.
  const settle = useCallback(async () => {
    if (isSettling.current) return;
    isSettling.current = true;
    await undone.current;
    for (;;) {
      const current = router.state.location;
      const steps = stateOf(current).popups ?? 0;
      const open = popups.current.length;
      const going = destination.current;
      if (steps > open) await router.navigate(open - steps);
      else if (steps < open) await router.navigate(current.pathname + current.search, { state: { ...stateOf(current), popups: steps + 1 } });
      else if (open === 0 && going) {
        destination.current = undefined;
        await router.navigate(going.to, going);
        setPending((now) => now === going ? undefined : now);
      } else break;
    }
    isSettling.current = false;
  }, [router]);

  // Back, Forward or a reload can land on the step of a popup that is closed. Runs again whenever
  // the user is in another step.
  useEffect(() => { void settle(); }, [settle, here]);

  const onPopupOpened = useCallback((close: () => void) => {
    popups.current.push(close);
    void settle();
    return () => {
      popups.current = popups.current.filter((each) => each !== close);
      void settle();
    };
  }, [settle]);

  // React Router undoes a step that this holds back, by going the other way.
  function holdBack() {
    undone.current = new Promise((resolve) => {
      window.addEventListener("popstate", () => resolve(), { once: true });
    });
    return true;
  }

  // Mera's own links are off while it is busy, so only Back and Forward need holding.
  useBlocker(({ historyAction, currentLocation, nextLocation }) => {
    if (historyAction !== "POP" || isSettling.current) return false;
    const close = popups.current.at(-1);
    if (close) {
      close();
      const [from, to] = [stateOf(currentLocation), stateOf(nextLocation)];
      // Further than the popup's own step, such as from the browser's list of steps.
      return to.visit !== from.visit || currentLocation.search !== nextLocation.search || (to.popups ?? 0) !== (from.popups ?? 0) - 1
        ? holdBack() : false;
    }
    leaveField();
    setHeldBack(isBusy.current);
    return isBusy.current && holdBack();
  });

  const onLeavingMera = useEffectEvent((event: BeforeUnloadEvent) => {
    if (popups.current.length === 0) leaveField();
    if (isBusy.current) event.preventDefault();
  });
  useEffect(() => {
    const listener = (event: BeforeUnloadEvent) => onLeavingMera(event);
    window.addEventListener("beforeunload", listener);
    return () => window.removeEventListener("beforeunload", listener);
  }, []);

  // The message has done its work once the user presses anything.
  useEffect(() => {
    if (!isHeldBack) return;
    const gone = new AbortController();
    for (const press of ["pointerdown", "keydown"]) window.addEventListener(press, () => setHeldBack(false), { capture: true, signal: gone.signal });
    return () => gone.abort();
  }, [isHeldBack]);

  function goTo(to: string, state: StepState, replace: boolean) {
    destination.current = { to, state, replace };
    setPending(destination.current);
    void settle();
  }
  // Reads the month again, even when it is the one on the screen.
  const open = (to: string, replace: boolean) => goTo(to, { visit: crypto.randomUUID() }, replace);

  return {
    address: search,
    screen,
    month,
    visit,
    busy,
    isHeldBack,
    // For the library's PopupOpened.
    onPopupOpened,
    // From the menu. The current screen's link adds no step.
    openScreen: (to: string) => goTo(to, { visit }, screenIn(new URL(to, location.href).search) === screen),
    // In the step the user is in.
    pickMonth: (picked: string) => open(withMonth(search, picked), true),
    // From a link to another screen or month.
    openLink: (to: string) => {
      const linked = new URL(to, location.href).search;
      open(to, screenIn(linked) === screen && monthIn(linked) === month);
    },
    reportBusy: useCallback((isNowBusy: boolean) => {
      isBusy.current = isNowBusy;
      setBusy(isNowBusy);
    }, []),
  };
}
