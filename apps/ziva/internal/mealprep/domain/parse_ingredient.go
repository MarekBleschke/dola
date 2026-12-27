package domain

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// The warnings a parsed line can raise. The parser still reads a line it warns
// about, though an amount of zero is one that can't be saved.
const (
	CodeMalformedAmount diagnostics.Code = "malformed_amount"
	CodeZeroAmount      diagnostics.Code = "zero_amount"
	CodeUnitLikeName    diagnostics.Code = "unit_like_name"
)

// The fields of the parsed ingredient a parse warning applies to.
const (
	parsedNameLocation   = "name"
	parsedAmountLocation = "amount"
)

// malformedAmountFormat explains the amount grammar to an author whose line
// began with a digit or a fraction but did not match it.
const malformedAmountFormat = `Couldn't read the amount in %q. Try "300g flour" or "2 onions". Saved as a name.`

// zeroAmountFormat explains why an amount that was read still needs fixing.
const zeroAmountFormat = `The amount in %q is 0, which can't be saved. Give an amount above 0, such as "300g flour".`

// noUnitMark is the spelling that says an amount has no unit, as in "1 x carrot".
// It carries no unit in the parsed ingredient, so the amount prints as a bare
// number.
const noUnitMark = "x"

// unitLikeNameFormat explains why a name looks like a mis-parse.
const unitLikeNameFormat = `ingredient name %q starts with %q, which looks like a unit; ` +
	`a unit goes right after the amount with no space (e.g. "500ml milk")`

// unitLikeWords are the words, in lower case, that are far more likely to be a
// misplaced unit than the start of an ingredient name. The grammar itself takes
// any run of letters as a unit, so this list only decides what gets a warning.
var unitLikeWords = map[string]bool{
	"g": true, "gram": true, "grams": true, "dag": true,
	"kg": true, "kilo": true, "kilos": true, "kilogram": true, "kilograms": true,
	"mg": true, "oz": true, "ounce": true, "ounces": true,
	"lb": true, "lbs": true, "pound": true, "pounds": true,
	"ml": true, "cl": true, "dl": true, "l": true,
	"litre": true, "litres": true, "liter": true, "liters": true,
	"tsp": true, "teaspoon": true, "teaspoons": true,
	"tbsp": true, "tablespoon": true, "tablespoons": true,
	"cup": true, "cups": true, "pinch": true, "pcs": true,
}

// ParseIngredient parses a quick-add line such as "500ml milk" into an
// Ingredient.
//
// A line with no leading amount is a name with an implicit amount of 1. A
// leading number is an amount, and a run of letters glued to it is the unit;
// whitespace between them means the amount has no unit. Fractions are not read
// as amounts. A line that begins with a fraction, or with a digit but does not
// match the grammar, keeps its text as the name, takes an amount of 1, and
// yields a warning. So does a name that starts with a unit-like word, which is
// likely a mis-parse such as "500 ml milk". An amount of zero is read as
// written and yields a warning.
//
// Empty text yields a zero Ingredient and no warning.
func ParseIngredient(text string) (Ingredient, []diagnostics.Diagnostic[string]) {
	ingredient, malformed := parseLine(text)

	report := &diagnostics.Report[string]{}
	if malformed != "" {
		report.Warn(CodeMalformedAmount, parsedNameLocation, malformed)
	}
	if ingredient.Name != "" && ingredient.Amount == 0 {
		report.Warn(CodeZeroAmount, parsedAmountLocation, fmt.Sprintf(zeroAmountFormat, strings.TrimSpace(text)))
	}
	if word, _ := splitUnit(ingredient.Name); unitLikeWords[strings.ToLower(word)] {
		report.Warn(CodeUnitLikeName, parsedNameLocation, fmt.Sprintf(unitLikeNameFormat, ingredient.Name, word))
	}
	return ingredient, report.Warnings()
}

// parseLine applies the grammar. The returned string explains why a line didn't
// match it, and is empty when it did.
func parseLine(text string) (Ingredient, string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Ingredient{}, ""
	}

	if !isASCIIDigit(text[0]) {
		if startsWithFraction(text) {
			return malformedIngredient(text)
		}
		return Ingredient{Name: text, Amount: 1}, ""
	}

	amount, rest, ok := splitAmount(text)
	if !ok || rest == "" {
		return malformedIngredient(text)
	}

	switch first, _ := utf8.DecodeRuneInString(rest); {
	case unicode.IsLetter(first):
		return parseUnitAndName(text, amount, rest)
	case unicode.IsSpace(first):
		return parseAmountAndName(text, amount, rest)
	default:
		return malformedIngredient(text)
	}
}

// parseUnitAndName handles an amount with a unit glued to it. The unit is the
// run of letters following the amount and must end at whitespace.
func parseUnitAndName(text string, amount float64, rest string) (Ingredient, string) {
	unit, after := splitUnit(rest)
	if after != "" {
		if next, _ := utf8.DecodeRuneInString(after); !unicode.IsSpace(next) {
			return malformedIngredient(text)
		}
	}

	name := strings.TrimSpace(after)
	if name == "" {
		return malformedIngredient(text)
	}

	if strings.EqualFold(unit, noUnitMark) {
		return Ingredient{Name: name, Amount: amount}, ""
	}
	return Ingredient{Name: name, Amount: amount, Unit: unit}, ""
}

// parseAmountAndName handles an amount separated from the rest by whitespace,
// which has no unit. A leading "x" token says so explicitly and is dropped;
// anything else is part of the name.
func parseAmountAndName(text string, amount float64, rest string) (Ingredient, string) {
	name := strings.TrimSpace(rest)
	// The number before a fraction is only part of the amount, as in "1 1/2".
	if startsWithFraction(name) {
		return malformedIngredient(text)
	}
	if fields := strings.Fields(name); len(fields) > 0 && strings.EqualFold(fields[0], noUnitMark) {
		name = strings.TrimSpace(strings.TrimPrefix(name, fields[0]))
	}
	if name == "" {
		return malformedIngredient(text)
	}
	return Ingredient{Name: name, Amount: amount}, ""
}

// malformedIngredient keeps the whole line as the ingredient name and explains why.
func malformedIngredient(text string) (Ingredient, string) {
	return Ingredient{Name: text, Amount: 1}, fmt.Sprintf(malformedAmountFormat, text)
}

// splitAmount reads the leading amount from s and returns it with the text
// that follows. A comma is a decimal separator. ok is false when the leading
// digits do not parse as a number.
func splitAmount(s string) (amount float64, rest string, ok bool) {
	end := 0
	for end < len(s) && isASCIIDigit(s[end]) {
		end++
	}
	// A decimal part counts only when a digit follows the separator, so that
	// "3." keeps its trailing period as the character after the amount.
	if end+1 < len(s) && (s[end] == '.' || s[end] == ',') && isASCIIDigit(s[end+1]) {
		end++
		for end < len(s) && isASCIIDigit(s[end]) {
			end++
		}
	}

	amount, err := strconv.ParseFloat(normalizeDecimal(s[:end]), 64)
	if err != nil {
		return 0, "", false
	}
	return amount, s[end:], true
}

// startsWithFraction reports whether s starts with a fraction, written as one
// character such as "½" or as two numbers around a slash or a fraction slash.
func startsWithFraction(s string) bool {
	switch first, _ := utf8.DecodeRuneInString(s); {
	case first >= '¼' && first <= '¾', first >= '⅐' && first <= '⅟', first == '↉':
		return true
	}
	rest := strings.TrimLeft(s, "0123456789")
	if rest == s {
		return false
	}
	after, found := strings.CutPrefix(rest, "/")
	if !found {
		after, found = strings.CutPrefix(rest, "\u2044") // the fraction slash
	}
	return found && after != "" && isASCIIDigit(after[0])
}

// splitUnit reads the leading run of letters from s and returns it with the
// text that follows.
func splitUnit(s string) (unit, rest string) {
	for i, r := range s {
		if !unicode.IsLetter(r) {
			return s[:i], s[i:]
		}
	}
	return s, ""
}

// isASCIIDigit reports whether b is one of the digits ParseFloat accepts.
func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// normalizeDecimal replaces the first comma with a period to handle
// European-style decimal separators (e.g., "22,5" -> "22.5").
func normalizeDecimal(s string) string {
	return strings.Replace(s, ",", ".", 1)
}
