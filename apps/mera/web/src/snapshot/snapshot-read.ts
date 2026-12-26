import { useRead } from "../reads/reads";
import { readSnapshot } from "./api";

// A month's Salda, for the screen itself and for the screens that offer its items.
export function useSnapshot(month: string, options?: Parameters<typeof useRead>[2]) {
  return useRead(`snapshot/${month}`, (signal) => readSnapshot(month, signal), options);
}
