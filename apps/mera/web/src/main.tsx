import { MenuBar, PageShell, PopupOpened } from "@marekbleschke/ui";
import { QueryClientProvider } from "@tanstack/react-query";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, RouterProvider } from "react-router";
import { withScreen } from "./navigation/address";
import type { Screen } from "./navigation/address";
import { HeldBackNotice } from "./navigation/held-back-notice";
import { useNavigation } from "./navigation/navigation";
import { BillsScreen } from "./bills/bills";
import { BudgetScreen } from "./budget/budget";
import { FWNScreen } from "./fwn/fwn";
import "./index.css";
import { MonthScreen } from "./month/month-screen";
import { queryClient } from "./reads/client";
import { SnapshotScreen } from "./snapshot/snapshot";

const titles: Record<Screen, string> = {
  budget: "Budżet",
  snapshot: "Salda na koniec miesiąca",
  fwn: "Plan roczny FWN",
  oplaty: "Opłaty miesięczne",
};

const menu: [Screen, string][] = [
  ["budget", "Budżet"],
  ["snapshot", "Salda"],
  ["fwn", "FWN"],
  ["oplaty", "Opłaty"],
];

function App() {
  const { address, screen, month, visit, openScreen, pickMonth, openLink, reportBusy, busy, isHeldBack, onPopupOpened } = useNavigation(router);
  const links = menu.map(([item, label]) => ({ label, href: withScreen(address, item), isCurrent: item === screen }));

  return (
    <PopupOpened value={onPopupOpened}>
      <PageShell title={titles[screen]} menu={<MenuBar label="Widok" links={links} onNavigate={openScreen} disabled={busy} />}>
        {screen === "budget" || screen === "snapshot" ? (
          <MonthScreen month={month} visit={visit} onMonth={pickMonth} onBusyChange={reportBusy}>
            {(content) => screen === "budget" ? <BudgetScreen {...content} onOpen={openLink} /> : <SnapshotScreen {...content} onOpen={openLink} />}
          </MonthScreen>
        )
          : screen === "fwn" ? <FWNScreen month={month} onMonth={pickMonth} onBusyChange={reportBusy} />
            : <BillsScreen month={month} onMonth={pickMonth} onBusyChange={reportBusy} />}
        <HeldBackNotice isHeldBack={isHeldBack} busy={busy} />
      </PageShell>
    </PopupOpened>
  );
}

// Back can be held only in a router made this way. Mera has one path: what is open is in the query.
const router = createBrowserRouter([{ path: "*", Component: App }]);

const root = document.getElementById("root");
if (!root) throw new Error("Missing root element");
createRoot(root).render(
  <QueryClientProvider client={queryClient}>
    <RouterProvider router={router} useTransitions={false} />
  </QueryClientProvider>,
);
