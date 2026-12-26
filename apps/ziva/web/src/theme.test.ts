import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const source = import.meta.dirname;
const palette = "neutral|red|amber|green|white|black|gray|slate|zinc|stone|orange|yellow|lime|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose";
const rawPaletteClass = new RegExp(`(?<![\\w-])(?:[\\w\\[\\]=-]+:)*(?:bg|text|border(?:-[trblxy])?|ring|outline|divide|placeholder|from|via|to|accent|caret|fill|stroke|decoration|shadow)-(?:${palette})(?:-\\d{2,3})?(?:/\\d+)?(?![\\w-])`, "g");

function componentFiles() {
  return readdirSync(source, { recursive: true, encoding: "utf8" })
    .filter((path) => /\.tsx?$/.test(path) && !/\.test\.tsx?$/.test(path) && !path.endsWith(".d.ts"));
}

describe("colours come from the theme tokens", () => {
  it("leaves no raw Tailwind palette classes in component code", () => {
    const found = componentFiles().flatMap((path) =>
      (readFileSync(join(source, path), "utf8").match(rawPaletteClass) ?? []).map((name) => `${path}: ${name}`),
    );
    expect(found).toEqual([]);
  });

  it("keeps literal colours in global CSS to the token definitions", () => {
    const outsideDefinitions = readFileSync(join(source, "index.css"), "utf8")
      .split("\n")
      .filter((line) => !/^\s*--color-[\w-]+:/.test(line));
    const literal = new RegExp(`#[0-9a-f]{3,8}\\b|\\b(?:rgba?|hsla?|oklch|oklab|lab|lch|hwb|color-mix)\\(|--color-(?:${palette})\\b|:\\s*(?:white|black)\\b`, "i");
    expect(outsideDefinitions.filter((line) => literal.test(line))).toEqual([]);
  });
});
