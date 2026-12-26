// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { watchForUpdates } from "./pwaUpdate";
import { HoldReloadWhileSaving, useReloadHold } from "./useReloadHold";

function Draft({ unsaved }: { unsaved: boolean }) {
  useReloadHold(unsaved);
  return null;
}

const reload = vi.fn();
let serviceWorker: EventTarget & { controller: ServiceWorker };
let stop: () => void;

beforeEach(() => {
  vi.useFakeTimers();
  reload.mockReset();
  serviceWorker = Object.assign(new EventTarget(), { controller: {} as ServiceWorker });
  stop = watchForUpdates({ serviceWorker, registration: Promise.resolve({ update: vi.fn(), active: {} as ServiceWorker }), reload });
});

afterEach(() => {
  stop();
  vi.useRealTimers();
});

it("holds the reload while the state is unsaved and lets it go once it is saved", () => {
  const { rerender } = render(<Draft unsaved />);
  serviceWorker.dispatchEvent(new Event("controllerchange"));
  vi.advanceTimersByTime(500);
  expect(reload).not.toHaveBeenCalled();
  rerender(<Draft unsaved={false} />);
  vi.advanceTimersByTime(500);
  expect(reload).toHaveBeenCalledTimes(1);
});

it("lets go when the component goes away", () => {
  const { unmount } = render(<Draft unsaved />);
  serviceWorker.dispatchEvent(new Event("controllerchange"));
  unmount();
  vi.advanceTimersByTime(500);
  expect(reload).toHaveBeenCalledTimes(1);
});

it("holds the reload while a save is in flight", async () => {
  const client = new QueryClient();
  render(
    <QueryClientProvider client={client}>
      <HoldReloadWhileSaving />
    </QueryClientProvider>,
  );
  let finish: () => void = () => undefined;
  const saved = new Promise<void>((resolve) => { finish = resolve; });
  const saving = client.getMutationCache().build(client, { mutationFn: () => saved }).execute(undefined);
  await act(() => vi.advanceTimersByTimeAsync(0));
  serviceWorker.dispatchEvent(new Event("controllerchange"));
  vi.advanceTimersByTime(500);
  expect(reload).not.toHaveBeenCalled();
  finish();
  await saving;
  await act(() => vi.advanceTimersByTimeAsync(500));
  expect(reload).toHaveBeenCalledTimes(1);
});
