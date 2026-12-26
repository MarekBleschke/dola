package api_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// The fake gives every group two recipes used by three plan meals, except
// group 4, which is empty.

func (f *fakeVariantGroupStore) VariantGroupDeletion(_ context.Context, id domain.VariantGroupID) (app.VariantGroupDeletion, error) {
	if !slices.ContainsFunc(f.groups, func(group domain.VariantGroup) bool { return group.ID == id }) {
		return app.VariantGroupDeletion{}, app.ErrVariantGroupNotFound
	}
	if id == 4 {
		return app.VariantGroupDeletion{}, nil
	}
	return app.VariantGroupDeletion{RecipeCount: 2, PlaceholderMealCount: 3}, nil
}

func (f *fakeVariantGroupStore) DeleteVariantGroup(_ context.Context, id domain.VariantGroupID, mode app.GroupDeletionMode) error {
	at := slices.IndexFunc(f.groups, func(group domain.VariantGroup) bool { return group.ID == id })
	if at < 0 {
		return app.ErrVariantGroupNotFound
	}
	f.groups = slices.Delete(f.groups, at, at+1)
	f.deletedRecipes = mode == app.DeleteRecipes
	return nil
}

func TestTheDeletionPreviewAnswersWithTheRecipeAndPlaceholderCounts(t *testing.T) {
	response := serveVariantGroups(t, domain.VariantGroup{ID: 3, Name: "Owsianka"}).Get("/variant-groups/3/deletion")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	if got, want := response.Body.String(), `{"recipeCount":2,"placeholderMealCount":3}`+"\n"; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestDeletingAVariantGroupWithItsRecipesAnswersNoContent(t *testing.T) {
	store := &fakeVariantGroupStore{groups: []domain.VariantGroup{{ID: 3, Name: "Owsianka"}}}

	response := serveVariantGroupStore(t, store).Delete("/variant-groups/3?mode=delete-recipes")

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", response.Code, response.Body)
	}
	if len(store.groups) != 0 || !store.deletedRecipes {
		t.Errorf("store = %+v, want the group deleted with its recipes", store)
	}
}

func TestVariantGroupDeletionRefusalsAnswerWithTheirStatus(t *testing.T) {
	testAPI := serveVariantGroups(t, domain.VariantGroup{ID: 3, Name: "Owsianka"}, domain.VariantGroup{ID: 4, Name: "Empty"})
	tests := []struct {
		name string
		path string
		want int
	}{
		{"deleting an unknown group", "/variant-groups/9?mode=ungroup", http.StatusNotFound},
		{"deleting a group with recipes without a mode", "/variant-groups/3", http.StatusUnprocessableEntity},
		{"deleting with an unknown mode", "/variant-groups/3?mode=archive", http.StatusUnprocessableEntity},
		{"deleting an empty group without a mode", "/variant-groups/4", http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := testAPI.Delete(tt.path).Code; got != tt.want {
				t.Errorf("status = %d, want %d", got, tt.want)
			}
		})
	}
	if got := testAPI.Get("/variant-groups/9/deletion").Code; got != http.StatusNotFound {
		t.Errorf("previewing an unknown group = %d, want 404", got)
	}
}
