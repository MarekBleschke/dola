package cli

import (
	"slices"
	"strings"
	"testing"
)

// TestTheCommandTableIsComplete catches an entry that dispatch, help or the
// parsing of options can't work with.
func TestTheCommandTableIsComplete(t *testing.T) {
	names := map[string]bool{}
	switches := map[string]bool{}
	for _, param := range globalOptions {
		switches[param.Name] = param.Kind == Switch
	}
	for _, command := range commands {
		if names[command.Name] {
			t.Errorf("%s is in the table twice", command.Name)
		}
		names[command.Name] = true
		if noun, _, nested := strings.Cut(command.Name, " "); nested && findNoun([]string{noun}) == nil {
			t.Errorf("%s: %q is not in nouns", command.Name, noun)
		}
		if command.Summary == "" || len(command.Examples) == 0 || len(command.Uses) == 0 || command.Run == nil {
			t.Errorf("%s lacks a summary, an example, its operations or its Run", command.Name)
		}
		for _, example := range command.Examples {
			if !strings.Contains(example, "ziva-cli "+command.Name) {
				t.Errorf("%s: the example %q shows another command", command.Name, example)
			}
		}
		params := map[string]bool{baseURLOption: true}
		for _, param := range append(command.Args[:len(command.Args):len(command.Args)], command.Options...) {
			if params[param.Name] {
				t.Errorf("%s has two parameters named %s", command.Name, param.Name)
			}
			params[param.Name] = true
			if param.Kind == PlanID && !slices.ContainsFunc(command.Uses, func(use Use) bool { return use.Operation == getCurrentPlan }) {
				t.Errorf("%s takes a plan's ID or current in %s without listing currentPlanUse", command.Name, param.Name)
			}
			if param.Help == "" {
				t.Errorf("%s: %s lacks help", command.Name, param.Name)
			}
		}
		for _, use := range command.Uses {
			if ownKeys[use.Operation] != 0 && !use.takesRequestKey() {
				t.Errorf("%s uses %s without listing its key, so a lost answer wouldn't be repeated", command.Name, use.Operation.ID)
			}
			if use.takesRequestKey() && !params[requestKeyOption.Name] {
				t.Errorf("%s sends a request key for %s but lacks requestKeyOption", command.Name, use.Operation.ID)
			}
		}
		for _, param := range command.Options {
			isSwitch := param.Kind == Switch
			if known, seen := switches[param.Name]; seen && known != isSwitch {
				t.Errorf("--%s takes a value in one command and none in another", param.Name)
			}
			switches[param.Name] = isSwitch
		}
	}
}
