import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";

// What a screen shows of Mera's data, read when the screen opens, and again when key changes: it
// names what is read, such as the month. Each screen reads for itself, so it never shows what was
// read for an earlier visit or for another screen.
export function useRead<Data>(key: string, fetchData: (signal: AbortSignal) => Promise<Data>, { isEnabled = true } = {}) {
  const client = useQueryClient();
  const [opened] = useState(() => crypto.randomUUID());
  const { data, isError, refetch } = useQuery({
    queryKey: [key, opened], queryFn: ({ signal }) => fetchData(signal), enabled: isEnabled,
  });

  return {
    // Undefined until the first answer.
    data,
    // Whether the last read failed. data then holds what an earlier one brought, if any.
    isFailed: isError,
    // Starts again as if the screen had just been opened.
    retry: () => { void client.resetQueries({ queryKey: [key, opened], exact: true }); },
    // Reads again, keeping data meanwhile, and throws when it can't. The read starts now: one that
    // is running may miss the change just saved, so it is cancelled, and whoever waits for it gets
    // the answer of this one. Only for after the first answer: the first read isn't cancelled.
    refresh: async () => (await refetch({ cancelRefetch: true, throwOnError: true })).data,
    // Puts what Mera answered to a change in place of what was read.
    update: useCallback((change: (data: Data | undefined) => Data | undefined) => {
      client.setQueryData<Data>([key, opened], change);
    }, [client, key, opened]),
  };
}

export type Read<Data> = ReturnType<typeof useRead<Data>>;
