// The one place numbers are rounded for display. The API sends exact values.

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
