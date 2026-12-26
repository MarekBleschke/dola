package domain

import (
	"slices"
	"strings"
)

// Place is the position a row holds in its list. Positions order a list and may have gaps.
type Place struct {
	ID       string
	Position int64
}

// reorder hands the places that the rows with these IDs hold, first to last, to those
// rows in their new order, so that rows not listed keep their place. It returns
// repeated when an ID is listed twice and unknown when one isn't in the list.
func reorder(list []Place, ids []string, repeated Invalid, unknown Conflict) ([]Place, error) {
	if len(slices.Compact(slices.Sorted(slices.Values(ids)))) != len(ids) {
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

// sameName compares names as the owner reads them, ignoring case.
func sameName(a, b string) bool {
	return strings.EqualFold(a, b)
}
