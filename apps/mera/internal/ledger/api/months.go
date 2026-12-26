package api

import (
	"context"
	"net/http"
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/app"
	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

const monthStatusPath = monthPath + "/status"

type monthStatusInput struct {
	MonthInput
	Body struct {
		Status              string   `json:"status" enum:"open,finished"`
		CoverageReviewToken string   `json:"coverageReviewToken,omitempty" pattern:"^[0-9a-f]{64}$"`
		UncheckedItemIDs    []string `json:"uncheckedItemIds,omitempty" nullable:"false" maxItems:"1000" doc:"The unchecked balances that the user saw and accepts"`
	}
}

type monthBlocker struct {
	Kind string `json:"kind" enum:"budget-amount,missing-balance,earlier-month-open,later-month-finished"`
	ID   string `json:"id" doc:"ID of the entry or item, or the month to finish or reopen first"`
	Name string `json:"name"`
}

type monthStatus struct {
	Month             string               `json:"month"`
	Status            string               `json:"status" enum:"open,finished"`
	Blockers          []monthBlocker       `json:"blockers,omitempty" doc:"What keeps the month from being finished or reopened"`
	CoverageReview    *monthCoverageReview `json:"coverageReview,omitempty" doc:"Given with uncheckedBalances when the month can be finished once the user accepts both"`
	UncheckedBalances []uncheckedBalance   `json:"uncheckedBalances,omitempty" doc:"Balances that weren't checked in the month, to accept or check before finishing it"`
}

type monthCoverageReview struct {
	Token         string   `json:"token"`
	ShortageGrosz int64    `json:"shortageGrosz"`
	AffectedNames []string `json:"affectedNames"`
}

type uncheckedBalance struct {
	ID   string `json:"id" doc:"ID of the item"`
	Name string `json:"name"`
}

type monthStatusOutput struct {
	Status int
	Body   monthStatus
}

func registerMonthStatus(api huma.API, months *app.Months) {
	huma.Register(api, huma.Operation{
		OperationID: "get-month-status",
		Method:      http.MethodGet,
		Path:        monthStatusPath,
		Summary:     "Read whether a month is open or finished",
		Tags:        []string{tag},
		Errors:      []int{http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *MonthInput) (*monthStatusOutput, error) {
		finished, err := months.Finished(ctx, input.Month)
		if err != nil {
			return nil, monthProblem(err)
		}
		status := "open"
		if finished {
			status = "finished"
		}
		return toMonthStatus(input.Month, status, domain.Completion{}), nil
	})

	schema := api.OpenAPI().Components.Schemas.Schema(reflect.TypeFor[monthStatus](), true, "")
	huma.Register(api, huma.Operation{
		OperationID: "set-month-status",
		Method:      http.MethodPut,
		Path:        monthStatusPath,
		Summary:     "Finish a complete month, or reopen the latest finished one for corrections",
		Tags:        []string{tag},
		Errors:      []int{http.StatusUnprocessableEntity, http.StatusInternalServerError},
		Responses: map[string]*huma.Response{
			"409": {
				Description: "The status is unchanged because completion requirements are missing or another month comes first",
				Content:     map[string]*huma.MediaType{"application/json": {Schema: schema}},
			},
		},
	}, func(ctx context.Context, input *monthStatusInput) (*monthStatusOutput, error) {
		if input.Body.Status == "open" {
			completion, err := months.Reopen(ctx, input.Month)
			if err != nil {
				return nil, monthProblem(err)
			}
			if !completion.Ready() {
				return toMonthStatus(input.Month, "finished", completion), nil
			}
			return toMonthStatus(input.Month, "open", completion), nil
		}
		completion, err := months.Finish(ctx, input.Month, domain.Review{
			ShortageToken: input.Body.CoverageReviewToken, UncheckedIDs: input.Body.UncheckedItemIDs,
		})
		if err != nil {
			return nil, monthProblem(err)
		}
		if !completion.Ready() {
			return toMonthStatus(input.Month, "open", completion), nil
		}
		return toMonthStatus(input.Month, "finished", completion), nil
	})
}

// toMonthStatus returns a month's status, which is a conflict when something kept it from
// being finished or reopened.
func toMonthStatus(month, status string, completion domain.Completion) *monthStatusOutput {
	output := &monthStatusOutput{Status: http.StatusOK, Body: monthStatus{Month: month, Status: status}}
	if !completion.Ready() {
		output.Status = http.StatusConflict
	}
	for _, blocker := range completion.Blockers {
		output.Body.Blockers = append(output.Body.Blockers, monthBlocker{string(blocker.Kind), blocker.ID, blocker.Name})
	}
	if shortage := completion.Shortage; shortage != nil {
		output.Body.CoverageReview = &monthCoverageReview{shortage.ReviewToken, shortage.ShortageGrosz, shortage.AffectedNames}
	}
	for _, balance := range completion.Unchecked {
		output.Body.UncheckedBalances = append(output.Body.UncheckedBalances, uncheckedBalance(balance))
	}
	return output
}

func monthProblem(err error) error {
	return problem(err, "Could not access the month status")
}
