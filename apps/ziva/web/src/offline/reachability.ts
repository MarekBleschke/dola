// How often the device asks the server. While it answers, every two seconds.
// While it is unreachable, less and less often (2, 4, 8, then every 15 seconds),
// so a long shop without the server does not drain the battery. Every loop that
// asks reads the same clock, so they slow down together.
let unreachableSince: number | undefined;

// Any answer from the server, even a refusal, means it is reachable again. A
// server error does not: a proxy in front of a sleeping server answers with one.
export function serverAnswered() { unreachableSince = undefined; }
export function serverUnreachable() { unreachableSince ??= Date.now(); }
export function serverReachable() { return unreachableSince === undefined; }
// Notes what a read's response says about the server. The service worker marks
// a copy it answered from its cache, so the server was not reached. Returns
// whether the read came from that cache.
export function noteRead(response: Response) {
  const fromCache = response.headers.get("X-Ziva-From-Cache") === "true";
  if (fromCache || response.status >= 500) serverUnreachable();
  else serverAnswered();
  return fromCache;
}

export function askAgainIn() {
  if (unreachableSince === undefined) return 2000;
  const unreachableFor = Date.now() - unreachableSince;
  return unreachableFor < 2000 ? 2000 : unreachableFor < 6000 ? 4000 : unreachableFor < 14000 ? 8000 : 15000;
}

// Retry asks at once. Returning to the app and a connection do too, but every
// loop hears of those from the browser itself.
const askNowListeners = new Set<() => void>();
export function askNow() { askNowListeners.forEach((listener) => listener()); }
export function onAskNow(listener: () => void) {
  askNowListeners.add(listener);
  return () => { askNowListeners.delete(listener); };
}
