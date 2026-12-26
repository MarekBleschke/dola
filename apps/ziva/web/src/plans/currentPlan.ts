import { serviceWorkerReady } from "../pwa";
import { api } from "../api/client";
import { ApiError } from "../api/errors";
import { noteRead, serverUnreachable } from "../offline/reachability";

export const currentPlanViewKey = ["current-plan-view"];

export async function fetchCurrentPlanView() {
  await serviceWorkerReady;
  const { data, error, response } = await api.GET("/current-plan/view").catch((error: unknown) => { serverUnreachable(); throw error; });
  const fromCache = noteRead(response);
  if (error) throw new ApiError(response.status, error);
  return { ...data, fetchedAt: response.headers.get("X-Ziva-Fetched-At"), fromCache };
}
