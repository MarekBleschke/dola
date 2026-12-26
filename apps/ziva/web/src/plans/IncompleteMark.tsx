import { StatusPill } from "@marekbleschke/ui";

// Marks macros that leave out a placeholder or a recipe with unknown macros.
export function IncompleteMark() {
  return <StatusPill kind="caution">Incomplete</StatusPill>;
}
