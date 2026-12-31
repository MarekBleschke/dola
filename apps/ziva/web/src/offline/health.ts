import { serviceWorkerReady } from "../pwa";
import { api } from "../api/client";
import { ApiError } from "../api/errors";
import { noteRead, serverUnreachable } from "./reachability";

// The device's reachability probe. Its body says nothing worth reading: an
// answer served from the worker's cache is itself the signal that the server is
// unreachable, and the time it was fetched is what "Last loaded" shows.
export const healthKey = ["health"];

export async function fetchHealth() {
  await serviceWorkerReady;
  const { error, response } = await api.GET("/health").catch((error: unknown) => { serverUnreachable(); throw error; });
  const fromCache = noteRead(response);
  if (error) throw new ApiError(response.status, error);
  return { fetchedAt: response.headers.get("X-Ziva-Fetched-At"), fromCache };
}
