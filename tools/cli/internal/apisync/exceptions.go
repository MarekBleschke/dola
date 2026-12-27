package apisync

import (
	"fmt"
	"slices"
)

// permanent lists what the CLI leaves out for good. A field can be listed
// before its operation has a command.
var permanent = []Exception{
	// The server works out a plan's or recipe's items when an agent adds it.
	{"add-plan-items-to-grocery-list", "", "sends the items a device showed for a plan it added offline"},
	{"list-recipe-groceries", "", "fills a device's offline copy of every recipe's groceries"},

	{"get-current-plan-view", "", "is covered by `plans view current`, which reads which plan is current and then its view"},

	// An agent knows an item by its ID. A device may not have one yet.
	{"change-grocery-item", "addKey", "names an item that a device added offline, before it has an ID"},
	{"move-grocery-items", "afterAddKey", "names an item that a device added offline, before it has an ID"},
	{"move-grocery-items", "items.addKey", "names an item that a device added offline, before it has an ID"},
	{"move-grocery-items", "items.id", "goes with items.addKey; ids does the same for items that have one"},
	{"remove-grocery-item", "addKey", "names an item that a device added offline, before it has an ID"},
	{"undo-grocery-removal", "removal", "names a removal that a device sent before it saw the answer; an agent repeats the removal with --request-key and gets its token"},

	{"add-grocery-items", "checked", "is for an item that a device added and checked offline"},
	{"add-grocery-items", "checkedAt", "is the time of a check that a device made offline"},
	{"set-grocery-checks", "checks.checkedAt", "is the time of a check that a device made offline; without it, Ziva takes its own"},

	{"find-intake-recipes", "", "is the app's recipe search while adding an entry; recipes list finds the same recipes, with the same macros"},
}

// notYet lists what later tickets of issue #22 add. Each ticket has a file of
// its own, not_yet_<ticket>.go, so that tickets worked on side by side don't
// conflict. The ticket deletes its file, or the entries it has dealt with.
var notYet []Exception

// planned puts operations on the notYet list, with the ticket that adds them.
func planned(ticket int, operations ...string) {
	for _, operation := range operations {
		notYet = append(notYet, Exception{Operation: operation, Reason: fmt.Sprintf("not yet: issue #%d adds it", ticket)})
	}
}

// Exceptions returns everything the CLI leaves out, for good or for now.
func Exceptions() []Exception { return slices.Concat(permanent, notYet) }
