import type { TypedNumber } from "@marekbleschke/ui";

// The one place typed numbers are read, and numbers are rounded for display. The API
// sends exact values.

// Commas that group thousands. A group never starts with 0, so 0,125 is a decimal.
const grouped = /^[+-]?[1-9]\d{0,2}(?:,\d{3})+(?:\.\d*)?(?:e[+-]?\d+)?$/i;
const plain = /^[+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?$/i;

// Reads what is typed in any number field: null when it is blank, undefined when it
// can't be read. Correctly grouped commas group thousands, and any other single comma
// without a period is a decimal comma. It takes scientific notation because a field
// shows a very small or large saved value that way. Each field checks its own limits.
export function readNumber(text: string): TypedNumber {
  const trimmed = text.trim();
  if (!trimmed) return null;
  let normal = trimmed;
  if (grouped.test(trimmed)) normal = trimmed.replaceAll(",", "");
  else if (!trimmed.includes(".")) normal = trimmed.replace(",", ".");
  if (!plain.test(normal)) return undefined;
  const value = Number(normal);
  return Number.isFinite(value) ? value : undefined;
}

function formatNumber(value: number, decimals: number): string {
  const multiplier = 10 ** decimals;
  const rounded = (Math.sign(value) * Math.round(Math.abs(value) * multiplier)) / multiplier;
  if (Number.isInteger(rounded)) return String(rounded);
  return rounded.toFixed(decimals).replace(/0+$/, "");
}

export function formatMacro(value: number): string {
  return formatNumber(value, 1);
}

// For glanceable summaries where a tenth of a gram is noise.
export function formatMacroWhole(value: number): string {
  return formatNumber(value, 0);
}

const largerUnits: Record<string, string> = { g: "kg", ml: "L" };

// Display only: a g amount of 1000 or more reads as kg and an ml amount as L. The
// unit matches exactly, so a differently cased "G" stays as it was entered.
export function formatAmount(value: number, unit?: string): string {
  if (!unit) return formatNumber(value, 2);
  const larger = largerUnits[unit];
  if (larger && value >= 1000) return `${formatNumber(value / 1000, 2)} ${larger}`;
  return `${formatNumber(value, 2)} ${unit}`;
}

export function formatServings(value: number): string {
  return String(Number(value.toPrecision(6)));
}

// Summary cards use English digit grouping and keep at most one decimal.
export function formatSummaryNumber(value: number): string {
  return Number(formatNumber(value, 1)).toLocaleString("en-US", { maximumFractionDigits: 1 });
}
