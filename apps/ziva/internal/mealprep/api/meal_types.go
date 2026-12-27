package api

import (
	"context"
	"errors"
	"net/http"
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
)

type mealType struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	MealCount int    `json:"mealCount"`
}

type mealTypesOutput struct {
	Body []mealType
}

type mealTypeOutput struct {
	Body mealType
}

// mealTypeName is what a client sends to name a meal type. Blank names are left
// for the use case to reject, so that every name problem reads the same.
type mealTypeName struct {
	Name string `json:"name"`
}

type addMealTypeInput struct {
	Body mealTypeName
}

type renameMealTypeInput struct {
	ID   int64 `path:"id"`
	Body mealTypeName
}

// mealTypeOrder is optional so that a missing list reads like any other wrong one.
type mealTypeOrder struct {
	IDs []int64 `json:"ids,omitempty" doc:"Every meal type's id, exactly once, in the new order"`
}

type reorderMealTypesInput struct {
	Body mealTypeOrder
}

// optionalID is a query parameter that may be left out, which an int64 alone can't
// tell from an id of 0.
type optionalID struct {
	Value int64
	IsSet bool
}

// Schema describes the parameter as the number it is, not as this struct.
func (o *optionalID) Schema(registry huma.Registry) *huma.Schema {
	return registry.Schema(reflect.TypeFor[int64](), false, "")
}

// Receiver gives huma the field to parse the parameter into.
func (o *optionalID) Receiver() reflect.Value {
	return reflect.ValueOf(o).Elem().Field(0)
}

// OnParamSet records whether the request had the parameter.
func (o *optionalID) OnParamSet(isSet bool, _ any) {
	o.IsSet = isSet
}

func (o *optionalID) pointer() *int64 {
	if !o.IsSet {
		return nil
	}
	return &o.Value
}

type deleteMealTypeInput struct {
	ID         int64      `path:"id"`
	ReassignTo optionalID `query:"reassignTo" doc:"The meal type this type's meals move to. A type in use needs one. The last type can't go, with or without one."`
}

// mealTypeConflictProblem is the 409 for a meal type that can't go as asked: it's
// the last one, or it's used and has no target.
type mealTypeConflictProblem struct {
	huma.ErrorModel
	MealCount int `json:"mealCount,omitempty" doc:"How many meals use this meal type, when they are what's in the way"`
}

func registerMealTypes(api huma.API, mealTypes *app.MealTypes) {
	huma.Register(api, huma.Operation{
		OperationID: "list-meal-types",
		Method:      http.MethodGet,
		Path:        "/meal-types",
		Summary:     "List the meal types in order",
		Tags:        []string{tag},
	}, func(ctx context.Context, _ *struct{}) (*mealTypesOutput, error) {
		list, err := mealTypes.List(ctx)
		if err != nil {
			return nil, err
		}
		return toMealTypes(list), nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "add-meal-type",
		Method:        http.MethodPost,
		Path:          "/meal-types",
		Summary:       "Add a meal type to the end of the list",
		Tags:          []string{tag},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *addMealTypeInput) (*mealTypeOutput, error) {
		added, err := mealTypes.Add(ctx, input.Body.Name)
		if err != nil {
			return nil, mealTypeProblem(err)
		}
		return &mealTypeOutput{Body: toMealType(added)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "rename-meal-type",
		Method:      http.MethodPatch,
		Path:        "/meal-types/{id}",
		Summary:     "Rename a meal type everywhere",
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *renameMealTypeInput) (*mealTypeOutput, error) {
		renamed, err := mealTypes.Rename(ctx, input.ID, input.Body.Name)
		if err != nil {
			return nil, mealTypeProblem(err)
		}
		return &mealTypeOutput{Body: toMealType(renamed)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "reorder-meal-types",
		Method:      http.MethodPut,
		Path:        "/meal-types/order",
		Summary:     "Put the meal types in a new order",
		Tags:        []string{tag},
		Errors:      []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *reorderMealTypesInput) (*mealTypesOutput, error) {
		list, err := mealTypes.Reorder(ctx, input.Body.IDs)
		if err != nil {
			return nil, mealTypeProblem(err)
		}
		return toMealTypes(list), nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-meal-type",
		Method:        http.MethodDelete,
		Path:          "/meal-types/{id}",
		Summary:       "Delete a meal type, moving its meals to another",
		Tags:          []string{tag},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusNotFound, http.StatusUnprocessableEntity},
		Responses:     map[string]*huma.Response{"409": mealTypeConflictResponse(api)},
	}, func(ctx context.Context, input *deleteMealTypeInput) (*struct{}, error) {
		return nil, mealTypeProblem(mealTypes.Delete(ctx, input.ID, input.ReassignTo.pointer()))
	})
}

// mealTypeConflictResponse documents the 409 by hand, because listing it under Errors
// would describe it as a plain problem, without mealCount.
func mealTypeConflictResponse(api huma.API) *huma.Response {
	registry := api.OpenAPI().Components.Schemas
	return &huma.Response{
		Description: http.StatusText(http.StatusConflict),
		Content: map[string]*huma.MediaType{
			"application/problem+json": {
				Schema: registry.Schema(reflect.TypeFor[mealTypeConflictProblem](), true, "MealTypeConflictProblem"),
			},
		},
	}
}

func toMealTypes(list []app.MealType) *mealTypesOutput {
	body := make([]mealType, 0, len(list))
	for _, m := range list {
		body = append(body, toMealType(m))
	}
	return &mealTypesOutput{Body: body}
}

func toMealType(m app.MealType) mealType {
	return mealType{ID: m.ID, Name: m.Name, MealCount: m.MealCount}
}

func mealTypeConflict(err error, mealCount int) *mealTypeConflictProblem {
	return &mealTypeConflictProblem{
		ErrorModel: huma.ErrorModel{
			Title:  http.StatusText(http.StatusConflict),
			Status: http.StatusConflict,
			Detail: err.Error(),
		},
		MealCount: mealCount,
	}
}

// mealTypeProblem maps a use case's refusal to the status the contract gives it.
func mealTypeProblem(err error) error {
	var inUse *app.MealTypeInUseError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &inUse):
		return mealTypeConflict(inUse, inUse.MealCount)
	case errors.Is(err, app.ErrMealTypeIsLast):
		return mealTypeConflict(err, 0)
	case errors.Is(err, app.ErrMealTypeNotFound):
		return huma.Error404NotFound(err.Error())
	case errors.Is(err, app.ErrMealTypeNameTaken):
		return huma.Error409Conflict(err.Error(), &huma.ErrorDetail{
			Location: "name",
			Message:  err.Error(),
		})
	case errors.Is(err, app.ErrMealTypeNameEmpty):
		return huma.Error422UnprocessableEntity("validation failed", &huma.ErrorDetail{
			Location: "name",
			Message:  err.Error(),
		})
	case errors.Is(err, app.ErrMealTypeReassignInvalid):
		return huma.Error422UnprocessableEntity("validation failed", &huma.ErrorDetail{
			Location: "reassignTo",
			Message:  err.Error(),
		})
	case errors.Is(err, app.ErrMealTypeOrderInvalid):
		return huma.Error422UnprocessableEntity("validation failed", &huma.ErrorDetail{
			Location: "ids",
			Message:  err.Error(),
		})
	default:
		return err
	}
}
