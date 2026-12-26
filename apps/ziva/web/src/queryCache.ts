import { createSyncStoragePersister } from "@tanstack/query-sync-storage-persister";
import { QueryClient, type Query } from "@tanstack/react-query";
import type { PersistQueryClientOptions, Persister } from "@tanstack/react-query-persist-client";
import { currentPlanKey, plansKey, planViewsKey } from "./plans/planData";
import { acceptGroceryLists, groceryListKey, groceryListsKey, keepNewerGroceryList, withoutMissingGroceryLists, type GroceryListSummary, type GroceryRead } from "./groceries/groceryLists";
import { recipeGroceriesKey } from "./recipes/recipeGroceries";

declare const __BUILD_ID__: string;

// A week covers the gap between two shops. Older reads start from the server.
const keptFor = 7 * 24 * 60 * 60 * 1000;

const roots = (keys: unknown[][]) => new Set<unknown>(keys.map(([root]) => root));

// The offline copy: the grocery lists, every plan's view, the plans that name
// them and every recipe's groceries. It has no age limit, so it outlasts a long trip; only a newer read
// replaces it.
const offlineCopyKeys = roots([plansKey, planViewsKey, recipeGroceriesKey, groceryListsKey, groceryListKey(0)]);
const isOfflineCopy = (queryKey: readonly unknown[]) => offlineCopyKeys.has(queryKey[0]);
const groceryKeys = roots([groceryListsKey, groceryListKey(0)]);
const isGroceryCopy = (queryKey: readonly unknown[]) => groceryKeys.has(queryKey[0]);

// Only what the device reads and never edits in place. A plan or recipe document
// being edited must always start from the server's revision.
const keptKeys = roots([plansKey, planViewsKey, recipeGroceriesKey, currentPlanKey]);

export function keepsAcrossLaunches(query: Pick<Query, "queryKey" | "state">) {
  // A failed refresh leaves the last accepted grocery copy in place.
  if (isGroceryCopy(query.queryKey)) return query.state.data !== undefined;
  return query.state.status === "success" && keptKeys.has(query.queryKey[0]);
}

// Unobserved reads must outlive a launch in memory too, or they would be
// dropped from the saved copy after the default five minutes.
export function createQueryClient() {
  const client = new QueryClient({ defaultOptions: { queries: { gcTime: keptFor } } });
  for (const root of offlineCopyKeys) client.setQueryDefaults([root], { gcTime: Infinity });
  // Applies to every read and every saved answer, so no grocery list goes back.
  client.setQueryDefaults(groceryListKey(0).slice(0, 1), { structuralSharing: keepNewerGroceryList });
  client.setQueryDefaults(groceryListsKey, { gcTime: Infinity, structuralSharing: acceptGroceryLists });
  return client;
}

function storage() {
  try { return window.localStorage; } catch { return undefined; }
}

// Every saved read outside the offline copy expires a week after it was read.
// A new build discards every saved read but the offline copy, since their
// shape may have changed. The offline copy is what a device away from home
// shops from, and an update can arrive just before a trip, so it is kept: the
// server's grocery lists, plans, plan views and recipe groceries only gain fields.
function keepingOfflineCopy(persister: Persister): Persister {
  return {
    ...persister,
    persistClient: (saved) => {
      const queries = saved.clientState.queries.map((query) => {
        if (!isGroceryCopy(query.queryKey)) return query;
        const read = query.state.data as GroceryRead<unknown>;
        // Keep the stored grocery payload in its original shape. Older builds
        // can still open it, and older copies may have no recorded saved time.
        return {
          ...query,
          meta: { ...query.meta, grocerySavedAt: read.savedAt },
          state: { ...query.state, data: read.data, status: "success" as const, error: null },
        };
      });
      return persister.persistClient({ ...saved, clientState: { ...saved.clientState, queries } });
    },
    restoreClient: async () => {
      const saved = await persister.restoreClient();
      if (!saved) return saved;
      const now = Date.now();
      const sameBuild = saved.buster === __BUILD_ID__;
      const queries = saved.clientState.queries
        .filter((query) => isOfflineCopy(query.queryKey) || (sameBuild && now - query.state.dataUpdatedAt <= keptFor))
        .map((query) => {
          if (!isGroceryCopy(query.queryKey)) return query;
          const savedAt = query.meta?.grocerySavedAt;
          const data = query.queryKey[0] === groceryListsKey[0]
            ? withoutMissingGroceryLists(query.state.data as GroceryListSummary[] | null)
            : query.state.data;
          const read: GroceryRead<unknown> = { data, source: "offline", savedAt: typeof savedAt === "string" ? savedAt : undefined };
          return { ...query, state: { ...query.state, data: read } };
        });
      return { ...saved, buster: __BUILD_ID__, clientState: { ...saved.clientState, queries } };
    },
  };
}

// The device opens on its last successful reads while the same queries refresh
// from the server.
export const persistOptions: Omit<PersistQueryClientOptions, "queryClient"> = {
  persister: keepingOfflineCopy(createSyncStoragePersister({ storage: storage(), key: "ziva-query-cache-v1" })),
  maxAge: Infinity,
  buster: __BUILD_ID__,
  dehydrateOptions: { shouldDehydrateQuery: keepsAcrossLaunches },
};
