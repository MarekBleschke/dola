import type { NumberFormat, TypedNumber } from "@marekbleschke/ui";

const maxGrosz = 999_999_999_999;
const currency = new Intl.NumberFormat("pl-PL", { style: "currency", currency: "PLN", useGrouping: "always" });

// null represents a blank entry, and undefined represents invalid input.
export function parsePLN(input: string): number | null | undefined {
  const text = input.trim().replace(/^−/, "-");
  if (text === "") return null;
  const match = /^(-?)([0-9]+(?:[ \u00a0\u202f]+[0-9]+)*)(?:[,.]([0-9]{1,2}))?$/.exec(text);
  if (!match) return undefined;
  const [, sign, whole = "", fraction = ""] = match;
  const grosz = Number(whole.replace(/\s/g, "") + fraction.padEnd(2, "0"));
  if (grosz > maxGrosz) return undefined;
  return sign && grosz !== 0 ? -grosz : grosz;
}

// Like parsePLN, but undefined for a blank or negative amount too.
export function parseNonNegativePLN(input: string): number | undefined {
  const amount = parsePLN(input);
  return amount === null || amount === undefined || amount < 0 ? undefined : amount;
}

export function editablePLN(grosz: number | null): string {
  return grosz === null ? "" : (grosz / 100).toFixed(2).replace(".", ",");
}

export function displayPLN(grosz: number | null): string {
  return grosz === null ? "Brak kwoty" : currency.format(grosz / 100);
}

// Like editablePLN, with a space between every group of thousands.
export function groupedPLN(grosz: number | null): string {
  return editablePLN(grosz).replace(/\B(?=(?:[0-9]{3})+,)/g, " ");
}

// Amounts in the shared widgets' number fields. Their values are in grosz.
export const plnFormat: NumberFormat = { read: parsePLN, show: groupedPLN };

// What follows an amount, in a number field or a row.
export const plnUnit = "zł";

// Whole złoty without the grosz: "6 000 zł".
export function shortPLN(grosz: number): string {
  return `${groupedPLN(grosz).replace(/,00$/, "")} ${plnUnit}`;
}

// For an amount that has to be there and can't be negative.
export const invalidAmount = "Wpisz nieujemną kwotę w PLN z maksymalnie dwoma miejscami po przecinku, do 9 999 999 999,99 zł.";
// For an amount that can be negative.
export const unreadableAmount = "Wpisz kwotę w PLN z maksymalnie dwoma miejscami po przecinku, do 9 999 999 999,99 zł.";
// Shorter, for the narrow field of an amount edited in its row.
export const invalidRowAmount = "Wpisz nieujemną kwotę, np. 1\u00a0250,50.";
// For a row's amount that may be blank or negative.
export const unreadableRowAmount = "Wpisz kwotę, np. 1\u00a0250,50.";
// For an amount that has to be there and more than zero.
export const invalidPositiveAmount = "Wpisz kwotę większą od zera, z maksymalnie dwoma miejscami po przecinku, do 9 999 999 999,99 zł.";
// For the balance of a debt, which is what is owed.
export const negativeDebt = "Wpisz dodatnie saldo zobowiązania lub zero.";
export const isAmount = (value: TypedNumber): value is number => typeof value === "number" && value >= 0;
