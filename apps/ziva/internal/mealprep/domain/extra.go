package domain

import "strings"

// Extra is one standing grocery entry, separate from recipes and plans.
type Extra struct {
	ID     int64
	Name   string
	Amount *float64
	Unit   string
}

// ParseExtra shares the ingredient grammar but preserves an absent amount.
// Extras never produce warnings.
func ParseExtra(text string) Extra {
	text = strings.TrimSpace(text)
	ingredient, malformed := parseLine(text)
	extra := Extra{Name: ingredient.Name, Unit: ingredient.Unit}
	// Only a successful leading numeric parse has an explicit amount.
	if len(text) > 0 && isASCIIDigit(text[0]) && malformed == "" && ingredient.Name != "" {
		amount := ingredient.Amount
		extra.Amount = &amount
	}
	return extra
}
