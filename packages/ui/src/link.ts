import type { MouseEvent } from "react";

export type LinkPress = {
  // Opens a pressed link without loading the page again, with the app's router or its
  // own state. A press that asks for a new tab or window stays with the browser.
  onNavigate?: (href: string) => void;
  // Keeps the user on this screen, such as while a save runs. The link stays in place and
  // keeps the focus, and can still be opened in a new tab.
  disabled?: boolean;
};

// Shared by the links, and not exported to apps.
export function pressLink(href: string, { onNavigate, disabled }: LinkPress) {
  return (event: MouseEvent) => {
    if (event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    if (disabled || onNavigate) event.preventDefault();
    if (!disabled) onNavigate?.(href);
  };
}
