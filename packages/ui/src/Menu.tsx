import { Menu as BaseMenu } from "@base-ui/react/menu";
import type { ReactNode } from "react";
import { buttonLook, iconButtonLooks, listItemLook, listLook } from "./looks";

export type MenuAction = {
  label: string;
  onSelect: () => void;
  icon?: ReactNode;
  // danger removes something.
  kind?: "plain" | "danger";
  disabled?: boolean;
};

export type MenuProps = {
  // Spoken, and shown as a tooltip. Names the item too, such as "More for Week 12".
  label: string;
  icon: ReactNode;
  actions: MenuAction[];
  disabled?: boolean;
};

// An icon button that opens a short list of actions.
export function Menu({ label, icon, actions, disabled }: MenuProps) {
  return (
    <BaseMenu.Root disabled={disabled}>
      <BaseMenu.Trigger aria-label={label} title={label} className={`${buttonLook} shrink-0 ${iconButtonLooks.plain} data-popup-open:bg-ui-selected`}>{icon}</BaseMenu.Trigger>
      <BaseMenu.Portal data-ui-popup>
        <BaseMenu.Positioner align="end" sideOffset={4} className="outline-none">
          <BaseMenu.Popup className={`${listLook} min-w-40`}>
            {actions.map((action) => (
              <BaseMenu.Item key={action.label} disabled={action.disabled} onClick={action.onSelect} className={`${listItemLook} ${action.kind === "danger" ? "text-ui-danger" : ""}`}>
                {action.icon}{action.label}
              </BaseMenu.Item>
            ))}
          </BaseMenu.Popup>
        </BaseMenu.Positioner>
      </BaseMenu.Portal>
    </BaseMenu.Root>
  );
}
