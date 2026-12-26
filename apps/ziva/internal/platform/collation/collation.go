// Package collation orders names the way a language does, so that ś sorts after
// s and not after z.
package collation

import (
	"fmt"
	"strings"
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// New returns a compare for locale, a BCP 47 tag or a POSIX locale such as
// pl_PL.UTF-8. It ignores case. An empty locale, C and POSIX name no language, so
// they get the language-neutral order. The compare is safe for concurrent use.
func New(locale string) (func(a, b string) int, error) {
	tag, err := parse(locale)
	if err != nil {
		return nil, fmt.Errorf("unknown locale %q: %w; set --locale or ZIVA_LOCALE to a tag such as pl", locale, err)
	}

	collator := collate.New(tag, collate.IgnoreCase)
	var mu sync.Mutex // a Collator keeps state between calls
	return func(a, b string) int {
		mu.Lock()
		defer mu.Unlock()
		return collator.CompareString(a, b)
	}, nil
}

// parse drops the encoding and modifier of a POSIX locale, which BCP 47 has no
// place for.
func parse(locale string) (language.Tag, error) {
	name, _, _ := strings.Cut(locale, ".")
	name, _, _ = strings.Cut(name, "@")
	switch name {
	case "", "C", "POSIX":
		return language.Und, nil
	}
	return language.Parse(strings.ReplaceAll(name, "_", "-"))
}
