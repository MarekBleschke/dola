package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

var (
	// ErrMealTypeNotFound means no meal type has that id.
	ErrMealTypeNotFound = errors.New("meal type not found")
	// ErrMealTypeNameEmpty means a meal type was given a blank name.
	ErrMealTypeNameEmpty = errors.New("a meal type needs a name")
	// ErrMealTypeNameTaken means another meal type has that name, ignoring case.
	ErrMealTypeNameTaken = errors.New("there is already a meal type with that name")
	// ErrMealTypeOrderInvalid means an order didn't list every meal type exactly once.
	ErrMealTypeOrderInvalid = errors.New("the order must list every meal type exactly once")
	// ErrMealTypeReassignInvalid means meals were sent to a type they can't move to.
	ErrMealTypeReassignInvalid = errors.New("meals can only move to another meal type on the list")
	// ErrMealTypeIsLast means a delete would leave the list empty, and a plan needs a
	// meal type to add a meal of.
	ErrMealTypeIsLast = errors.New("the last meal type can't be deleted")
)

// MealTypeInUseError means a meal type can't go, because meals use it and nothing
// says which type they move to.
type MealTypeInUseError struct {
	MealCount int
}

func (e *MealTypeInUseError) Error() string {
	if e.MealCount == 1 {
		return "this meal type is still used by 1 meal"
	}
	return fmt.Sprintf("this meal type is still used by %d meals", e.MealCount)
}

// MealType is one entry of the global, ordered list of meal types, with how many
// meals use it: plan meals and intake entries alike.
type MealType struct {
	ID        int64
	Name      string
	MealCount int
}

// MealTypeStore is the storage port for meal types.
type MealTypeStore interface {
	// ListMealTypes returns every meal type in list order, never nil.
	ListMealTypes(ctx context.Context) ([]MealType, error)
	// AddMealType puts a meal type at the end of the list. It returns
	// ErrMealTypeNameTaken if the storage itself refuses the name.
	AddMealType(ctx context.Context, name string) (MealType, error)
	// RenameMealType changes a meal type's name. It returns ErrMealTypeNotFound
	// for an unknown id and ErrMealTypeNameTaken if the storage refuses the name.
	RenameMealType(ctx context.Context, id int64, name string) error
	// ReorderMealTypes puts the list in the order of ids, all at once or not at all.
	// It returns ErrMealTypeOrderInvalid if one of the ids is no longer there.
	ReorderMealTypes(ctx context.Context, ids []int64) error
	// DeleteMealType removes a meal type, first moving its meals to reassignTo when
	// that isn't nil, all at once or not at all. The plans those meals are in move on
	// a revision, because their documents change, so a draft read before the move is
	// refused as stale. The use case has checked the arguments, but meals and types
	// can change after that: this returns ErrMealTypeNotFound for an unknown id,
	// ErrMealTypeReassignInvalid if reassignTo is gone, *MealTypeInUseError if meals
	// use the type and reassignTo is nil, and ErrMealTypeIsLast if it's the only type
	// left, which holds even against two deletes at once.
	DeleteMealType(ctx context.Context, id int64, reassignTo *int64) error
}

// MealTypes holds the use cases for the meal-type list.
type MealTypes struct {
	store MealTypeStore
}

// NewMealTypes returns the meal-type use cases over store.
func NewMealTypes(store MealTypeStore) *MealTypes {
	return &MealTypes{store: store}
}

// List returns every meal type in list order.
func (m *MealTypes) List(ctx context.Context) ([]MealType, error) {
	return m.store.ListMealTypes(ctx)
}

// Add appends a meal type to the list.
func (m *MealTypes) Add(ctx context.Context, name string) (MealType, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return MealType{}, ErrMealTypeNameEmpty
	}
	list, err := m.store.ListMealTypes(ctx)
	if err != nil {
		return MealType{}, err
	}
	if nameTaken(list, name) {
		return MealType{}, ErrMealTypeNameTaken
	}
	return m.store.AddMealType(ctx, name)
}

// Rename changes a meal type's name. Meals refer to their type, so the new name
// applies everywhere.
func (m *MealTypes) Rename(ctx context.Context, id int64, name string) (MealType, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return MealType{}, ErrMealTypeNameEmpty
	}
	list, err := m.store.ListMealTypes(ctx)
	if err != nil {
		return MealType{}, err
	}
	at := slices.IndexFunc(list, func(mealType MealType) bool { return mealType.ID == id })
	if at < 0 {
		return MealType{}, ErrMealTypeNotFound
	}
	renamed := list[at]
	if nameTaken(slices.Delete(slices.Clone(list), at, at+1), name) {
		return MealType{}, ErrMealTypeNameTaken
	}
	if err := m.store.RenameMealType(ctx, id, name); err != nil {
		return MealType{}, err
	}
	renamed.Name = name
	return renamed, nil
}

// Reorder puts the whole list in the order of ids, which must name every meal type
// exactly once. It returns the list as it now stands.
func (m *MealTypes) Reorder(ctx context.Context, ids []int64) ([]MealType, error) {
	list, err := m.store.ListMealTypes(ctx)
	if err != nil {
		return nil, err
	}
	if !namesEachOnce(ids, list) {
		return nil, ErrMealTypeOrderInvalid
	}
	if err := m.store.ReorderMealTypes(ctx, ids); err != nil {
		return nil, err
	}
	return m.store.ListMealTypes(ctx)
}

// Delete removes a meal type. If meals use it, reassignTo must name the type they
// move to, so that no meal is left without one. The last type never goes, whatever
// reassignTo says, so that the list is never empty.
func (m *MealTypes) Delete(ctx context.Context, id int64, reassignTo *int64) error {
	list, err := m.store.ListMealTypes(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(list, func(mealType MealType) bool { return mealType.ID == id })
	if at < 0 {
		return ErrMealTypeNotFound
	}
	if len(list) == 1 {
		return ErrMealTypeIsLast
	}
	if reassignTo == nil && list[at].MealCount > 0 {
		return &MealTypeInUseError{MealCount: list[at].MealCount}
	}
	if reassignTo != nil && !canTakeMealsOf(list, id, *reassignTo) {
		return ErrMealTypeReassignInvalid
	}
	return m.store.DeleteMealType(ctx, id, reassignTo)
}

func canTakeMealsOf(list []MealType, id, target int64) bool {
	return target != id && slices.ContainsFunc(list, func(mealType MealType) bool { return mealType.ID == target })
}

func namesEachOnce(ids []int64, list []MealType) bool {
	known := make([]int64, 0, len(list))
	for _, mealType := range list {
		known = append(known, mealType.ID)
	}
	slices.Sort(known)
	return slices.Equal(slices.Sorted(slices.Values(ids)), known)
}

// nameTaken compares names in full here, because the database's own uniqueness
// folds the case of ASCII letters only.
func nameTaken(list []MealType, name string) bool {
	return slices.ContainsFunc(list, func(mealType MealType) bool {
		return strings.EqualFold(mealType.Name, name)
	})
}
