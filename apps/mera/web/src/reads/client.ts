import { notifyManager, QueryClient } from "@tanstack/react-query";

// Mera's data is read when a screen or month opens and after each save, and never by itself.
// Without a connection a read is sent and fails, instead of waiting for one, so that the screen
// or the save it follows can say so.
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: { retry: false, refetchOnWindowFocus: false, refetchOnReconnect: false, networkMode: "always", gcTime: 0 },
  },
});

// By default the screen hears of an answer in a later task than the save that waited for it, and
// shows the old figures in between.
notifyManager.setScheduler(queueMicrotask);
