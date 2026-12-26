import { Tabs as BaseTabs } from "@base-ui/react/tabs";
import type { ReactNode } from "react";
import { focusLook } from "./looks";

export type TabsProps<Id extends string = string> = {
  // Spoken name of the tab list.
  label: string;
  // The first tab is selected when the widget opens. Use stable IDs across renders.
  value?: Id;
  onChange?: (id: Id) => void;
  tabs: readonly { id: Id; label: string; content: ReactNode }[];
};

// One of several panels. The tab strip wraps when the labels need more room.
export function Tabs<Id extends string>({ label, tabs, value, onChange }: TabsProps<Id>) {
  return (
    <BaseTabs.Root defaultValue={tabs[0]?.id} value={value} onValueChange={(id) => { const tab = tabs.find((entry) => entry.id === id); if (tab) onChange?.(tab.id); }}>
      <BaseTabs.List aria-label={label} activateOnFocus className="flex flex-wrap gap-1 border-b border-ui-line pb-1">
        {tabs.map((tab) => (
          <BaseTabs.Tab key={tab.id} value={tab.id} className={`min-h-ui-control min-w-0 flex-auto cursor-pointer rounded-lg px-2 py-1 text-ui-label font-semibold text-ui-muted wrap-anywhere hover:bg-ui-tint data-active:bg-ui-main data-active:text-ui-on-main ${focusLook}`}>
            {tab.label}
          </BaseTabs.Tab>
        ))}
      </BaseTabs.List>
      {tabs.map((tab) => (
        <BaseTabs.Panel key={tab.id} value={tab.id} className={`min-w-0 pt-3 ${focusLook}`}>
          {tab.content}
        </BaseTabs.Panel>
      ))}
    </BaseTabs.Root>
  );
}
