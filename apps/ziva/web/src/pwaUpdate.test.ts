// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  checkForUpdate,
  createReloadGate,
  holdReload,
  isEditable,
  reloadBlocked,
  shouldCheckForUpdate,
  updateCheckInterval,
  watchForUpdates,
  watchingForUpdates,
} from "./pwaUpdate";

describe("shouldCheckForUpdate", () => {
  it("checks the first time, then at most once an interval", () => {
    expect(shouldCheckForUpdate(1000, undefined)).toBe(true);
    expect(shouldCheckForUpdate(1000 + updateCheckInterval - 1, 1000)).toBe(false);
    expect(shouldCheckForUpdate(1000 + updateCheckInterval, 1000)).toBe(true);
  });
});

describe("isEditable", () => {
  function element(html: string) {
    const host = document.createElement("div");
    host.innerHTML = html;
    return host.firstElementChild as Element;
  }

  it("is true for fields that take typing", () => {
    for (const html of ["<input>", '<input type="email">', "<textarea></textarea>", "<select></select>", "<div contenteditable></div>", '<div contenteditable="true"><b>x</b></div>']) {
      expect(isEditable(element(html)), html).toBe(true);
    }
    expect(isEditable(element('<div contenteditable="true"><b>x</b></div>').firstElementChild)).toBe(true);
  });

  it("is false for everything else", () => {
    for (const html of ["<button></button>", '<input type="checkbox">', '<input type="submit">', "<div></div>", '<div contenteditable="false"></div>']) {
      expect(isEditable(element(html)), html).toBe(false);
    }
    expect(isEditable(null)).toBe(false);
  });
});

describe("reloadBlocked", () => {
  const idle = { editing: false, pointerDown: false, held: false, hidden: false };

  it("is blocked by each condition alone", () => {
    expect(reloadBlocked(idle)).toBe(false);
    expect(reloadBlocked({ ...idle, editing: true })).toBe(true);
    expect(reloadBlocked({ ...idle, pointerDown: true })).toBe(true);
    expect(reloadBlocked({ ...idle, held: true })).toBe(true);
  });

  it("ignores a pointer on a hidden page, but not a field or a hold", () => {
    expect(reloadBlocked({ ...idle, pointerDown: true, hidden: true })).toBe(false);
    expect(reloadBlocked({ ...idle, editing: true, hidden: true })).toBe(true);
    expect(reloadBlocked({ ...idle, held: true, hidden: true })).toBe(true);
  });
});

describe("createReloadGate", () => {
  it("does not reload when the first worker claims a page that had none", () => {
    const reload = vi.fn();
    const gate = createReloadGate({ hadController: false, blocked: () => false, reload });
    gate.controllerChanged();
    expect(reload).not.toHaveBeenCalled();
  });

  it("reloads when a new worker takes over a controlled page, and only once", () => {
    const reload = vi.fn();
    const gate = createReloadGate({ hadController: true, blocked: () => false, reload });
    gate.controllerChanged();
    gate.controllerChanged();
    gate.retry();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("reloads for the next update after an install that needed no reload", () => {
    const reload = vi.fn();
    const gate = createReloadGate({ hadController: false, blocked: () => false, reload });
    gate.controllerChanged();
    gate.controllerChanged();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("waits while blocked and reloads on the first retry that is free", () => {
    const reload = vi.fn();
    let blocked = true;
    const gate = createReloadGate({ hadController: true, blocked: () => blocked, reload });
    gate.controllerChanged();
    gate.retry();
    expect(reload).not.toHaveBeenCalled();
    blocked = false;
    gate.retry();
    gate.retry();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("reloads for the first worker to claim a page loaded past an active one", () => {
    const reload = vi.fn();
    const gate = createReloadGate({ hadController: false, blocked: () => false, reload });
    gate.workerWasActive();
    gate.controllerChanged();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("does not reload on a retry when no update arrived", () => {
    const reload = vi.fn();
    createReloadGate({ hadController: true, blocked: () => false, reload }).retry();
    expect(reload).not.toHaveBeenCalled();
  });
});

describe("watchForUpdates", () => {
  let stop: () => void;
  let hidden = false;
  let time = 1_000_000;
  const reload = vi.fn();
  const update = vi.fn();

  function start(controlled = true, active: ServiceWorker | null = controlled ? ({} as ServiceWorker) : null) {
    const serviceWorker = Object.assign(new EventTarget(), { controller: controlled ? ({} as ServiceWorker) : null });
    stop = watchForUpdates({ serviceWorker, registration: Promise.resolve({ update, active }), reload, now: () => time });
    return serviceWorker;
  }
  const newWorker = (serviceWorker: EventTarget) => serviceWorker.dispatchEvent(new Event("controllerchange"));
  const settle = () => vi.advanceTimersByTime(300);
  const flush = () => vi.advanceTimersByTimeAsync(0);
  function show() {
    hidden = false;
    document.dispatchEvent(new Event("visibilitychange"));
  }
  function hide() {
    hidden = true;
    document.dispatchEvent(new Event("visibilitychange"));
  }
  function field(html: string) {
    document.body.innerHTML = html;
    const target = document.body.firstElementChild as HTMLElement;
    target.focus();
    return target;
  }
  const pointer = (type: string) => document.dispatchEvent(new PointerEvent(type, { pointerId: 1, bubbles: true }));

  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(document, "hidden", "get").mockImplementation(() => hidden);
    hidden = false;
    time = 1_000_000;
    update.mockReset().mockResolvedValue(undefined);
    reload.mockReset();
  });

  afterEach(() => {
    stop();
    document.body.innerHTML = "";
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("does not reload on the very first install", () => {
    newWorker(start(false));
    settle();
    expect(reload).not.toHaveBeenCalled();
  });

  it("reloads when a new worker claims a page that a hard reload left without one", async () => {
    const serviceWorker = start(false, {} as ServiceWorker);
    await flush();
    newWorker(serviceWorker);
    settle();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("reloads once when a new worker takes over a page that had one", () => {
    const serviceWorker = start();
    newWorker(serviceWorker);
    newWorker(serviceWorker);
    settle();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["an input", "<input>"],
    ["a textarea", "<textarea></textarea>"],
    ["a select", "<select><option>a</option></select>"],
    ["a contenteditable element", '<div contenteditable="true" tabindex="0"></div>'],
  ])("waits while %s is focused, and reloads when it loses focus", (_name, html) => {
    const serviceWorker = start();
    const target = field(html);
    expect(document.activeElement).toBe(target);
    newWorker(serviceWorker);
    settle();
    expect(reload).not.toHaveBeenCalled();
    target.blur();
    settle();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("reloads while a button is focused", () => {
    const serviceWorker = start();
    field("<button>Go</button>");
    newWorker(serviceWorker);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it.each(["pointerup", "pointercancel"])("waits while a pointer is down, and reloads after %s", (end) => {
    const serviceWorker = start();
    pointer("pointerdown");
    newWorker(serviceWorker);
    settle();
    expect(reload).not.toHaveBeenCalled();
    pointer(end);
    settle();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("waits while code holds the reload, and reloads when the hold is released", () => {
    const serviceWorker = start();
    const release = holdReload();
    newWorker(serviceWorker);
    settle();
    expect(reload).not.toHaveBeenCalled();
    release();
    settle();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("waits for every hold", () => {
    const serviceWorker = start();
    const first = holdReload();
    const second = holdReload();
    newWorker(serviceWorker);
    first();
    settle();
    expect(reload).not.toHaveBeenCalled();
    second();
    settle();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("reloads as soon as the page is hidden, even with a pointer down", () => {
    const serviceWorker = start();
    pointer("pointerdown");
    newWorker(serviceWorker);
    hide();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("still waits for a focused field when the page is hidden", () => {
    const serviceWorker = start();
    const target = field("<input>");
    newWorker(serviceWorker);
    hide();
    expect(reload).not.toHaveBeenCalled();
    target.blur();
    settle();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("checks for an update when the page becomes visible, at most once a minute", async () => {
    start();
    show();
    show();
    await flush();
    expect(update).toHaveBeenCalledTimes(1);
    time += updateCheckInterval - 1;
    show();
    await flush();
    expect(update).toHaveBeenCalledTimes(1);
    time += 1;
    show();
    await flush();
    expect(update).toHaveBeenCalledTimes(2);
  });

  it("does not check when the page is hidden", async () => {
    start();
    hide();
    await flush();
    expect(update).not.toHaveBeenCalled();
  });

  it("checks when a page comes back from the back/forward cache, not on an ordinary load", async () => {
    start();
    window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: false }));
    await flush();
    expect(update).not.toHaveBeenCalled();
    window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
    await flush();
    expect(update).toHaveBeenCalledTimes(1);
  });

  it("shares its throttle with checkForUpdate", async () => {
    start();
    checkForUpdate();
    show();
    checkForUpdate();
    await flush();
    expect(update).toHaveBeenCalledTimes(1);
  });

  it("does not count a failed check against the throttle", async () => {
    update.mockRejectedValueOnce(new Error("offline"));
    start();
    show();
    await flush();
    expect(update).toHaveBeenCalledTimes(1);
    time += 5_000;
    show();
    await flush();
    expect(update).toHaveBeenCalledTimes(2);
    time += 5_000;
    show();
    await flush();
    expect(update).toHaveBeenCalledTimes(2);
  });

  it("runs one check at a time", async () => {
    let fail: (error: Error) => void = () => undefined;
    update.mockImplementationOnce(() => new Promise((_resolve, reject) => { fail = reject; }));
    start();
    show();
    await flush();
    time += updateCheckInterval;
    show();
    checkForUpdate();
    await flush();
    expect(update).toHaveBeenCalledTimes(1);
    fail(new Error("offline"));
    await flush();
    checkForUpdate();
    await flush();
    expect(update).toHaveBeenCalledTimes(2);
  });

  it("swallows a failed check, whether the update or the registration failed", async () => {
    update.mockRejectedValue(new Error("offline"));
    start();
    show();
    await flush();
    expect(update).toHaveBeenCalledTimes(1);
    stop();

    const serviceWorker = Object.assign(new EventTarget(), { controller: null });
    const rejected = Promise.reject(new Error("no registration"));
    rejected.catch(() => undefined);
    stop = watchForUpdates({ serviceWorker, registration: rejected, reload, now: () => time });
    show();
    await flush();
  });

  it("reports whether a worker is being watched", () => {
    expect(watchingForUpdates()).toBe(false);
    start();
    expect(watchingForUpdates()).toBe(true);
    stop();
    expect(watchingForUpdates()).toBe(false);
    stop = () => undefined;
  });

  it("stops listening when stopped", () => {
    const serviceWorker = start();
    stop();
    newWorker(serviceWorker);
    settle();
    expect(reload).not.toHaveBeenCalled();
    stop = () => undefined;
  });
});
