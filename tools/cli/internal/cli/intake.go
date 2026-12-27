package cli

import "context"

var (
	getIntakeDay   = Operation{"get-intake-day", "GET", "/intake-days/{date}"}
	listIntakeDays = Operation{"list-intake-days", "GET", "/intake-days"}
)

// dateArg is the date that commands about one day take.
var dateArg = Param{Name: "date", Kind: Date, Help: "The date, YYYY-MM-DD"}

var intakeCommands = []Command{
	{
		Name:     "intake get",
		Summary:  "Read one intake day in full: its entries by meal type, totals, goal and goal range status.",
		Args:     []Param{dateArg},
		Examples: []string{"ziva-cli intake get 2026-03-14"},
		Uses:     []Use{{getIntakeDay, []string{"date"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, getIntakeDay, map[string]string{"date": call.Text("date")}, nil)
		},
	},
	{
		Name:    "intake list",
		Summary: "Read a range of at most 92 intake days, one row per date, without the entries.",
		Options: []Param{
			{Name: "from", Kind: Date, Required: true, Help: "The first date of the range"},
			{Name: "to", Kind: Date, Required: true, Help: "The last date of the range, which is included"},
		},
		Examples: []string{"ziva-cli intake list --from 2026-03-09 --to 2026-03-15"},
		Uses:     []Use{{listIntakeDays, []string{"from", "to"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.ReadList(ctx, listIntakeDays, map[string]string{"from": call.Text("from"), "to": call.Text("to")}, nil, "days")
		},
	},
}
