package cli

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const baseURLOption = "base-url"

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// globalOptions work on every command. -h and --help do too, and are found first.
var globalOptions = []Param{
	{Name: baseURLOption, Help: "Ziva's address, without /api. Default: ZIVA_BASE_URL, or " + defaultBaseURL},
}

// commandLine is the arguments split into words and options, in any order. Its
// options aren't checked against the command yet.
type commandLine struct {
	words   []string
	options []givenOption
	help    bool
}

type givenOption struct {
	flag     string // as typed, such as "--name"
	value    string
	hasValue bool
}

// split separates options from words. An option has the same kind in every
// command that has it, so its value is recognised before the command is known.
func split(args []string) commandLine {
	takesValue := map[string]bool{}
	for _, param := range globalOptions {
		takesValue[param.Name] = param.Kind != Switch
	}
	for _, command := range commands {
		for _, param := range command.Options {
			takesValue[param.Name] = param.Kind != Switch
		}
	}

	var line commandLine
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			line.words = append(line.words, args[index+1:]...)
			break
		}
		if arg == "-h" || arg == "--help" {
			line.help = true
			continue
		}
		if len(arg) < 2 || arg[0] != '-' {
			line.words = append(line.words, arg)
			continue
		}
		option := givenOption{flag: arg}
		if flag, value, joined := strings.Cut(arg, "="); joined {
			option = givenOption{flag: flag, value: value, hasValue: true}
		} else if takesValue[strings.TrimPrefix(arg, "--")] && index+1 < len(args) && !looksLikeOption(args[index+1]) {
			index++
			option.value, option.hasValue = args[index], true
		}
		line.options = append(line.options, option)
	}
	return line
}

// looksLikeOption keeps a forgotten value from swallowing the option after it.
func looksLikeOption(arg string) bool { return arg == "-h" || strings.HasPrefix(arg, "--") }

// findCommand returns the command the words name and the words after it.
func findCommand(words []string) (*Command, []string) {
	for index := range commands {
		name := strings.Fields(commands[index].Name)
		if len(words) >= len(name) && strings.Join(words[:len(name)], " ") == commands[index].Name {
			return &commands[index], words[len(name):]
		}
	}
	return nil, nil
}

func findNoun(words []string) *Noun {
	for index := range nouns {
		if len(words) > 0 && nouns[index].Name == words[0] {
			return &nouns[index]
		}
	}
	return nil
}

// unknownCommand explains words that name no command.
func unknownCommand(words []string) *Error {
	noun := findNoun(words)
	switch {
	case len(words) == 0:
		return wrongUsage(nil, "a command is required", "Run `ziva-cli --help` for the list of commands.")
	case noun == nil:
		return wrongUsage(nil, fmt.Sprintf("there is no command %q", words[0]), "Run `ziva-cli --help` for the list of commands.")
	}
	message := fmt.Sprintf("%s needs a command after it", noun.Name)
	if len(words) > 1 {
		message = fmt.Sprintf("%s has no command %q", noun.Name, words[1])
	}
	return wrongUsage(nil, message, fmt.Sprintf("Run `ziva-cli %s --help` for its commands.", noun.Name))
}

// bind checks words and options against the command and returns their values by name.
func bind(command *Command, words []string, options []givenOption) (map[string]string, error) {
	fix := fmt.Sprintf("Follow the usage. See `ziva-cli %s --help`.", command.Name)
	refuse := func(format string, args ...any) error {
		return wrongUsage(command, fmt.Sprintf(format, args...), fix)
	}

	values := map[string]string{}
	for _, option := range options {
		param := findOption(command, option.flag)
		switch {
		case param == nil:
			return nil, refuse("%s has no option %s", command.Name, option.flag)
		case param.Kind == Switch && option.hasValue:
			return nil, refuse("%s takes no value", option.flag)
		case param.Kind != Switch && !option.hasValue:
			return nil, refuse("%s needs a value; write %s=VALUE if the value starts with a dash", option.flag, option.flag)
		}
		if _, repeated := values[param.Name]; repeated {
			return nil, refuse("%s is given more than once", option.flag)
		}
		if err := param.check(option.flag, option.value, refuse); err != nil {
			return nil, err
		}
		values[param.Name] = option.value
	}
	for index, param := range command.Args {
		if index >= len(words) {
			return nil, refuse("<%s> is missing", param.Name)
		}
		if err := param.check("<"+param.Name+">", words[index], refuse); err != nil {
			return nil, err
		}
		values[param.Name] = words[index]
	}
	if len(words) > len(command.Args) {
		return nil, refuse("unexpected argument %q; put quotes around a value with spaces", words[len(command.Args)])
	}
	for _, param := range command.Options {
		if _, given := values[param.Name]; param.Required && !given {
			return nil, refuse("--%s is required", param.Name)
		}
	}
	return values, nil
}

func findOption(command *Command, flag string) *Param {
	for _, params := range [][]Param{command.Options, globalOptions} {
		for index := range params {
			if flag == "--"+params[index].Name {
				return &params[index]
			}
		}
	}
	return nil
}

func (p Param) check(label, value string, refuse func(string, ...any) error) error {
	if len(p.Choices) > 0 && !slices.Contains(p.Choices, value) {
		return refuse("%s must be %s, not %q", label, strings.Join(p.Choices, " or "), value)
	}
	switch p.Kind {
	case Positive:
		if !isPositive(value) {
			return refuse("%s must be a whole number from 1, not %q", label, value)
		}
	case PlanID:
		if value != currentPlan && !isPositive(value) {
			return refuse("%s must be a plan's ID or current, not %q", label, value)
		}
	case PositiveList:
		for _, text := range strings.Split(value, ",") {
			if !isPositive(text) {
				return refuse("%s takes whole numbers from 1, not %q", label, text)
			}
		}
	case Date:
		// Only the form is checked here: a date such as 30 February is Ziva's to
		// refuse, and relative ones such as "today" depend on a time zone.
		if !datePattern.MatchString(value) {
			return refuse("%s must be a date written as YYYY-MM-DD, not %q", label, value)
		}
	case Decimal:
		if number, err := strconv.ParseFloat(value, 64); err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return refuse("%s must be a number, not %q", label, value)
		}
	}
	return nil
}

func isPositive(text string) bool {
	number, err := strconv.ParseInt(text, 10, 64)
	return err == nil && number > 0
}
