package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

// What every command that names a plan shares: a Param of kind PlanID takes the
// plan's ID or `current`, and call.Plan reads it.

// currentPlan is what an agent writes to name the current plan.
const currentPlan = "current"

var getCurrentPlan = Operation{"get-current-plan", "GET", "/current-plan"}

// currentPlanUse belongs to the Uses of every command with a PlanID.
var currentPlanUse = Use{getCurrentPlan, nil}

// Plan returns the ID that a PlanID argument or option names. For `current` it
// asks Ziva, and fails with no_current_plan when no plan is. The ID then takes
// current's place, so that Text and Number give it too and a command that reads
// the plan twice gets the same one.
func (c *Call) Plan(ctx context.Context, name string) (int64, error) {
	if c.Text(name) != currentPlan {
		return c.Number(name), nil
	}
	data, err := c.Send(ctx, getCurrentPlan, nil, nil)
	if err != nil {
		return 0, err
	}
	var answer struct {
		PlanID *int64 `json:"planId"`
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return 0, fmt.Errorf("reading the current plan: %w", err)
	}
	if answer.PlanID == nil {
		return 0, &Error{
			Code: codeNoCurrentPlan, Message: "no plan is current; nothing was changed",
			Fix: "Ask the owner which plan they mean, and give its ID in place of current.",
		}
	}
	c.currentPlanID = *answer.PlanID
	c.values[name] = strconv.FormatInt(*answer.PlanID, 10)
	return *answer.PlanID, nil
}

// namingCurrentPlan adds the plan that `current` meant to the errors after which
// the command is run again: an unknown outcome and a deletion to confirm.
// Another plan may be current by then.
func (c *Call) namingCurrentPlan(err error) error {
	if c.currentPlanID == 0 {
		return err
	}
	problem := toError(err)
	if problem.Code != codeOutcomeUnknown && problem.Code != codeConfirmationRequired {
		return err
	}
	problem.Details["planId"] = c.currentPlanID
	problem.Fix += " If you repeat it, write " + strconv.FormatInt(c.currentPlanID, 10) + " in place of current: another plan may be current by then."
	return problem
}
