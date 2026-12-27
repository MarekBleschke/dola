package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/MarekBleschke/dola/tools/cli/internal/zivaapi"
)

// Command is one entry of the command table. Dispatch, the parsing of
// arguments and the help all read it, so a command is complete once its entry is.
type Command struct {
	// Name is "noun verb", or one word for a command about the CLI itself.
	Name    string
	Summary string
	Args    []Param // positional and required, in order
	Options []Param
	// Input describes the JSON object a command reads from standard input.
	// Empty means it reads none.
	Input string
	// Examples are complete command lines, the most common first.
	Examples []string
	// Uses lists every API operation the command may call.
	Uses []Use
	// Run does the work and returns the result to print as JSON. Arguments and
	// options are already checked.
	Run func(ctx context.Context, call *Call) (any, error)
}

// Param is a positional argument or an option.
type Param struct {
	Name     string
	Kind     Kind
	Help     string
	Required bool // for options: arguments are always required
	// Choices are the only values a Text param takes; empty allows any.
	Choices []string
}

// Kind says which values a Param takes.
type Kind int

const (
	Text         Kind = iota
	Positive          // a whole number from 1, such as an ID or a revision
	Switch            // an option without a value
	Date              // a calendar date written as YYYY-MM-DD; Ziva says whether it exists
	Decimal           // a finite number, with or without decimals; Ziva says whether it fits
	PositiveList      // Positive numbers, separated by commas
	PlanID            // Positive or `current`; read it with Call.Plan and list currentPlanUse
)

// Operation is one operation of Ziva's API, as its OpenAPI document names it.
type Operation struct{ ID, Method, Path string }

// Use names the parameters and request body fields of an operation that a
// command can send. Nested fields are joined with dots, and lists add nothing:
// "ingredients.amount". Only the innermost fields are listed. The sync check in
// internal/apisync compares them with the OpenAPI document.
type Use struct {
	Operation Operation
	Fields    []string
}

// Noun is a group of commands.
type Noun struct{ Name, Summary string }

// Call is one run of a command, with its checked arguments and options.
type Call struct {
	command *Command
	client  *zivaapi.Client
	stdin   io.Reader
	values  map[string]string
	// currentPlanID is the plan that `current` meant, 0 when it wasn't used.
	currentPlanID int64
}

// Has reports whether an option was given.
func (c *Call) Has(name string) bool {
	_, given := c.values[name]
	return given
}

// Text returns the value of an argument or option, empty when it wasn't given.
func (c *Call) Text(name string) string { return c.values[name] }

// Number returns the value of a Positive argument or option, 0 when it wasn't given.
func (c *Call) Number(name string) int64 {
	number, _ := strconv.ParseInt(c.values[name], 10, 64)
	return number
}

// Decimal returns the value of a Decimal argument or option, 0 when it wasn't given.
func (c *Call) Decimal(name string) float64 {
	number, _ := strconv.ParseFloat(c.values[name], 64)
	return number
}

// Numbers returns the values of a PositiveList argument or option, in order.
func (c *Call) Numbers(name string) []int64 {
	var numbers []int64
	for _, part := range strings.Split(c.values[name], ",") {
		number, _ := strconv.ParseInt(part, 10, 64)
		numbers = append(numbers, number)
	}
	return numbers
}

// Send calls an operation the command lists in Uses. params fills the {name}
// parts of the path; the others go in the query. A nil body sends none. An
// operation listed with requestKeyField is sent under a request key, and once
// more when its answer is lost. Nothing else is ever sent twice.
func (c *Call) Send(ctx context.Context, operation Operation, params map[string]string, body any) (json.RawMessage, error) {
	index := slices.IndexFunc(c.command.Uses, func(use Use) bool { return use.Operation == operation })
	if index < 0 {
		return nil, fmt.Errorf("the command %q doesn't list the operation %s", c.command.Name, operation.ID)
	}
	path, query := operation.Path, url.Values{}
	for name, value := range params {
		if !slices.Contains(c.command.Uses[index].Fields, name) {
			return nil, fmt.Errorf("the command %q doesn't list the parameter %s of %s", c.command.Name, name, operation.ID)
		}
		if part := "{" + name + "}"; strings.Contains(path, part) {
			path = strings.ReplaceAll(path, part, url.PathEscape(value))
		} else {
			query.Set(name, value)
		}
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	// An interrupt from here on may leave the change saved. Ending the request
	// instead of the program lets the command still say so, with the request key.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	if c.command.Uses[index].takesRequestKey() {
		return c.sendOnce(ctx, operation, path, body)
	}
	return c.client.Request(ctx, operation.Method, path, body)
}

// Read is Send for a request that saves nothing although it isn't a GET, such as
// a preview. Losing its answer leaves no doubt about what was saved.
func (c *Call) Read(ctx context.Context, operation Operation, params map[string]string, body any) (json.RawMessage, error) {
	data, err := c.Send(ctx, operation, params, body)
	var lost *zivaapi.UnknownOutcomeError
	if errors.As(err, &lost) {
		return nil, &zivaapi.UnreachableError{Address: lost.Address, Reason: lost.Reason}
	}
	return data, err
}

// ReadList is Send for an operation that wraps its list in an object, under the
// given field. Every command that returns a list prints it as an array.
func (c *Call) ReadList(ctx context.Context, operation Operation, params map[string]string, body any, field string) (any, error) {
	data, err := c.Send(ctx, operation, params, body)
	if err != nil {
		return nil, err
	}
	var answer map[string]json.RawMessage
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, fmt.Errorf("reading the answer of %s: %w", operation.ID, err)
	}
	list, given := answer[field]
	if !given {
		return nil, fmt.Errorf("the answer of %s has no %s", operation.ID, field)
	}
	return list, nil
}

// ReadObject reads the one JSON object the command takes on standard input. It
// refuses a terminal instead of waiting for someone to type.
func (c *Call) ReadObject() (map[string]json.RawMessage, error) {
	if file, ok := c.stdin.(*os.File); ok {
		if info, err := file.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			return nil, c.wrongInput("no JSON on standard input")
		}
	}
	decoder := json.NewDecoder(c.stdin)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); errors.Is(err, io.EOF) {
		return nil, c.wrongInput("no JSON on standard input")
	} else if err != nil {
		return nil, c.wrongInput("standard input is not valid JSON: " + err.Error())
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, c.wrongInput("standard input must be a JSON object")
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return nil, c.wrongInput("standard input must hold exactly one JSON object")
	}
	return object, nil
}

// wrongOptions refuses options that are each right but don't go together.
func (c *Call) wrongOptions(message string) *Error {
	return wrongUsage(c.command, message, followUsage(c.command))
}

func (c *Call) wrongInput(message string) *Error {
	return wrongUsage(c.command, message, fmt.Sprintf("Send one JSON object on standard input. See `ziva-cli %s --help`.", c.command.Name))
}
