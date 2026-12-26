package app

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

var (
	// ErrVariantGroupNotFound means no variant group has that id.
	ErrVariantGroupNotFound = errors.New("variant group not found")
	// ErrVariantGroupNameEmpty means a variant group was given a blank name.
	ErrVariantGroupNameEmpty = errors.New("a variant group needs a name")
	// ErrVariantGroupNameTaken means another variant group has that name,
	// ignoring case.
	ErrVariantGroupNameTaken = errors.New("there is already a variant group with that name")
	// ErrVariantGroupDeletionMode means a group with recipes was deleted
	// without choosing what becomes of them, or with an unknown choice.
	ErrVariantGroupDeletionMode = errors.New("choose whether to ungroup the group's recipes or delete them")
)

// VariantGroupStore is the storage port for variant groups. Which group a
// recipe belongs to is saved with the recipe, through RecipeStore.
type VariantGroupStore interface {
	// ListVariantGroups returns every variant group in no particular order,
	// never nil.
	ListVariantGroups(ctx context.Context) ([]domain.VariantGroup, error)
	// CreateVariantGroup stores a new, empty group under a new id. It returns
	// ErrVariantGroupNameTaken if the storage itself refuses the name.
	CreateVariantGroup(ctx context.Context, name string) (domain.VariantGroup, error)
	// RenameVariantGroup changes a group's name. It returns
	// ErrVariantGroupNotFound for an unknown id and ErrVariantGroupNameTaken if
	// the storage refuses the name.
	RenameVariantGroup(ctx context.Context, id domain.VariantGroupID, name string) error
	// VariantGroupDeletion tells what deleting the group would touch. It
	// returns ErrVariantGroupNotFound for an unknown id.
	VariantGroupDeletion(ctx context.Context, id domain.VariantGroupID) (VariantGroupDeletion, error)
	// DeleteVariantGroup deletes the group in one transaction. With
	// DeleteRecipes its recipes are deleted as DeleteRecipe deletes a recipe;
	// with any other mode they stand alone after, at their next revision. It
	// returns ErrVariantGroupNotFound for an unknown id.
	DeleteVariantGroup(ctx context.Context, id domain.VariantGroupID, mode GroupDeletionMode) error
}

// VariantGroupDeletion is what deleting a variant group would touch.
type VariantGroupDeletion struct {
	// RecipeCount is how many recipes are in the group.
	RecipeCount int
	// PlaceholderMealCount is how many plan meals would become placeholders
	// if the group's recipes were deleted with it.
	PlaceholderMealCount int
}

// GroupDeletionMode says what becomes of a deleted group's recipes.
type GroupDeletionMode string

const (
	// NoDeletionMode is the choice not made, enough for an empty group.
	NoDeletionMode GroupDeletionMode = ""
	// UngroupRecipes keeps the recipes, standing alone.
	UngroupRecipes GroupDeletionMode = "ungroup"
	// DeleteRecipes deletes the recipes too, as each would be deleted by hand.
	DeleteRecipes GroupDeletionMode = "delete-recipes"
)

// VariantGroups holds the use cases for variant groups.
type VariantGroups struct {
	store   VariantGroupStore
	compare domain.CompareNames
}

// NewVariantGroups returns the variant group use cases over store. Names sort
// by compare.
func NewVariantGroups(store VariantGroupStore, compare domain.CompareNames) *VariantGroups {
	return &VariantGroups{store: store, compare: compare}
}

// List returns every variant group, empty ones included, sorted by name.
func (g *VariantGroups) List(ctx context.Context) ([]domain.VariantGroup, error) {
	groups, err := g.store.ListVariantGroups(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(groups, func(a, b domain.VariantGroup) int {
		return cmp.Or(g.compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return groups, nil
}

// Create makes an empty variant group named name, trimmed.
func (g *VariantGroups) Create(ctx context.Context, name string) (domain.VariantGroup, error) {
	name, err := g.checkName(ctx, 0, name)
	if err != nil {
		return domain.VariantGroup{}, err
	}
	return g.store.CreateVariantGroup(ctx, name)
}

// Rename changes a variant group's name. Its recipes keep their own names.
func (g *VariantGroups) Rename(ctx context.Context, id domain.VariantGroupID, name string) (domain.VariantGroup, error) {
	name, err := g.checkName(ctx, id, name)
	if err != nil {
		return domain.VariantGroup{}, err
	}
	if err := g.store.RenameVariantGroup(ctx, id, name); err != nil {
		return domain.VariantGroup{}, err
	}
	return domain.VariantGroup{ID: id, Name: name}, nil
}

// checkName returns name trimmed if group id may take it, by uniqueName's rule.
// An id of 0 is a group not yet made.
func (g *VariantGroups) checkName(ctx context.Context, id domain.VariantGroupID, name string) (string, error) {
	groups, err := g.store.ListVariantGroups(ctx)
	if err != nil {
		return "", err
	}
	names := make(map[domain.VariantGroupID]string, len(groups))
	for _, group := range groups {
		names[group.ID] = group.Name
	}
	return uniqueName(names, id, name, nameRefusals{empty: ErrVariantGroupNameEmpty, taken: ErrVariantGroupNameTaken, notFound: ErrVariantGroupNotFound})
}

// DeletionPreview tells what deleting the group would touch, for the choice
// between ungrouping its recipes and deleting them.
func (g *VariantGroups) DeletionPreview(ctx context.Context, id domain.VariantGroupID) (VariantGroupDeletion, error) {
	return g.store.VariantGroupDeletion(ctx, id)
}

// Delete deletes a variant group. With UngroupRecipes its recipes stay in the
// library, standing alone, and plans are unchanged. With DeleteRecipes each
// recipe is deleted as by hand: its plan meals become placeholders keeping its
// name. A group with no recipes needs no mode.
func (g *VariantGroups) Delete(ctx context.Context, id domain.VariantGroupID, mode GroupDeletionMode) error {
	switch mode {
	case UngroupRecipes, DeleteRecipes:
	case NoDeletionMode:
		deletion, err := g.store.VariantGroupDeletion(ctx, id)
		if err != nil {
			return err
		}
		if deletion.RecipeCount > 0 {
			return ErrVariantGroupDeletionMode
		}
	default:
		return ErrVariantGroupDeletionMode
	}
	return g.store.DeleteVariantGroup(ctx, id, mode)
}
