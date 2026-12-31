package apisync

// Exceptions lists what the CLI leaves out for good. A field can be listed
// before its operation has a command.
var Exceptions = []Exception{
	// The server works out a plan's or recipe's items when an agent adds it.
	{"add-plan-items-to-grocery-list", "", "sends the items a device showed for a plan it added offline"},
	{"list-recipe-groceries", "", "fills a device's offline copy of every recipe's groceries"},

	// The current plan is being removed: a plan is always named by its ID.
	{"get-current-plan", "", "is being removed with the current plan; plans list and plans get read plans by ID"},
	{"set-current-plan", "", "is being removed with the current plan"},
	{"get-current-plan-view", "", "is being removed with the current plan; plans view reads a plan's view by ID"},

	// A device reads this to find out whether the server is reachable.
	{"get-health", "", "is a liveness check a device makes, not something an agent does"},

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
