import { newKey } from "../useRequestKey";

// createAddKeys keeps the request key of each day or meal being added until ziva
// answers that it saved it, so that an add whose answer was lost is saved once when
// it is tried again.
//
// An add is the same one when it has the same content and either
// - the same new row, as when a popup that is still open saves it again. The plan may
//   have been refreshed since, and show it already;
// - or the same revision of the plan, as when its button is pressed again. A newer
//   plan shows whether the first one was saved, so from then on it is another add.
export function createAddKeys() {
  const keys = new Map<string, string>();
  return {
    keyFor(rowId: number, revision: number, content: unknown) {
      const names = [JSON.stringify({ rowId, content }), JSON.stringify({ revision, content })];
      const key = names.map((name) => keys.get(name)).find((known) => known !== undefined) ?? newKey();
      for (const name of names) keys.set(name, key);
      return key;
    },
    // Call when the add is settled: the same one after that is a new add.
    forget(settled: string) {
      for (const [name, key] of keys) if (key === settled) keys.delete(name);
    },
  };
}
