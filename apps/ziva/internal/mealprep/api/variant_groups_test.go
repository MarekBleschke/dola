package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// fakeVariantGroupStore keeps groups in memory, in id order.
type fakeVariantGroupStore struct {
	groups         []domain.VariantGroup
	deletedRecipes bool
}

func (f *fakeVariantGroupStore) ListVariantGroups(context.Context) ([]domain.VariantGroup, error) {
	return append([]domain.VariantGroup{}, f.groups...), nil
}

func (f *fakeVariantGroupStore) CreateVariantGroup(_ context.Context, name string) (domain.VariantGroup, error) {
	created := domain.VariantGroup{ID: 5, Name: name}
	f.groups = append(f.groups, created)
	return created, nil
}

func (f *fakeVariantGroupStore) RenameVariantGroup(_ context.Context, id domain.VariantGroupID, name string) error {
	for i := range f.groups {
		if f.groups[i].ID == id {
			f.groups[i].Name = name
			return nil
		}
	}
	return app.ErrVariantGroupNotFound
}

func serveVariantGroups(t *testing.T, groups ...domain.VariantGroup) humatest.TestAPI {
	t.Helper()
	return serveVariantGroupStore(t, &fakeVariantGroupStore{groups: groups})
}

func serveVariantGroupStore(t *testing.T, store *fakeVariantGroupStore) humatest.TestAPI {
	t.Helper()
	_, testAPI := humatest.New(t)
	api.RegisterVariantGroups(testAPI, app.NewVariantGroups(store, strings.Compare))
	return testAPI
}

func TestListingVariantGroupsAnswersByName(t *testing.T) {
	response := serveVariantGroups(t, domain.VariantGroup{ID: 3, Name: "Owsianka"}, domain.VariantGroup{ID: 4, Name: "Huel"}).
		Get("/variant-groups")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	want := `[{"id":4,"name":"Huel"},{"id":3,"name":"Owsianka"}]` + "\n"
	if got := response.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestCreatingAVariantGroupAnswersCreatedWithTheGroup(t *testing.T) {
	response := serveVariantGroups(t).Post("/variant-groups", map[string]any{"name": " Owsianka "})

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	if got, want := response.Body.String(), `{"id":5,"name":"Owsianka"}`+"\n"; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestRenamingAVariantGroupAnswersWithTheRenamedGroup(t *testing.T) {
	response := serveVariantGroups(t, domain.VariantGroup{ID: 3, Name: "Owsianka"}).
		Patch("/variant-groups/3", map[string]any{"name": "Porridge"})

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	if got, want := response.Body.String(), `{"id":3,"name":"Porridge"}`+"\n"; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestVariantGroupRefusalsAnswerWithTheirStatus(t *testing.T) {
	testAPI := serveVariantGroups(t, domain.VariantGroup{ID: 3, Name: "Owsianka"}, domain.VariantGroup{ID: 4, Name: "Huel"})
	tests := []struct {
		name     string
		response func() int
		want     int
	}{
		{"renaming an unknown group", func() int { return testAPI.Patch("/variant-groups/9", map[string]any{"name": "Pasta"}).Code }, http.StatusNotFound},
		{"creating a taken name", func() int { return testAPI.Post("/variant-groups", map[string]any{"name": "OWSIANKA"}).Code }, http.StatusConflict},
		{"renaming to a taken name", func() int { return testAPI.Patch("/variant-groups/4", map[string]any{"name": "owsianka"}).Code }, http.StatusConflict},
		{"creating a blank name", func() int { return testAPI.Post("/variant-groups", map[string]any{"name": "  "}).Code }, http.StatusUnprocessableEntity},
		{"renaming to a blank name", func() int { return testAPI.Patch("/variant-groups/4", map[string]any{"name": ""}).Code }, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.response(); got != tt.want {
				t.Errorf("status = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestARecipeSavedInAVariantGroupAnswersWithTheGroup(t *testing.T) {
	testAPI := newRecipeAPI(t)
	request := savedFrom(0)
	delete(request, "revision")
	request["variantGroupId"] = 3

	response := testAPI.Post("/recipes", request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	if got := response.Body.String(); !strings.Contains(got, `"variantGroup":{"id":3,"name":"Owsianka"}`) {
		t.Errorf("body = %s, want the group", got)
	}
}

func TestARecipeSavedInAVariantGroupThatIsGoneIsAProblemAtTheGroup(t *testing.T) {
	testAPI := newRecipeAPI(t)
	request := savedFrom(0)
	delete(request, "revision")
	request["variantGroupId"] = 9

	response := testAPI.Post("/recipes", request)

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", response.Code, response.Body)
	}
	if got := readProblem(t, response.Body.Bytes()); len(got.Errors) != 1 || got.Errors[0].Location != "variantGroupId" {
		t.Errorf("errors = %+v, want one at variantGroupId", got.Errors)
	}
}
