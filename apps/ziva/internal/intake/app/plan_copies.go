package app

import (
	"context"
	"errors"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

// ErrPlanNotFound says no plan has that id.
var ErrPlanNotFound = errors.New("no such plan")

// PlanReader reads the user's plans, which intake entries are copied from.
type PlanReader interface {
	// Plan returns the plan with id, its days in order and each recipe meal's
	// recipe with its effective macros per serving as they are now, or
	// ErrPlanNotFound.
	Plan(ctx context.Context, id domain.PlanID) (domain.Plan, error)
}

// PlanCopies copies plans into intake: a snapshot that later changes to the
// plan or its recipes never touch.
type PlanCopies struct {
	days  *Days
	plans PlanReader
}

// NewPlanCopies returns the plan-copying use cases, which add to the intake
// days of days.
func NewPlanCopies(days *Days, plans PlanReader) *PlanCopies {
	return &PlanCopies{days: days, plans: plans}
}

// CopyDay adds an entry on date for each meal of the plan's day dayID,
// after what is already there, and returns the day.
func (c *PlanCopies) CopyDay(ctx context.Context, key requestkeys.Key, date string, planID domain.PlanID, dayID domain.PlanDayID) (domain.Day, error) {
	asked := struct {
		Plan domain.PlanID
		Day  domain.PlanDayID
	}{planID, dayID}
	return c.days.addOnce(ctx, key, "copy-plan-day-into-intake", date, asked, func(ctx context.Context, day domain.Date) ([]domain.Entry, error) {
		plan, err := c.plan(ctx, planID)
		if err != nil {
			return nil, err
		}
		entries, ok := domain.CopyPlanDay(plan, dayID, day)
		if !ok {
			return nil, invalid("dayId", "Choose a day of the plan.")
		}
		return c.days.addAll(ctx, entries)
	})
}

// CopyPlan adds the plan's days onto consecutive dates from start, after what
// is already on them, and returns the day of start.
func (c *PlanCopies) CopyPlan(ctx context.Context, key requestkeys.Key, start string, planID domain.PlanID) (domain.Day, error) {
	asked := struct{ Plan domain.PlanID }{planID}
	return c.days.addOnce(ctx, key, "copy-plan-into-intake", start, asked, func(ctx context.Context, day domain.Date) ([]domain.Entry, error) {
		plan, err := c.plan(ctx, planID)
		if err != nil {
			return nil, err
		}
		if len(plan.Days) == 0 {
			return nil, invalid("planId", "This plan has no days to copy.")
		}
		return c.days.addAll(ctx, domain.CopyPlan(plan, day))
	})
}

func (c *PlanCopies) plan(ctx context.Context, id domain.PlanID) (domain.Plan, error) {
	plan, err := c.plans.Plan(ctx, id)
	if errors.Is(err, ErrPlanNotFound) {
		return domain.Plan{}, invalid("planId", "Choose a plan.")
	}
	return plan, err
}

func invalid(location, message string) error {
	return &InvalidEntryError{Problems: []diagnostics.Diagnostic[string]{{
		Severity: diagnostics.Error, Location: location, Message: message,
	}}}
}
