import { ApiError } from "./api/errors";
import { api } from "./api/client";

export const bundleVersion = __ZIVA_VERSION__;
export const serverVersionKey = ["server-version"];

export async function fetchServerVersion() {
  const { data, error, response } = await api.GET("/version");
  if (error) throw new ApiError(response.status, error);
  return data.version;
}

// The server is only known once it has answered. Another version there says only
// that they differ: the server may have been rolled back, or this may be a
// development build.
export function differsFromServer(bundle: string, server: string | undefined) {
  return server !== undefined && server !== bundle;
}
