package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

type parseWarning struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Location string `json:"location" doc:"The field of the parsed ingredient it applies to"`
}

type parsedIngredient struct {
	Ingredient ingredient     `json:"ingredient"`
	Warnings   []parseWarning `json:"warnings" nullable:"false"`
}

type parsedIngredientOutput struct {
	Body parsedIngredient
}

// registerIngredients has no use case behind it: parsing a line is pure domain
// logic that reads and stores nothing.
func registerIngredients(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "parse-ingredient",
		Method:      http.MethodPost,
		Path:        "/ingredients/parse",
		Summary:     "Read a quick-add line as an ingredient, without storing it",
		Tags:        []string{tag},
	}, func(_ context.Context, input *struct {
		Body struct {
			Line string `json:"line"`
		}
	}) (*parsedIngredientOutput, error) {
		return &parsedIngredientOutput{Body: parseIngredientLine(input.Body.Line)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "parse-ingredient-list",
		Method:      http.MethodPost,
		Path:        "/ingredients/parse-list",
		Summary:     "Read pasted text as ingredients, one per line once list markers are removed, without storing them",
		Tags:        []string{tag},
		Errors:      []int{http.StatusUnprocessableEntity},
	}, func(_ context.Context, input *struct {
		Body struct {
			Text string `json:"text"`
		}
	}) (*struct{ Body []parsedIngredient }, error) {
		lines := domain.PastedLines(input.Body.Text)
		if len(lines) > domain.MaxPastedLines {
			return nil, huma.Error422UnprocessableEntity(fmt.Sprintf("At most %d ingredients can be added at once.", domain.MaxPastedLines))
		}
		if len(lines) == 0 {
			return nil, huma.Error422UnprocessableEntity("Paste at least one ingredient, one per line.")
		}
		parsed := make([]parsedIngredient, 0, len(lines))
		for _, line := range lines {
			parsed = append(parsed, parseIngredientLine(line))
		}
		return &struct{ Body []parsedIngredient }{parsed}, nil
	})
}

// parseIngredientLine reads one line the way quick add does. Pasting a list
// reads each of its lines through it too, so both give the same ingredient.
func parseIngredientLine(line string) parsedIngredient {
	parsed, found := domain.ParseIngredient(line)
	warnings := make([]parseWarning, 0, len(found))
	for _, w := range found {
		warnings = append(warnings, parseWarning{Code: string(w.Code), Message: w.Message, Location: w.Location})
	}
	return parsedIngredient{
		Ingredient: ingredient{Amount: parsed.Amount, Unit: parsed.Unit, Name: parsed.Name},
		Warnings:   warnings,
	}
}
