import type { MouseEventHandler, ReactNode, Ref } from "react";
import { buttonLook, iconButtonLooks } from "./looks";
import { press } from "./press";

type ActionProps = {
  // Submits the form it is in, or only runs onClick, which is the default.
  type?: "button" | "submit";
  disabled?: boolean;
  onClick?: MouseEventHandler<HTMLButtonElement>;
};

const frame = "min-h-ui-control gap-1.5 rounded-lg border px-3.5 py-1 text-ui-body";

const buttonKinds = {
  plain: `${frame} border-ui-line-strong text-ui-content enabled:hover:bg-ui-tint`,
  main: `${frame} border-ui-main bg-ui-main text-ui-on-main enabled:hover:border-ui-main-hover enabled:hover:bg-ui-main-hover`,
  danger: `${frame} border-transparent text-ui-danger enabled:hover:bg-ui-tint`,
  text: "min-h-6 min-w-6 gap-1 rounded-sm text-left text-ui-small tabular-nums underline decoration-ui-line-strong underline-offset-3 enabled:hover:text-ui-content enabled:hover:decoration-ui-content",
};

export type ButtonProps = ActionProps & {
  children: ReactNode;
  ref?: Ref<HTMLButtonElement>;
  label?: string;
  // Shown before the text.
  icon?: ReactNode;
  // main is the one main action of a screen or popup. danger removes something. text is a
  // lesser action among a row's small texts, such as its second value or its notes.
  kind?: keyof typeof buttonKinds;
  // For a button that chooses one of several, such as a month: whether it is the chosen
  // one, which is filled with the main colour.
  isPressed?: boolean;
};

export function Button({ ref, children, label, icon, kind = "plain", isPressed, type = "button", disabled, onClick }: ButtonProps) {
  return (
    <button ref={ref} type={type} aria-label={label} aria-pressed={isPressed} disabled={disabled} onClick={press(onClick)} className={`${buttonLook} font-semibold ${buttonKinds[isPressed ? "main" : kind]}`}>
      {icon}
      {children}
    </button>
  );
}

export type IconButtonProps = ActionProps & {
  // Spoken, and shown as a tooltip. Names the item too, such as "Edit: Rent".
  label: string;
  icon: ReactNode;
  // main is the round, filled button that adds something.
  kind?: keyof typeof iconButtonLooks;
  // For a button that shows and hides a part of the screen: whether it shows now.
  isExpanded?: boolean;
};

export function IconButton({ label, icon, kind = "plain", type = "button", isExpanded, disabled, onClick }: IconButtonProps) {
  return (
    <button type={type} aria-label={label} title={label} aria-expanded={isExpanded} disabled={disabled} onClick={press(onClick)} className={`${buttonLook} shrink-0 aria-expanded:bg-ui-selected aria-expanded:text-ui-content ${iconButtonLooks[kind]}`}>
      {icon}
    </button>
  );
}
