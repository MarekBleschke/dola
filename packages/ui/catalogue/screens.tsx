import { createContext, useContext, useState } from "react";
import { EditableValue, IconButton, List, ListSection, Menu, MenuBar, Message, MoreIcon, PageShell, PlusIcon, Row, StatusPill, SummaryCard } from "../src";
import { englishAmount } from "./formats";
import { BillsExample } from "./lists";
import { checkAmount } from "./popups";

// The theme and main colour chosen in the catalogue.
export const LookContext = createContext({ theme: "", app: "" });

const ignore = () => undefined;

export function MenuBarExample({ labels, start, disabled }: { labels: string[]; start: number; disabled?: boolean }) {
  const [current, setCurrent] = useState(`#${labels[start]}`);
  return <MenuBar label={`Screens, with ${labels.length} ${disabled ? "disabled " : ""}links`} links={labels.map((label) => ({ label, href: `#${label}`, isCurrent: current === `#${label}` }))} onNavigate={setCurrent} disabled={disabled} />;
}

function BudgetScreen() {
  return (
    <PageShell title="Budget" menu={<MenuBarExample labels={["Budget", "Balances", "Goals", "Plans", "Bills"]} start={0} />} actions={<Menu label="More for the budget" icon={<MoreIcon />} actions={[{ label: "Copy", onSelect: ignore }]} />}>
      <SummaryCard label="Left · March 2026" figure="£123,456,789,012.34" status={<StatusPill kind="danger">Missing: Broadband, and the second of two names that are far too long for one line</StatusPill>} actions={<IconButton kind="main" label="Add a bill" icon={<PlusIcon />} />} />
      <BillsExample />
      <ListSection title="Other" total="£12.50"><List><Row name="Coffee" value={<EditableValue label="Coffee" value={12.5} format={englishAmount} unit="£" check={checkAmount} onSave={ignore} />} /></List></ListSection>
    </PageShell>
  );
}

// Whole pages, each shown on its own address, as a page has only one main part.
export const screens = {
  "A whole screen": <BudgetScreen />,
  Plain: <PageShell title="Recipes"><Message kind="empty">No recipes yet</Message></PageShell>,
  Long: <PageShell title="A title so long that it needs several lines, with Donaudampfschifffahrtsgesellschaftskapitänsmütze in it" actions={<IconButton label="Add a recipe" kind="main" icon={<PlusIcon />} />} />,
};

export function Screen({ name }: { name: keyof typeof screens }) {
  const look = useContext(LookContext);
  const address = `?${new URLSearchParams({ screen: name, ...look }).toString()}`;
  // A new key, as a changed address would add a step to the browser's history.
  return <iframe key={address} title={`Page shell: ${name}`} src={address} className="h-96 w-full max-w-[412px] rounded-lg border border-ui-line-strong" />;
}
