import type { MouseEventHandler } from "react";

// Safari doesn't focus a button that is pressed, and a popup returns the focus to
// what had it when the popup opened. Enter in a field also presses its form's button,
// with no pointer, and the field keeps the focus then.
export function press(onClick: MouseEventHandler<HTMLButtonElement> | undefined): MouseEventHandler<HTMLButtonElement> {
  return (event) => {
    if (event.detail > 0 || document.activeElement === document.body) event.currentTarget.focus({ preventScroll: true });
    onClick?.(event);
  };
}
