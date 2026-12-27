package api

import (
	"context"
	"errors"
	"net/http"
	"reflect"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/danielgtaylor/huma/v2"
)

// Schema aliases keep the public contract independent of domain value names.
type GroceryItem app.GroceryItem
type GroceryList app.GroceryList
type GroceryListSummary app.GroceryListSummary

// GroceryListRef names a grocery list in a path by its id or by its list key.
type GroceryListRef struct {
	ID string `path:"id" maxLength:"64" doc:"The grocery list's id, or the list key the device made when it created the list."`
}

// listID is the id of the grocery list the path names, or the error to answer
// with when no list has that key.
func (r GroceryListRef) listID(ctx context.Context, lists *app.GroceryLists) (int64, error) {
	id, err := lists.ListID(ctx, r.ID)
	return id, groceryListError(err)
}

type savedListPath struct{ GroceryListRef }
type savedListOutput struct{ Body app.GroceryList }

func groceryListError(err error) error {
	if errors.Is(err, app.ErrGroceryListNotFound) {
		return huma.Error404NotFound("This grocery list no longer exists.")
	}
	if errors.Is(err, app.ErrGroceryItemNotFound) {
		return huma.Error404NotFound(err.Error())
	}
	if errors.Is(err, app.ErrInvalidGroceryListName) || errors.Is(err, app.ErrInvalidGroceryMove) || errors.Is(err, app.ErrInvalidGroceryItem) || errors.Is(err, app.ErrTooManyGroceryItems) || errors.Is(err, app.ErrInvalidGroceryListKey) || errors.Is(err, app.ErrGroceryUndoExpired) {
		return huma.Error422UnprocessableEntity(err.Error())
	}
	if errors.Is(err, app.ErrInvalidGroceryServings) {
		return huma.Error422UnprocessableEntity("The recipe can't be added.", &huma.ErrorDetail{Location: "servings", Message: err.Error()})
	}
	if errors.Is(err, app.ErrRecipeNotFound) {
		return huma.Error404NotFound("There is no such recipe.")
	}
	return planError(err)
}
func RegisterGroceryLists(api huma.API, lists *app.GroceryLists) {
	schemas := api.OpenAPI().Components.Schemas
	schemas.RegisterTypeAlias(reflect.TypeFor[app.GroceryItem](), reflect.TypeFor[GroceryItem]())
	schemas.RegisterTypeAlias(reflect.TypeFor[app.GroceryList](), reflect.TypeFor[GroceryList]())
	schemas.RegisterTypeAlias(reflect.TypeFor[app.GroceryListSummary](), reflect.TypeFor[GroceryListSummary]())
	huma.Register(api, huma.Operation{OperationID: "add-grocery-items", Method: http.MethodPost, Path: "/grocery-lists/{id}/items", Tags: []string{tag}, Errors: []int{404, 422}}, func(ctx context.Context, in *struct {
		GroceryListRef
		Body app.GroceryAdd
	}) (*savedListOutput, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		l, err := lists.AddItems(ctx, id, in.Body)
		return &savedListOutput{l}, groceryListError(err)
	})
	huma.Register(api, huma.Operation{OperationID: "preview-grocery-items", Method: http.MethodPost, Path: "/grocery-lists/{id}/items/preview", Summary: "Read text as the grocery items adding it would bring in, without saving them", Tags: []string{tag}, Errors: []int{404, 422}}, func(ctx context.Context, in *struct {
		GroceryListRef
		Body struct {
			Text string `json:"text"`
		}
	}) (*struct{ Body []app.GroceryItemPreview }, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		items, err := lists.PreviewItems(ctx, id, in.Body.Text)
		return &struct{ Body []app.GroceryItemPreview }{items}, groceryListError(err)
	})
	huma.Register(api, huma.Operation{OperationID: "remove-grocery-item", Method: http.MethodDelete, Path: "/grocery-lists/{id}/items/{itemId}", Tags: []string{tag}, Errors: []int{404}}, func(ctx context.Context, in *struct {
		GroceryListRef
		ItemID int64  `path:"itemId"`
		Key    string `query:"key" maxLength:"64" doc:"Makes the removal safe to repeat: a removal with a key already applied to this grocery list changes nothing, and with a key, removing an item that is already gone succeeds without effect."`
		AddKey string `query:"addKey" maxLength:"64" doc:"Names the item by the key of the add that brought it in; the item id in the path is then ignored."`
	}) (*struct{ Body app.GroceryRemoval }, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		result, err := lists.RemoveItem(ctx, id, app.GroceryItemRef{ID: in.ItemID, AddKey: in.AddKey}, in.Key)
		return &struct{ Body app.GroceryRemoval }{result}, groceryListError(err)
	})
	huma.Register(api, huma.Operation{OperationID: "undo-grocery-removal", Method: http.MethodPost, Path: "/grocery-lists/{id}/undo", Tags: []string{tag}, Errors: []int{404, 422}}, func(ctx context.Context, in *struct {
		GroceryListRef
		Body app.GroceryUndo
	}) (*savedListOutput, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		l, err := lists.UndoRemoval(ctx, id, in.Body)
		return &savedListOutput{l}, groceryListError(err)
	})

	registerGroceryAddPlan(api, lists)
	registerGroceryAddByID(api, lists)
	registerGroceryItemChange(api, lists)
	huma.Register(api, huma.Operation{OperationID: "move-grocery-items", Method: http.MethodPost, Path: "/grocery-lists/{id}/moves", Summary: "Move items to the top, the bottom or after an item, leaving every other item in its place", Tags: []string{tag}, Errors: []int{404, 422}}, func(ctx context.Context, in *struct {
		GroceryListRef
		Body app.GroceryMove
	}) (*savedListOutput, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		l, err := lists.Move(ctx, id, in.Body)
		return &savedListOutput{l}, groceryListError(err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "set-grocery-checks",
		Method:      http.MethodPut,
		Path:        "/grocery-lists/{id}/checks",
		Tags:        []string{tag},
		Errors:      []int{404},
	}, func(ctx context.Context, in *struct {
		GroceryListRef
		Body struct {
			Checks []app.GroceryCheck `json:"checks"`
		}
	}) (*savedListOutput, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		l, err := lists.SetChecks(ctx, id, in.Body.Checks)
		return &savedListOutput{l}, groceryListError(err)
	})

	huma.Register(api, huma.Operation{OperationID: "create-grocery-list", Method: http.MethodPost, Path: "/grocery-lists", Tags: []string{tag}, DefaultStatus: 201, Errors: []int{404, 422}}, func(ctx context.Context, in *struct {
		Body struct {
			Name   string `json:"name,omitempty"`
			PlanID *int64 `json:"planId,omitempty"`
			Key    string `json:"key,omitempty" maxLength:"64" doc:"A list key made on the device, which makes the create safe to repeat: creating again with a key already used returns the list created with it. The key then names the list wherever its id does."`
		}
	}) (*savedListOutput, error) {
		l, err := lists.CreateOnce(ctx, in.Body.Name, in.Body.PlanID, in.Body.Key)
		return &savedListOutput{l}, groceryListError(err)
	})
	huma.Register(api, huma.Operation{OperationID: "list-grocery-lists", Method: http.MethodGet, Path: "/grocery-lists", Tags: []string{tag}}, func(ctx context.Context, _ *struct{}) (*struct{ Body []app.GroceryListSummary }, error) {
		l, err := lists.List(ctx)
		return &struct{ Body []app.GroceryListSummary }{l}, err
	})
	huma.Register(api, huma.Operation{OperationID: "get-grocery-list", Method: http.MethodGet, Path: "/grocery-lists/{id}", Tags: []string{tag}, Errors: []int{404}}, func(ctx context.Context, in *savedListPath) (*savedListOutput, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		l, err := lists.Get(ctx, id)
		return &savedListOutput{l}, groceryListError(err)
	})
	huma.Register(api, huma.Operation{OperationID: "rename-grocery-list", Method: http.MethodPatch, Path: "/grocery-lists/{id}", Tags: []string{tag}, Errors: []int{404, 422}}, func(ctx context.Context, in *struct {
		GroceryListRef
		Body struct {
			Name string `json:"name"`
			Key  string `json:"key,omitempty" maxLength:"64" doc:"Makes the rename safe to repeat: a rename with a key already applied to this grocery list leaves it as it is."`
		}
	}) (*savedListOutput, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		l, err := lists.RenameOnce(ctx, id, in.Body.Name, in.Body.Key)
		return &savedListOutput{l}, groceryListError(err)
	})
	huma.Register(api, huma.Operation{OperationID: "delete-grocery-list", Method: http.MethodDelete, Path: "/grocery-lists/{id}", Tags: []string{tag}, DefaultStatus: 204, Errors: []int{404}}, func(ctx context.Context, in *struct {
		GroceryListRef
		Key string `query:"key" maxLength:"64" doc:"Makes the delete safe to repeat: with a key, deleting a list that no longer exists succeeds."`
	}) (*struct{}, error) {
		id, err := lists.ListID(ctx, in.ID)
		if errors.Is(err, app.ErrGroceryListNotFound) && in.Key != "" {
			// A list key no list has any more: the list is already deleted.
			return nil, nil
		}
		if err != nil {
			return nil, groceryListError(err)
		}
		return nil, groceryListError(lists.DeleteOnce(ctx, id, in.Key))
	})
}
