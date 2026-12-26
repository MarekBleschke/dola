import { pressLink, type LinkPress } from "./link";
import { focusLook } from "./looks";

export type TextLinkProps = LinkPress & {
  href: string;
  // Where it leads, such as "Balances · March 2026".
  children: string;
};

// A link within a text, such as where to fix what a message is about. It takes the text's
// colour and size. The screens' own links are in the MenuBar.
export function TextLink({ href, children, onNavigate, disabled }: TextLinkProps) {
  return (
    <a href={href} aria-disabled={disabled || undefined} onClick={pressLink(href, { onNavigate, disabled })}
      className={`wrap-anywhere rounded-sm font-semibold underline underline-offset-3 ${focusLook} ${disabled ? "cursor-default opacity-50" : ""}`}>{children}</a>
  );
}
