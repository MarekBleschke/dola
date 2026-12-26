import { isMonth } from "../calendar/calendar";

export type Screen = "budget" | "snapshot" | "fwn" | "oplaty";

// The screens' names in `?widok=`. Budżet opens without one.
const names: Record<Exclude<Screen, "budget">, string> = { snapshot: "salda", fwn: "fwn", oplaty: "oplaty" };

export function screenIn(search: string): Screen {
  const name = new URLSearchParams(search).get("widok");
  return (Object.keys(names) as (keyof typeof names)[]).find((screen) => names[screen] === name) ?? "budget";
}

export function monthIn(search: string): string | undefined {
  const month = new URLSearchParams(search).get("miesiac");
  return month && isMonth(month) ? month : undefined;
}

export function withScreen(search: string, screen: Screen): string {
  const params = new URLSearchParams(search);
  if (screen === "budget") params.delete("widok");
  else params.set("widok", names[screen]);
  return address(params);
}

export function withMonth(search: string, month: string): string {
  const params = new URLSearchParams(search);
  params.set("miesiac", month);
  return address(params);
}

export function monthAddress(screen: Screen, month: string): string {
  return withMonth(screen === "budget" ? "" : `?widok=${names[screen]}`, month);
}

function address(params: URLSearchParams) {
  const search = params.toString();
  return search ? `/?${search}` : "/";
}
