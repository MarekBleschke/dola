package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
)

type intakeRecent struct {
	Entries []intakeEntry `json:"entries" nullable:"false" doc:"Newest first, at most 20; each is the latest entry of its source, as it was added"`
}

type newRecentEntry struct {
	MealTypeID int64 `json:"mealTypeId,omitempty" doc:"The meal type to add to"`
	EntryID    int64 `json:"entryId,omitempty" doc:"A recently used entry to add again"`
}

func registerRecent(api huma.API, days *app.Days) {
	huma.Register(api, huma.Operation{
		OperationID: "get-intake-recent", Method: http.MethodGet, Path: "/intake-recent",
		Summary: "Read what was recently added in a meal type, without duplicates, newest first", Tags: []string{tag},
	}, func(ctx context.Context, input *struct {
		MealTypeID int64 `query:"mealTypeId" doc:"The meal type to read"`
	}) (*struct{ Body intakeRecent }, error) {
		entries, err := days.Recent(ctx, domain.MealTypeID(input.MealTypeID))
		if err != nil {
			return nil, err
		}
		out := intakeRecent{Entries: make([]intakeEntry, 0, len(entries))}
		for _, entry := range entries {
			out.Entries = append(out.Entries, toEntry(entry))
		}
		return &struct{ Body intakeRecent }{Body: out}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "add-intake-recent-entry", Method: http.MethodPost, Path: "/intake-days/{date}/recent-entries",
		Summary: "Add a recently used entry again to a meal type of an intake day: a food or recipe is copied again from its current state, or from the entry's own copy once deleted", Tags: []string{tag},
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusNotFound, http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		Date string `path:"date" doc:"A calendar date, YYYY-MM-DD"`
		Body newRecentEntry
	}) (*dayOutput, error) {
		body := input.Body
		return dayResult(days.AddRecentAgain(ctx, input.Key(), input.Date, domain.MealTypeID(body.MealTypeID), domain.EntryID(body.EntryID)))
	})
}
