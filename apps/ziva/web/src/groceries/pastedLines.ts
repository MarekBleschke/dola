// Pasting a list offline reads the text the way the server's paste does, but
// keeps each line as typed: the server reads amounts and units once it gets
// each line as a waiting add. The marker and limit copy domain.PastedLines in
// internal/mealprep/domain/pasted_lines.go, and the reasons handAddedItems in
// internal/mealprep/app/grocery_paste.go.

// How many grocery items one paste can bring in (domain.MaxPastedLines).
export const maxPastedLines = 50;

// The bullets, checkboxes and numbers at the start of a pasted line, including
// stacked ones such as "- [ ] milk". Numbering needs whitespace or the end of
// the line after it, so that "1.5kg flour" keeps its amount.
const listMarker = /^\s*(?:(?:[-*•☐☑✓]|\[[ xX]\]|\d+[.)](?:\s|$))\s*)+/u;

// The lines a paste adds, one per non-empty line once its list marker is removed.
export function pastedLines(text: string): string[] {
  const lines = text.split("\n").map((line) => line.replace(listMarker, "").trim()).filter((line) => line !== "");
  if (lines.length > maxPastedLines) throw new Error(`At most ${maxPastedLines} grocery items can be added at once.`);
  if (lines.length === 0) throw new Error("Use a name and an amount greater than zero; recipe items need an amount.");
  return lines;
}
