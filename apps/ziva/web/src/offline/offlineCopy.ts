import { useEffect, useState } from "react";

// Whether the browser keeps the offline copy (ziva's stored data on the device),
// or may clear it when space runs low. See the README for adding ziva to the
// Home Screen, which iPhone needs as well.
export type OfflineCopy = "kept" | "may be cleared" | "not supported";

let asked: Promise<OfflineCopy> | undefined;
const answered = new Set<(answer: OfflineCopy) => void>();

const storage = () => typeof navigator === "undefined" ? undefined : navigator.storage;

// Asks the browser, at most once per app start, to keep ziva's data. A browser
// that grants the request only to installed or often used apps decides that
// itself.
export function keepOfflineCopy(): Promise<OfflineCopy> {
  asked ??= ask().catch(() => "may be cleared" as const).then((answer) => { answered.forEach((show) => show(answer)); return answer; });
  return asked;
}

async function ask(): Promise<OfflineCopy> {
  const already = await lookUp();
  if (already !== "may be cleared") return already;
  return (await navigator.storage.persist()) ? "kept" : "may be cleared";
}

// What the browser already does with the data, without asking it anything.
async function lookUp(): Promise<OfflineCopy> {
  const store = storage();
  if (!store?.persist || !store.persisted) return "not supported";
  return (await store.persisted()) ? "kept" : "may be cleared";
}

function runningInstalled() {
  return window.matchMedia?.("(display-mode: standalone)").matches || (navigator as { standalone?: boolean }).standalone === true;
}

// The device app asks only once it is installed or in use: at once when it runs
// from the Home Screen, otherwise on the person's first tap or key press.
export function keepOfflineCopyOnceInUse() {
  if (runningInstalled()) {
    void keepOfflineCopy();
    return () => {};
  }
  const inUse = () => { stop(); void keepOfflineCopy(); };
  const stop = () => {
    window.removeEventListener("pointerdown", inUse, true);
    window.removeEventListener("keydown", inUse, true);
  };
  window.addEventListener("pointerdown", inUse, true);
  window.addEventListener("keydown", inUse, true);
  return stop;
}

// The browser's answer once the app has asked, and until then what it already
// does with the data.
export function useOfflineCopy() {
  const [offlineCopy, setOfflineCopy] = useState<OfflineCopy>();
  useEffect(() => {
    let current = true;
    const show = (answer: OfflineCopy) => { if (current) setOfflineCopy(answer); };
    answered.add(show);
    if (asked) void asked.then(show);
    else void lookUp().catch(() => "may be cleared" as const).then((answer) => { if (!asked) show(answer); });
    return () => { current = false; answered.delete(show); };
  }, []);
  return offlineCopy;
}

export const offlineCopyText: Record<OfflineCopy, string> = {
  "kept": "Lists are kept on this device.",
  "may be cleared": "The browser may clear lists on this device when space runs low.",
  "not supported": "This browser can't be asked to keep lists on this device.",
};
