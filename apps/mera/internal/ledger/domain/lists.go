package domain

import (
	"slices"
	"strings"
)

const ErrName Invalid = "The name cannot be empty"

// checkName returns a new name as it is stored, or refuses it.
func checkName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ErrName
	}
	return name, nil
}

// Place is the position a row holds in its list. Positions order a list and may have gaps.
type Place struct {
	ID       string
	Position int64
}

// reorder hands the places that the rows with these IDs hold, first to last, to those
// rows in their new order, so that rows not listed keep their place. It returns
// repeated when an ID is listed twice and unknown when one isn't in the list.
func reorder(list []Place, ids []string, repeated Invalid, unknown Conflict) ([]Place, error) {
	if repeats(ids) {
		return nil, repeated
	}
	positions := make([]int64, 0, len(ids))
	for _, id := range ids {
		at := slices.IndexFunc(list, func(place Place) bool { return place.ID == id })
		if at < 0 {
			return nil, unknown
		}
		positions = append(positions, list[at].Position)
	}
	slices.Sort(positions)
	places := make([]Place, 0, len(ids))
	for i, id := range ids {
		if i > 0 {
			positions[i] = max(positions[i], positions[i-1]+1)
		}
		places = append(places, Place{ID: id, Position: positions[i]})
	}
	return places, nil
}

func repeats(ids []string) bool {
	return len(slices.Compact(slices.Sorted(slices.Values(ids)))) != len(ids)
}

// same compares values that may be missing.
func same[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
