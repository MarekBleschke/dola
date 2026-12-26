import type { ReactNode } from "react";

// Keep the inputs aligned even when a label wraps or one field has an error.
export function IngredientFields({ children, action }: { children: ReactNode; action?: ReactNode }) {
  return <div className="grid min-w-0 grid-cols-[3.5rem_3rem_minmax(0,1fr)] gap-x-1.5 gap-y-1.5 sm:grid-cols-[5.5rem_5rem_minmax(0,1fr)] [&>div]:row-span-3 [&>div]:grid-rows-subgrid">
    {children}
    {action && <span className="col-start-4 row-start-2 self-center">{action}</span>}
  </div>;
}
