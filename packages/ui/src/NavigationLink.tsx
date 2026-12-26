import type { ReactNode } from "react";
import { pressLink, type LinkPress } from "./link";
import { focusLook, iconButtonLooks } from "./looks";

export type NavigationLinkProps = Omit<LinkPress, "disabled"> & {
  href: string;
  current?: boolean;
  emphasized?: boolean;
} & ({ icon: ReactNode; label: string; children?: never } | { children: ReactNode; icon?: never; label?: never });

// A direct link between views, with room for a short label on each line.
export function NavigationLink({ href, label, onNavigate, current, emphasized, icon, children }: NavigationLinkProps) {
  const look = icon
    ? `flex shrink-0 items-center justify-center hover:bg-ui-selected ${iconButtonLooks.plain}`
    : `flex min-h-ui-control min-w-0 flex-col items-center justify-center rounded-lg py-1 text-ui-label
       ${current ? "bg-ui-main text-ui-on-main" : "text-ui-content hover:bg-ui-tint"}
       ${emphasized ? "font-bold ring-2 ring-inset ring-ui-line-strong" : ""}`;
  return <a href={href} aria-label={label} aria-current={current ? "page" : undefined}
    onClick={pressLink(href, { onNavigate })} className={`${look} ${focusLook}`}>{icon ?? children}</a>;
}
