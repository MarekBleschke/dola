import type { ReactNode } from "react";

export type PageShellProps = {
  title: string;
  // The app's MenuBar, above the title.
  menu?: ReactNode;
  // Beside the title, such as a Menu for the whole screen.
  actions?: ReactNode;
  // What the screen is for, such as a month and its lock, then its content.
  children?: ReactNode;
};

// A whole screen: the page's main part, in one column that stays readable when wide.
export function PageShell({ title, menu, actions, children }: PageShellProps) {
  return (
    <main className="mx-auto grid w-full max-w-3xl grid-cols-[minmax(0,1fr)] gap-4.5 px-4 pt-4 pb-12 text-ui-body text-ui-content wrap-anywhere sm:pt-6">
      {menu}
      <div className="flex items-center justify-between gap-3">
        <h1 className="min-w-0 text-ui-page leading-tight font-bold">{title}</h1>
        {actions && <div className="flex shrink-0 items-center gap-1.5">{actions}</div>}
      </div>
      {children}
    </main>
  );
}
