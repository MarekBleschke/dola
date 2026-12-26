package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/app"
	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/saves"
)

const snapshotPath = monthPath + "/snapshot"

type SnapshotItemID struct {
	ItemID string `path:"itemId" pattern:"^[A-Za-z0-9_-]{1,64}$"`
}

type skarbonkaHoldingsInput struct {
	MonthInput
	SnapshotItemID
	saves.Key
	Body struct {
		HoldingIDs []string `json:"holdingIds" nullable:"false" minItems:"1" maxItems:"100"`
	}
}

type snapshotItem struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Kind       string   `json:"kind" enum:"account,deposit,fund,cash,asset,investment,liability"`
	AccountID  *string  `json:"accountId" nullable:"true"`
	HoldingIDs []string `json:"holdingIds,omitempty"`
	// Like the name, these are the same in every month. Only a skarbonka has them.
	TargetGrosz *int64  `json:"targetGrosz,omitempty" doc:"Target amount of a skarbonka in PLN grosz"`
	TargetMonth *string `json:"targetMonth,omitempty" doc:"Month by whose end a skarbonka should reach its target amount"`
	Note        string  `json:"note,omitempty" doc:"Note of a skarbonka"`
}

type snapshotEntry struct {
	Item         snapshotItem          `json:"item"`
	AmountGrosz  *int64                `json:"amountGrosz" nullable:"true" doc:"Balance at the end of the month, or null before the opening transaction"`
	StartGrosz   *int64                `json:"startGrosz" nullable:"true" doc:"Balance at the start of the month, or null when the item had none"`
	Transactions []snapshotTransaction `json:"transactions" nullable:"false" doc:"The month's transactions by day, the opening one first"`
	FormerNote   string                `json:"formerNote,omitempty" doc:"Note about the month's balance from before balances were sums of transactions"`
	// Only an open month has these.
	Checked                    bool   `json:"checked,omitempty" doc:"Whether the balance is still the one last set as the amount of the month"`
	SuggestedContributionGrosz *int64 `json:"suggestedContributionGrosz,omitempty" doc:"How much to add to a skarbonka this month, in grosz, to reach its target amount by its target month"`
	TargetStatus               string `json:"targetStatus,omitempty" enum:"reached,overdue" doc:"Whether the balance of a skarbonka has reached its target amount, or is below it after the target month"`
}

type snapshotTransaction struct {
	ID           string                `json:"id" doc:"ID of the transaction, or of the budget entry of a contribution"`
	Day          string                `json:"day" format:"date"`
	AmountGrosz  int64                 `json:"amountGrosz" doc:"Signed PLN amount in grosz. A negative one lowers the balance"`
	Description  string                `json:"description"`
	IsOpening    bool                  `json:"isOpening" doc:"Whether it holds the balance that the item starts with"`
	Contribution *snapshotContribution `json:"contribution,omitempty" doc:"Given when it is an amount recorded in the budget, which edit-contribution changes in both places"`
	Pair         *snapshotPair         `json:"pair,omitempty" doc:"The other one of two transactions that are changed and deleted together: a transfer, or a skarbonka's transaction that is recorded on what backs it too"`
}

type snapshotPair struct {
	ItemID      string `json:"itemId"`
	AmountGrosz int64  `json:"amountGrosz"`
}

type snapshotContribution struct {
	EntryID   string `json:"entryId"`
	EntryName string `json:"entryName"`
}

type skarbonkaCoverage struct {
	Pending          bool                  `json:"pending"`
	ShortageGrosz    int64                 `json:"shortageGrosz"`
	UnallocatedGrosz int64                 `json:"unallocatedGrosz"`
	Groups           []skarbonkaHoldingSet `json:"groups" nullable:"false" doc:"Where money is missing or spare. Empty while pending"`
}

type skarbonkaHoldingSet struct {
	HoldingIDs     []string `json:"holdingIds" nullable:"false" doc:"An account or deposit, or several that a skarbonka is kept on together"`
	SkarbonkaIDs   []string `json:"skarbonkaIds" nullable:"false" doc:"The skarbonki that draw from them"`
	AvailableGrosz int64    `json:"availableGrosz" doc:"What they hold, with a negative balance as zero"`
	NeededGrosz    int64    `json:"neededGrosz" doc:"What the skarbonki need of it. More than availableGrosz is missing, and less is spare"`
}

type snapshotOutput struct {
	Body struct {
		Month                string             `json:"month"`
		Date                 string             `json:"date" format:"date"`
		Entries              []snapshotEntry    `json:"entries"`
		NetWorthGrosz        int64              `json:"netWorthGrosz" doc:"Subtotal in PLN grosz when incomplete"`
		Complete             bool               `json:"complete"`
		MissingItemIDs       []string           `json:"missingItemIds"`
		HistoricalTotalsOnly bool               `json:"historicalTotalsOnly,omitempty" doc:"Excel totals are available, with no detail to calculate a subtotal"`
		Coverage             *skarbonkaCoverage `json:"coverage,omitempty"`
	}
}

func registerSnapshots(api huma.API, receipts *saves.Receipts, salda *app.Salda) {
	huma.Register(api, huma.Operation{
		OperationID: "get-snapshot",
		Method:      http.MethodGet,
		Path:        snapshotPath,
		Summary:     "Read a month-end snapshot and its net worth in PLN",
		Tags:        []string{tag},
		Errors:      []int{http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *MonthInput) (*snapshotOutput, error) {
		snapshot, err := salda.Snapshot(ctx, input.Month)
		if err != nil {
			return nil, saldaProblem(err)
		}
		return toSnapshot(snapshot), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "set-skarbonka-holdings",
		Method:      http.MethodPut,
		Path:        snapshotPath + "/{itemId}/holdings",
		Summary:     "Set the accounts and term deposits backing a skarbonka from this month",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *skarbonkaHoldingsInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "set-skarbonka-holdings", input, func(ctx context.Context) error {
			return saldaProblem(salda.SetHoldings(ctx, input.ItemID, input.Month, input.Body.HoldingIDs))
		})
	})
}

// toSnapshot returns the snapshot as the API gives it.
func toSnapshot(snapshot domain.Snapshot) *snapshotOutput {
	output := new(snapshotOutput)
	output.Body.Month = snapshot.Month
	output.Body.Date = snapshot.Date
	output.Body.Entries = make([]snapshotEntry, 0, len(snapshot.Entries))
	for _, entry := range snapshot.Entries {
		output.Body.Entries = append(output.Body.Entries, toSnapshotEntry(entry))
	}
	output.Body.NetWorthGrosz = snapshot.NetWorthGrosz
	output.Body.Complete = snapshot.Complete
	output.Body.MissingItemIDs = append([]string{}, snapshot.MissingItemIDs...)
	output.Body.HistoricalTotalsOnly = snapshot.OnlyExcelTotals
	if coverage := snapshot.Coverage; coverage != nil {
		output.Body.Coverage = &skarbonkaCoverage{
			Pending: coverage.Pending, ShortageGrosz: coverage.ShortageGrosz,
			UnallocatedGrosz: coverage.UnallocatedGrosz, Groups: make([]skarbonkaHoldingSet, 0, len(coverage.Groups)),
		}
		for _, group := range coverage.Groups {
			output.Body.Coverage.Groups = append(output.Body.Coverage.Groups, skarbonkaHoldingSet{
				HoldingIDs: group.HoldingIDs, SkarbonkaIDs: append([]string{}, group.SkarbonkaIDs...),
				AvailableGrosz: group.AvailableGrosz, NeededGrosz: group.NeededGrosz,
			})
		}
	}
	return output
}

func toSnapshotEntry(entry domain.SnapshotEntry) snapshotEntry {
	row := snapshotEntry{
		Item: toSnapshotItem(entry.Item), AmountGrosz: entry.AmountGrosz, StartGrosz: entry.StartGrosz,
		Transactions: make([]snapshotTransaction, 0, len(entry.Transactions)), FormerNote: entry.FormerNote,
		Checked: entry.IsChecked, SuggestedContributionGrosz: entry.SuggestedContributionGrosz, TargetStatus: string(entry.TargetStatus),
	}
	for _, made := range entry.Transactions {
		transaction := snapshotTransaction{
			ID: made.ID, Day: made.Day, AmountGrosz: made.AmountGrosz, Description: made.Description, IsOpening: made.IsOpening,
		}
		if from := made.Contribution; from != nil {
			transaction.Contribution = &snapshotContribution{from.EntryID, from.EntryName}
		}
		if made.Pair != (domain.Pair{}) {
			transaction.Pair = &snapshotPair{made.Pair.ItemID, made.Pair.AmountGrosz}
		}
		row.Transactions = append(row.Transactions, transaction)
	}
	return row
}

func toSnapshotItem(item domain.Item) snapshotItem {
	row := snapshotItem{ID: item.ID, Name: item.Name, Kind: string(item.Kind), HoldingIDs: item.HoldingIDs,
		TargetGrosz: item.Target.AmountGrosz, TargetMonth: item.Target.Month, Note: item.Target.Note}
	if len(item.HoldingIDs) == 1 {
		row.AccountID = &item.HoldingIDs[0]
	}
	return row
}

func saldaProblem(err error) error {
	return problem(err, "Could not read or save Salda")
}
