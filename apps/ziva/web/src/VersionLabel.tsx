import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { checkForUpdate, watchingForUpdates } from "./pwaUpdate";
import { bundleVersion, fetchServerVersion, serverVersionKey, differsFromServer } from "./appVersion";

// Says which frontend is running. A server that can't be reached is not worth a
// message: the label then shows the bundle's version alone.
export function VersionLabel() {
  // Not retried, so an unreachable server settles at once instead of after backoff.
  const server = useQuery({ queryKey: serverVersionKey, queryFn: fetchServerVersion, retry: false });
  const differs = differsFromServer(bundleVersion, server.data);
  useEffect(() => {
    if (differs) checkForUpdate();
  }, [differs, server.dataUpdatedAt]);
  return (
    <p className="text-xs text-muted">
      Version {bundleVersion}
      {/* Only a watched worker brings the server's bundle without the user's help. */}
      {differs && <> · Server runs {server.data}. {watchingForUpdates() ? "Will update automatically." : "Reload to get it."}</>}
    </p>
  );
}
