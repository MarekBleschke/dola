// Class names that several widgets share. Not exported to apps.

export const focusLook = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ui-content";

// A short label in capitals.
export const captionLook = "text-ui-caption font-bold tracking-wider uppercase";

export const buttonLook = `inline-flex items-center justify-center enabled:cursor-pointer disabled:opacity-50 ${focusLook}`;

export const iconButtonLooks = {
  plain: "size-ui-icon-button rounded-lg text-ui-muted enabled:hover:bg-ui-selected enabled:hover:text-ui-content",
  main: "size-ui-control rounded-full bg-ui-main text-ui-on-main enabled:hover:bg-ui-main-hover",
  danger: "size-ui-icon-button rounded-lg text-ui-danger enabled:hover:bg-ui-selected",
};

// A short list that opens at a control: a dropdown's options or a menu's actions.
export const listLook = "max-h-(--available-height) max-w-(--available-width) overflow-y-auto overscroll-contain rounded-lg border border-ui-line bg-ui-panel p-1 text-ui-body text-ui-content shadow-lg outline-none";
export const listItemLook = "flex min-h-ui-control cursor-pointer items-center gap-2.5 rounded-md px-2.5 py-1 outline-none select-none wrap-anywhere data-disabled:cursor-default data-disabled:opacity-50 data-highlighted:bg-ui-selected";
