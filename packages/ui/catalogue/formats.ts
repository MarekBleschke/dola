import type { NumberFormat } from "../src";

// A number format as an app would write one. The tests use these too.
function format(locale: string, decimal: string, groups: RegExp, fractionDigits: { minimumFractionDigits?: number; maximumFractionDigits: number }): NumberFormat {
  const formatter = new Intl.NumberFormat(locale, { ...fractionDigits, useGrouping: "always" });
  return {
    read(text) {
      const typed = text.trim().replace("−", "-").replace(groups, "").replace(decimal, ".");
      if (typed === "") return null;
      return /^-?\d+(\.\d+)?$/.test(typed) ? Number(typed) : undefined;
    },
    show: (value) => formatter.format(value),
  };
}

const money = { minimumFractionDigits: 2, maximumFractionDigits: 2 };
const plain = { maximumFractionDigits: 2 };

export const polishAmount = format("pl-PL", ",", /\s/g, money);
export const englishAmount = format("en-GB", ".", /,/g, money);
export const englishNumber = format("en-GB", ".", /,/g, plain);
