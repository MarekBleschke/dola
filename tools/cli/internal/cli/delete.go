package cli

import (
	"context"
	"fmt"
	"slices"
)

// What every command that deletes a record or clears a day shares. The README
// of this module says how it behaves.

const (
	yesOption    = "yes"
	dryRunOption = "dry-run"
)

// deleteOptions are the options of every such command.
var deleteOptions = []Param{
	{Name: yesOption, Kind: Switch, Help: "Confirm the deletion"},
	{Name: dryRunOption, Kind: Switch, Help: "Only report what would be affected; wins over --yes"},
}

// Deletion is what a command is about to delete, as Ziva holds it now.
type Deletion struct {
	// Record identifies what goes: its type, the IDs or date that name it, and
	// its name when it has one.
	Record map[string]any
	// Effects says what else goes or changes with it, under names of the
	// command's own, all of them also when nothing does. Nil only when the record
	// was already gone.
	Effects map[string]any
	// Unconfirmed lets the deletion go ahead without --yes, such as that of a
	// plan day without meals.
	Unconfirmed bool
}

// deletionResult is the result of a deletion, and of its dry run.
type deletionResult struct {
	Status  string         `json:"status"` // "deleted" or "dry_run"
	Record  map[string]any `json:"record"`
	Effects map[string]any `json:"effects"`
}

// runDelete makes the Run of a command that deletes. read only reads, and remove
// runs once the deletion is confirmed.
func runDelete(
	read func(context.Context, *Call) (Deletion, error),
	remove func(context.Context, *Call) error,
) func(context.Context, *Call) (any, error) {
	return func(ctx context.Context, call *Call) (any, error) {
		deletion, err := read(ctx, call)
		if err != nil {
			return nil, err
		}
		result := deletionResult{Status: "deleted", Record: deletion.Record, Effects: deletion.Effects}
		if result.Effects == nil {
			result.Effects = map[string]any{}
		}
		switch {
		case call.Has(dryRunOption):
			result.Status = "dry_run"
			return result, nil
		case !call.Has(yesOption) && !deletion.Unconfirmed:
			return nil, confirmationRequired(call, result)
		}
		if err := remove(ctx, call); err != nil {
			return nil, err
		}
		return result, nil
	}
}

func confirmationRequired(call *Call, result deletionResult) *Error {
	return &Error{
		Code:    codeConfirmationRequired,
		Message: fmt.Sprintf("%s needs --%s; nothing was changed", call.command.Name, yesOption),
		Fix:     fmt.Sprintf("Ask the owner, telling them what details says would be affected. Once they agree, run it again with --%s.", yesOption),
		Details: map[string]any{"record": result.Record, "effects": result.Effects},
	}
}

// withDeleteOptions adds deleteOptions to a command's own options.
func withDeleteOptions(own ...Param) []Param { return slices.Concat(own, deleteOptions) }
