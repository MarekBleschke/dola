package domain

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// FoodID identifies a food. Ids of deleted foods are never reused.
type FoodID int64

// Basis is the unit a food's macros are given per 100 of, and the unit its
// portions are measured in.
type Basis string

const (
	// BasisGrams gives macros per 100 g.
	BasisGrams Basis = "g"
	// BasisMillilitres gives macros per 100 ml.
	BasisMillilitres Basis = "ml"
)

// Food is a thing to eat with macros per 100 g or 100 ml, maybe a barcode,
// and named portions. It is the user's own copy, however it was made.
type Food struct {
	ID   FoodID
	Name string
	// Basis says whether Macros are per 100 g or per 100 ml.
	Basis Basis
	// Macros are per 100 of the basis unit.
	Macros Macros
	// Barcode is a GTIN-14, or empty when the food has none. No two foods
	// share one.
	Barcode string
	// CatalogKey is the key of the Catalog product the food was copied from,
	// or empty when it wasn't. No two foods share one.
	CatalogKey string
	// Portions are named measures in the basis unit, never nil once tidied.
	Portions []Portion
	// Revision counts the saves of a stored food, from 1. A draft has none.
	Revision int64
}

// Portion is a named measure of a food, such as "łyżka" = 10 g.
type Portion struct {
	Name string
	// Amount is in the food's basis unit.
	Amount float64
}

// Tidied returns the food with the space around its text removed and a
// readable barcode turned into its GTIN-14. A barcode that can't be read is
// left as typed, for Validate to report.
func (f Food) Tidied() Food {
	f.Name = strings.TrimSpace(f.Name)
	f.Barcode = strings.TrimSpace(f.Barcode)
	if gtin, err := NormalizeGTIN(f.Barcode); err == nil {
		f.Barcode = gtin.GTIN14
	}
	portions := make([]Portion, 0, len(f.Portions))
	for _, portion := range f.Portions {
		portion.Name = strings.TrimSpace(portion.Name)
		portions = append(portions, portion)
	}
	f.Portions = portions
	return f
}

// Validate reports every problem that stops the food being saved. Locations
// are paths into the food document. Whether another food has the barcode is
// for the use case to check.
func (f Food) Validate() *diagnostics.Report[string] {
	report := &diagnostics.Report[string]{}
	if strings.TrimSpace(f.Name) == "" {
		report.Fail("name", "Enter a food name.")
	}
	if f.Basis != BasisGrams && f.Basis != BasisMillilitres {
		report.Fail("basis", "Choose per 100 g or per 100 ml.")
	}
	for _, value := range []struct {
		location string
		amount   float64
	}{
		{"macros.calories", f.Macros.Calories},
		{"macros.protein", f.Macros.Protein},
		{"macros.carbs", f.Macros.Carbs},
		{"macros.fat", f.Macros.Fat},
	} {
		if !(value.amount >= 0) || math.IsInf(value.amount, 0) {
			report.Fail(value.location, "Enter 0 or more.")
		}
	}
	if f.Barcode != "" {
		if _, err := NormalizeGTIN(f.Barcode); err != nil {
			report.Fail("barcode", "Enter a barcode of 8 to 14 digits.")
		}
	}
	for i, portion := range f.Portions {
		name := strings.TrimSpace(portion.Name)
		switch {
		case name == "":
			report.Fail(fmt.Sprintf("portions[%d].name", i), "Enter a portion name.")
		case portionNamedBefore(f.Portions[:i], name):
			report.Fail(fmt.Sprintf("portions[%d].name", i), fmt.Sprintf("There is already a portion named %s.", name))
		}
		if !(portion.Amount > 0) || math.IsInf(portion.Amount, 0) {
			report.Fail(fmt.Sprintf("portions[%d].amount", i), "Enter an amount above 0.")
		}
	}
	return report
}

func portionNamedBefore(earlier []Portion, name string) bool {
	for _, portion := range earlier {
		if strings.EqualFold(strings.TrimSpace(portion.Name), name) {
			return true
		}
	}
	return false
}

// NameMatches is how foods and recipes are searched by name: it says whether
// every word of query starts a word of name, in any order, ignoring case and
// diacritics, so "plat ows" finds "Płatki owsiane". Words are runs of letters
// and digits. An empty query matches.
func NameMatches(name, query string) bool {
	words := SearchWords(name)
	for _, want := range SearchWords(query) {
		found := false
		for _, word := range words {
			if strings.HasPrefix(word, want) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// SearchWords splits text into the words a name search compares: runs of
// letters and digits, lowered and without diacritics, ł included.
func SearchWords(text string) []string {
	return strings.FieldsFunc(foldForSearch(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// foldForSearch lowers text and takes the diacritics off Polish and other
// common Latin letters, ł included.
func foldForSearch(text string) string {
	return strings.Map(func(r rune) rune {
		r = unicode.ToLower(r)
		if plain, ok := withoutDiacritic[r]; ok {
			return plain
		}
		return r
	}, text)
}

var withoutDiacritic = func() map[rune]rune {
	groups := map[rune]string{
		'a': "ąàáâãäåā",
		'c': "ćçč",
		'e': "ęèéêëēě",
		'i': "ìíîïī",
		'l': "ł",
		'n': "ńñň",
		'o': "óòôõöøō",
		's': "śšş",
		'u': "ùúûüūů",
		'y': "ýÿ",
		'z': "źżž",
		'r': "ř",
		'd': "ď",
		't': "ť",
	}
	table := map[rune]rune{}
	for plain, marked := range groups {
		for _, r := range marked {
			table[r] = plain
		}
	}
	return table
}()
