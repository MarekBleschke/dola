package app

import (
	"strings"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// nameRefusals are the errors uniqueName answers with for one kind of thing.
type nameRefusals struct {
	empty, taken, notFound error
}

// uniqueName returns name trimmed if id may take it among names, which holds
// every name in use: it isn't blank and no other id has it, ignoring case. The
// zero id is one not yet made; any other must be in names. Names are compared
// by domain.NameKey, in full, because the database's own uniqueness folds the
// case of ASCII letters only.
func uniqueName[ID comparable](names map[ID]string, id ID, name string, refusals nameRefusals) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", refusals.empty
	}
	var unmade ID
	if _, exists := names[id]; id != unmade && !exists {
		return "", refusals.notFound
	}
	for other, taken := range names {
		if other != id && domain.NameKey(taken) == domain.NameKey(name) {
			return "", refusals.taken
		}
	}
	return name, nil
}
