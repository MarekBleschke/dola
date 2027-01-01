// @vitest-environment jsdom
import { persistQueryClientRestore, persistQueryClientSave } from "@tanstack/react-query-persist-client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { planKey, plansKey, planViewKey } from "./plans/planData";
import { recipeGroceriesKey } from "./recipes/recipeGroceries";
import { groceryListKey, groceryListsKey } from "./groceries/groceryLists";
import { createQueryClient, persistOptions } from "./queryCache";

const fromServer = <T>(data: T, savedAt?: string) => ({ data, savedAt, source: "server" });
const fromDevice = <T>(data: T, savedAt?: string) => ({ data, savedAt, source: "offline" });

beforeEach(() => { localStorage.clear(); vi.useFakeTimers(); });
afterEach(() => vi.useRealTimers());

// Writes are throttled, so a save lands a moment after it is asked for.
async function save(client: ReturnType<typeof createQueryClient>, buster = persistOptions.buster) {
  await persistQueryClientSave({ ...persistOptions, buster, queryClient: client });
  await vi.runAllTimersAsync();
}

async function nextLaunch() {
  const client = createQueryClient();
  await persistQueryClientRestore({ ...persistOptions, queryClient: client });
  return client;
}

test("the next launch starts from the device's last reads, which are stale", async () => {
  const first = createQueryClient();
  first.setQueryData(plansKey, [{ id: 1, name: "Cooking" }]);
  first.setQueryData(planViewKey(1), { plan: { id: 1 } });
  first.setQueryData(groceryListsKey, fromServer([{ id: 7, name: "Saturday shop" }]));
  first.setQueryData(groceryListKey(7), fromServer({ id: 7, items: [] }));
  await save(first);

  const second = await nextLaunch();
  expect(second.getQueryData(plansKey)).toEqual([{ id: 1, name: "Cooking" }]);
  expect(second.getQueryData(planViewKey(1))).toEqual({ plan: { id: 1 } });
  expect(second.getQueryData(groceryListsKey)).toEqual(fromDevice([{ id: 7, name: "Saturday shop" }]));
  expect(second.getQueryData(groceryListKey(7))).toEqual(fromDevice({ id: 7, items: [] }));
  // Stale reads refresh from the server as soon as a page shows them.
  expect(second.getQueryCache().find({ queryKey: plansKey })?.isStaleByTime(0)).toBe(true);
});

test("the offline copy outlasts a long trip", async () => {
  const first = createQueryClient();
  first.setQueryData(groceryListsKey, fromServer([{ id: 7, name: "Saturday shop" }]));
  first.setQueryData(groceryListKey(7), fromServer({ id: 7, items: [] }));
  first.setQueryData(planViewKey(1), { plan: { id: 1 } });
  first.setQueryData(plansKey, [{ id: 1, name: "Cooking" }]);
  first.setQueryData(recipeGroceriesKey, [{ id: 1, name: "Chili" }]);
  // Saving runs every timer, which moves the clock on too.
  const savedAt = Date.now();
  await save(first);

  vi.setSystemTime(savedAt + 30 * 24 * 60 * 60 * 1000);
  const second = await nextLaunch();
  expect(second.getQueryData(groceryListsKey)).toEqual(fromDevice([{ id: 7, name: "Saturday shop" }]));
  expect(second.getQueryData(groceryListKey(7))).toEqual(fromDevice({ id: 7, items: [] }));
  expect(second.getQueryData(planViewKey(1))).toEqual({ plan: { id: 1 } });
  expect(second.getQueryData(recipeGroceriesKey)).toEqual([{ id: 1, name: "Chili" }]);
  // The plan picker names the plans whose groceries are kept.
  expect(second.getQueryData(plansKey)).toEqual([{ id: 1, name: "Cooking" }]);
});

test("documents that are edited are never saved", async () => {
  const first = createQueryClient();
  first.setQueryData(planKey(1), { id: 1, revision: 3 });
  first.setQueryData(["recipe", "soup"], { name: "Soup" });
  await save(first);

  const second = await nextLaunch();
  expect(second.getQueryData(planKey(1))).toBeUndefined();
  expect(second.getQueryData(["recipe", "soup"])).toBeUndefined();
});

test("a new build discards saved reads, except the offline copy, which a trip needs whatever build the device runs", async () => {
  const first = createQueryClient();
  first.setQueryData(plansKey, [{ id: 1 }]);
  first.setQueryData(planViewKey(1), { plan: { id: 1 } });
  const tripSavedAt = "2026-11-14T10:00:00.000Z";
  first.setQueryData(groceryListsKey, fromServer([{ id: 7 }], tripSavedAt));
  first.setQueryData(groceryListKey(7), fromServer({ id: 7, items: [] }, tripSavedAt));
  await save(first, "an-earlier-build");

  const second = await nextLaunch();
  expect(second.getQueryData(plansKey)).toEqual([{ id: 1 }]);
  expect(second.getQueryData(planViewKey(1))).toEqual({ plan: { id: 1 } });
  expect(second.getQueryData(groceryListsKey)).toEqual(fromDevice([{ id: 7 }], tripSavedAt));
  expect(second.getQueryData(groceryListKey(7))).toEqual(fromDevice({ id: 7, items: [] }, tripSavedAt));
});

test("a grocery list never goes back to an older version, even one a nanosecond older", () => {
  const client = createQueryClient();
  const newer = fromServer({ id: 7, version: "2026-11-14T10:00:00.000000002Z", items: [{ id: 1, checked: true }] });
  client.setQueryData(groceryListKey(7), newer);
  client.setQueryData(groceryListKey(7), fromServer({ id: 7, version: "2026-11-14T10:00:00.000000001Z", items: [{ id: 1, checked: false }] }));
  expect(client.getQueryData(groceryListKey(7))).toEqual(newer);
  // The server leaves out trailing zeros, so a shorter fraction can be the newer version.
  const later = { id: 7, version: "2026-11-14T10:00:00.1Z", items: [{ id: 1, checked: false }] };
  client.setQueryData(groceryListKey(7), fromServer(later));
  expect(client.getQueryData(groceryListKey(7))).toEqual(fromServer(later));
  const sameVersion = { ...later, items: [{ id: 1, checked: true }] };
  client.setQueryData(groceryListKey(7), fromServer(sameVersion));
  expect(client.getQueryData(groceryListKey(7))).toEqual(fromServer(sameVersion));
  // Each grocery list holds its own version.
  const other = { id: 8, version: "2020-01-01T00:00:00Z", items: [] };
  client.setQueryData(groceryListKey(8), fromServer(other));
  expect(client.getQueryData(groceryListKey(8))).toEqual(fromServer(other));
});

test("a read an earlier build saved, of a kind this build no longer keeps, does not come back", async () => {
  const first = createQueryClient();
  first.setQueryData(["an-earlier-builds-read"], { gone: true });
  first.setQueryData(plansKey, [{ id: 1 }]);
  // An earlier build decided for itself what it saved, so it could save a read
  // this build knows nothing about.
  await persistQueryClientSave({ ...persistOptions, buster: "an-earlier-build", queryClient: first, dehydrateOptions: { shouldDehydrateQuery: () => true } });
  await vi.runAllTimersAsync();

  const second = await nextLaunch();
  expect(second.getQueryData(["an-earlier-builds-read"])).toBeUndefined();
  expect(second.getQueryData(plansKey)).toEqual([{ id: 1 }]);
});
