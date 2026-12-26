import { MenuBar, PageShell } from "@marekbleschke/ui";
import { matchPath, useLocation, useNavigate } from "react-router";
import type { ReactNode } from "react";

const sections = [
  { label: "Intake", href: "/intake", section: "intake" },
  { label: "Plans", href: "/plans", section: "plans" },
  { label: "Recipes", href: "/recipes", section: "recipes" },
  { label: "Groceries", href: "/groceries", section: "groceries" },
  { label: "Foods", href: "/food-library", section: "foods" },
] as const;

function matches(path: string, pathname: string) {
  return matchPath({ path, end: false }, pathname) !== null;
}

function currentSection(pathname: string) {
  if (matches("/intake", pathname)) return "intake";
  if (matches("/plans", pathname) || matches("/meal-types", pathname) || matches("/guide", pathname)) return "plans";
  if (matches("/recipes", pathname)) return "recipes";
  if (matches("/groceries", pathname)) return "groceries";
  if (matches("/food-library", pathname)) return "foods";
  return undefined;
}

export function ZivaPage({ title, actions, children }: { title: string; actions?: ReactNode; children?: ReactNode }) {
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const current = currentSection(pathname);
  const links = sections.map(({ label, href, section }) => ({ label, href, isCurrent: current === section }));
  return <PageShell title={title} actions={actions} menu={<MenuBar label="Sections" links={links} onNavigate={navigate} />}>
    {children}
  </PageShell>;
}
