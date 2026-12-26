package domain

import (
	"regexp"
	"strings"
)

// MaxPastedLines is how many lines one paste can bring in, whether grocery
// items or recipe ingredients.
const MaxPastedLines = 50

// PastedLines splits pasted text into one line per thing it lists: every
// non-empty line once any list marker is removed. Pasting a list into a
// grocery list and into a recipe both go through it.
func PastedLines(text string) []string {
	lines := []string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(listMarker.ReplaceAllString(line, ""))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// listMarker matches the bullets, checkboxes and numbers at the start of a
// pasted line, including stacked ones such as "- [ ] milk". Numbering needs
// whitespace or the end of the line after it, so that "1.5kg flour" keeps its
// amount.
var listMarker = regexp.MustCompile(`^\s*(?:(?:[-*•☐☑✓]|\[[ xX]\]|\d+[.)](?:\s|$))\s*)+`)
