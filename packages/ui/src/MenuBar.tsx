import { pressLink, type LinkPress } from "./link";
import { focusLook } from "./looks";

export type MenuLink = {
  // One short word, so that all the links fit on one line of a phone.
  label: string;
  href: string;
  isCurrent?: boolean;
};

export type MenuBarProps = LinkPress & {
  // Spoken, such as "Screens".
  label: string;
  links: MenuLink[];
};

export function MenuBar({ label, links, onNavigate, disabled }: MenuBarProps) {
  return (
    <nav aria-label={label} className="flex w-full gap-0.75 rounded-xl border border-ui-line bg-ui-tint p-0.75">
      {links.map(({ label: text, href, isCurrent }) => (
        <a key={href} href={href} aria-current={isCurrent ? "page" : undefined} aria-disabled={disabled || undefined} onClick={pressLink(href, { onNavigate, disabled })}
          className={`flex min-h-ui-control min-w-0 flex-auto items-center justify-center rounded-lg px-1 text-ui-label font-semibold ${focusLook} ${isCurrent ? "bg-ui-main text-ui-on-main" : "text-ui-muted"} ${disabled ? "cursor-default opacity-50" : isCurrent ? "" : "hover:bg-ui-selected hover:text-ui-content"}`}>
          <span className="truncate">{text}</span>
        </a>
      ))}
    </nav>
  );
}
