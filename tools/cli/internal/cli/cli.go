// Package cli is the command line of ziva-cli: its table of commands, and what
// every command shares. The README of this module says how to add a command.
package cli

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"slices"

	"github.com/MarekBleschke/dola/tools/cli/internal/zivaapi"
)

const defaultBaseURL = "http://127.0.0.1:8580"

// nouns are the groups of commands, in the order help lists them.
var nouns = []Noun{
	{"recipes", "Find, read, create, duplicate, edit and delete recipes, and read ingredients."},
	{"plans", "Prepare plans, read what they yield and choose the current one."},
	{"foods", "Find, read, create, edit and delete foods, and search the Catalog."},
	{"books", "Keep recipe books, and file recipes and variant groups in them."},
	{"variant-groups", "Keep the groups of recipes that are versions of one dish."},
	{"groceries", "Read and keep grocery lists and their items."},
	{"meal-types", "Keep the ordered list of meal types that plans and intake use."},
	{"intake", "Record, copy and correct what was eaten on a date, and read a date or a range."},
	{"goals", "Read and set the daily goals and their tolerances."},
}

// commands is the command table, in the order help lists it. init fills it,
// because the help that commands point to reads the table itself.
var commands []Command

func init() {
	commands = slices.Concat(recipeCommands, planCommands, planChangeCommands, foodCommands, groceryCommands, bookCommands, variantGroupCommands,
		mealTypeCommands, intakeCommands, intakeEntryCommands, goalCommands, []Command{versionCommand})
}

// Commands returns the command table.
func Commands() []Command { return slices.Clone(commands) }

// Run runs one command line and returns its exit code. The result goes to stdout
// as JSON; an error goes to stderr as JSON and leaves stdout empty.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	err := run(ctx, args, stdin, stdout)
	if err == nil {
		return exitSuccess
	}
	problem := toError(err)
	_ = writeJSON(stderr, problem)
	if problem.Code == codeWrongUsage {
		return exitUsage
	}
	return exitFailure
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer) error {
	line := split(args)
	if line.help {
		return writeHelp(stdout, line.words)
	}
	if len(line.words) == 0 && len(line.options) == 1 && line.options[0] == (givenOption{flag: "--version"}) {
		line = commandLine{words: []string{versionCommand.Name}}
	}
	command, words := findCommand(line.words)
	if command == nil {
		return unknownCommand(line.words)
	}
	values, err := bind(command, words, line.options)
	if err != nil {
		return err
	}
	baseURL, given := values[baseURLOption]
	if !given {
		if baseURL = os.Getenv("ZIVA_BASE_URL"); baseURL == "" {
			baseURL = defaultBaseURL
		}
	}
	client, err := zivaapi.New(baseURL)
	if err != nil {
		return wrongUsage(command, err.Error(), "Set --base-url or ZIVA_BASE_URL to an address such as "+defaultBaseURL+".")
	}
	call := &Call{command: command, client: client, stdin: stdin, values: values}
	result, err := command.Run(ctx, call)
	if err != nil {
		return call.namingCurrentPlan(err)
	}
	return writeJSON(stdout, result)
}

func writeJSON(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}
