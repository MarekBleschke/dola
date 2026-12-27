package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

func filterRecipes(recipes []json.RawMessage, query string) ([]json.RawMessage, error) {
	matches := make([]json.RawMessage, 0, len(recipes))
	for index, raw := range recipes {
		var summary struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &summary); err != nil {
			return nil, fmt.Errorf("reading recipe %d from Ziva's response: %w", index, err)
		}
		if recipeNameMatches(summary.Name, query) {
			matches = append(matches, raw)
		}
	}
	return matches, nil
}

// recipeNameMatches follows Ziva's food and recipe search: every query word
// must prefix some name word, in any order, ignoring case and common Latin
// diacritics. The CLI filters the complete API list and keeps every match.
func recipeNameMatches(name, query string) bool {
	nameWords := searchWords(name)
	for _, want := range searchWords(query) {
		found := false
		for _, word := range nameWords {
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

func searchWords(text string) []string {
	folded := strings.Map(func(r rune) rune {
		r = unicode.ToLower(r)
		if plain, ok := withoutDiacritic[r]; ok {
			return plain
		}
		return r
	}, text)
	return strings.FieldsFunc(folded, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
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
	table := make(map[rune]rune)
	for plain, marked := range groups {
		for _, character := range marked {
			table[character] = plain
		}
	}
	return table
}()
