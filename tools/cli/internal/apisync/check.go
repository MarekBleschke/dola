// Package apisync fails the checks when Ziva's API and the CLI drift apart. It
// compares the committed OpenAPI document with the command table: every
// operation and every input is either supported by a command or left out on
// purpose, with a reason.
package apisync

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/MarekBleschke/dola/tools/cli/internal/cli"
)

// Exception leaves an operation, or one input of it, out of the CLI on purpose.
type Exception struct {
	Operation string // the operation's ID in the OpenAPI document
	Field     string // a parameter or innermost body field; empty for the whole operation
	Reason    string
}

func (e Exception) String() string {
	if e.Field == "" {
		return e.Operation
	}
	return fmt.Sprintf("%s %q", e.Operation, e.Field)
}

// target is an operation, or one input of it when field isn't empty.
type target struct{ operation, field string }

const orExcept = "or leave it out with an Exception and its reason in tools/cli/internal/apisync/exceptions.go"

// Check compares an OpenAPI document with a command table and its exceptions.
// It returns one message per difference, which says what to do about it. The
// error is for a document that the check can't fully read.
func Check(document []byte, commands []cli.Command, exceptions []Exception) ([]string, error) {
	operations, err := readOperations(document)
	if err != nil {
		return nil, fmt.Errorf("reading the OpenAPI document: %w", err)
	}
	supported, problems := supportedBy(commands, operations)

	excepted := map[target]bool{}
	for _, exception := range exceptions {
		at := target{exception.Operation, exception.Field}
		operation, exists := operations[at.operation]
		switch {
		case excepted[at]:
			problems = append(problems, fmt.Sprintf("the exception %s is listed twice. Remove one.", exception))
		case !exists, at.field != "" && !slices.Contains(operation.inputs, at.field):
			problems = append(problems, fmt.Sprintf("the exception %s is no longer in the API. Remove it.", exception))
		case len(supported[at]) > 0:
			problems = append(problems, fmt.Sprintf("the exception %s is supported by %s. Remove the exception.", exception, strings.Join(supported[at], ", ")))
		case strings.TrimSpace(exception.Reason) == "":
			problems = append(problems, fmt.Sprintf("the exception %s has no reason. Say why the CLI leaves it out.", exception))
		}
		excepted[at] = true
	}

	for id, operation := range operations {
		users := supported[target{id, ""}]
		if len(users) == 0 {
			if !excepted[target{id, ""}] {
				problems = append(problems, fmt.Sprintf("%s (%s) has no command. Add one that lists it in Uses, %s.", id, operation.route, orExcept))
			}
			continue
		}
		for _, input := range operation.inputs {
			if at := (target{id, input}); len(supported[at]) == 0 && !excepted[at] {
				problems = append(problems, fmt.Sprintf("%s takes %q, which no command sends. Let %s send it and list it in Uses, %s.", id, input, strings.Join(users, " or "), orExcept))
			}
		}
	}
	slices.Sort(problems)
	return problems, nil
}

// supportedBy returns the commands behind each operation and input, and the
// problems with what the commands declare.
func supportedBy(commands []cli.Command, operations map[string]operation) (map[target][]string, []string) {
	supported := map[target][]string{}
	var problems []string
	for _, command := range commands {
		for _, use := range command.Uses {
			id, route := use.Operation.ID, use.Operation.Method+" "+use.Operation.Path
			operation, exists := operations[id]
			if !exists {
				problems = append(problems, fmt.Sprintf("%s uses %s, which is not in the API. Update its Operation and Uses.", command.Name, id))
				continue
			}
			if route != operation.route {
				problems = append(problems, fmt.Sprintf("%s calls %s as %s, but the API has it at %s. Update its Operation.", command.Name, id, route, operation.route))
			}
			supported[target{id, ""}] = append(supported[target{id, ""}], command.Name)
			for _, field := range use.Fields {
				if !slices.Contains(operation.inputs, field) {
					problems = append(problems, fmt.Sprintf("%s lists %q for %s, which is not one of its parameters or innermost body fields: %s. Correct its Uses.",
						command.Name, field, id, cmp.Or(strings.Join(operation.inputs, ", "), "it has none")))
					continue
				}
				supported[target{id, field}] = append(supported[target{id, field}], command.Name)
			}
		}
	}
	return supported, problems
}
