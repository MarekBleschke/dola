import { useEffect, useEffectEvent, useState } from "react";
import { SaveRejected, saveWasApplied } from "./api";

type Change = {
  write: (id: string) => Promise<void>;
  refresh: () => Promise<void>;
  refreshAfterRejection: () => Promise<void>;
  // Takes a refused change over.
  onRejected: (rejection: SaveRejected) => void;
  verifyAfterFailure?: boolean;
  // Whether Mera has the change, for one that it keeps no receipt of. Throws SaveRejected when
  // sending it again would undo a newer change.
  wasApplied?: () => Promise<boolean>;
};

type Pending = Change & {
  id: string;
  status: "saving" | "checking" | "unconfirmed" | "retry";
};

// Sends changes that don't wait for each other, and recovers each one on its own when it is
// interrupted: it is checked before it is sent again. The key tells them apart.
export function useSaveRecoveries<Key>() {
  const [changes, setChanges] = useState<ReadonlyMap<Key, Pending>>(new Map());

  function put(key: Key, change: Pending | undefined) {
    setChanges((now) => {
      const next = new Map(now);
      if (change) next.set(key, change);
      else next.delete(key);
      return next;
    });
  }

  async function send(key: Key, change: Pending) {
    put(key, { ...change, status: "saving" });
    try {
      await change.write(change.id);
    } catch (error) {
      if (error instanceof SaveRejected) {
        await change.refreshAfterRejection().catch(() => undefined);
        change.onRejected(error);
        put(key, undefined);
      } else {
        await recover(key, change);
      }
      return;
    }

    try {
      await change.refresh();
      put(key, undefined);
    } catch {
      await recover(key, change);
    }
  }

  async function recover(key: Key, change: Pending) {
    if (change.verifyAfterFailure && navigator.onLine) await verify(key, change);
    else put(key, { ...change, status: "unconfirmed" });
  }

  async function verify(key: Key, change: Pending) {
    put(key, { ...change, status: "checking" });
    try {
      let applied;
      try {
        applied = await (change.wasApplied ? change.wasApplied() : saveWasApplied(change.id));
      } catch (error) {
        if (!(error instanceof SaveRejected)) throw error;
        // The user is told to look at what Mera holds now, so it has to be on the screen.
        await change.refreshAfterRejection();
        change.onRejected(error);
        put(key, undefined);
        return;
      }
      if (applied) {
        await change.refresh();
        put(key, undefined);
      } else {
        put(key, { ...change, status: "retry" });
      }
    } catch {
      put(key, { ...change, status: "unconfirmed" });
    }
  }

  function check(key: Key) {
    const change = changes.get(key);
    if (change?.status === "unconfirmed") void verify(key, change);
  }

  const onOnline = useEffectEvent(() => {
    for (const key of changes.keys()) check(key);
  });
  useEffect(() => {
    const verify = () => onOnline();
    window.addEventListener("online", verify);
    return () => window.removeEventListener("online", verify);
  }, []);

  return {
    start: (key: Key, change: Change) => { void send(key, { ...change, id: crypto.randomUUID(), status: "saving" }); },
    // How one change is going, and what can be done about it.
    of: (key: Key) => {
      const change = changes.get(key);
      return {
        status: change?.status,
        check: () => check(key),
        retry: () => {
          if (change?.status === "retry") void send(key, change);
        },
        reset: () => put(key, undefined),
      };
    },
  };
}
