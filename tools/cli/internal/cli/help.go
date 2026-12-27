package cli

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

const programUsage = "ziva-cli <noun> <verb> [arguments] [options]"

func (p Param) placeholder() string {
	if len(p.Choices) > 0 {
		return "--" + p.Name + " <" + strings.Join(p.Choices, "|") + ">"
	}
	switch p.Kind {
	case PositiveList:
		return "--" + p.Name + " <number,...>"
	case PlanID:
		return "--" + p.Name + " <number|current>"
	case Switch:
		return "--" + p.Name
	case Positive, Decimal:
		return "--" + p.Name + " <number>"
	case Date:
		return "--" + p.Name + " <YYYY-MM-DD>"
	default:
		return "--" + p.Name + " <text>"
	}
}

func (c *Command) usage() string {
	parts := []string{"ziva-cli", c.Name}
	for _, param := range c.Args {
		parts = append(parts, "<"+param.Name+">")
	}
	for _, param := range c.Options {
		if param.Required {
			parts = append(parts, param.placeholder())
		} else {
			parts = append(parts, "["+param.placeholder()+"]")
		}
	}
	if c.Input != "" {
		parts = append(parts, "< input.json")
	}
	return strings.Join(parts, " ")
}

// writeHelp prints the help of what the words name: a command, else a noun, else
// the program.
func writeHelp(out io.Writer, words []string) error {
	var text strings.Builder
	if command, _ := findCommand(words); command != nil {
		commandHelp(&text, command)
	} else if noun := findNoun(words); noun != nil {
		nounHelp(&text, noun)
	} else {
		programHelp(&text)
	}
	_, err := io.WriteString(out, text.String())
	return err
}

func commandHelp(out io.Writer, command *Command) {
	fmt.Fprintf(out, "Usage: %s\n\n%s\n", command.usage(), command.Summary)
	examples(out, command.Examples)
	if command.Input != "" {
		fmt.Fprintf(out, "\nInput:\n  One JSON object on standard input.\n  %s\n", strings.ReplaceAll(command.Input, "\n", "\n  "))
	}
	rows := [][2]string{}
	for _, param := range command.Args {
		rows = append(rows, [2]string{"<" + param.Name + ">", param.Help})
	}
	table(out, "Arguments", rows)
	options(out, command.Options)
}

func nounHelp(out io.Writer, noun *Noun) {
	fmt.Fprintf(out, "Usage: ziva-cli %s <verb> [arguments] [options]\n\n%s\n", noun.Name, noun.Summary)
	var lines []string
	var rows [][2]string
	for index := range commands {
		if command := &commands[index]; strings.HasPrefix(command.Name, noun.Name+" ") {
			lines = append(lines, command.Examples[0])
			rows = append(rows, [2]string{command.Name, command.Summary})
		}
	}
	examples(out, lines)
	table(out, "Commands", rows)
	options(out, nil)
	fmt.Fprintf(out, "\nRun `ziva-cli %s <verb> --help` for one command.\n", noun.Name)
}

func programHelp(out io.Writer) {
	fmt.Fprintf(out, "Usage: %s\n\nWork with a Ziva server: its recipes, plans, foods, grocery lists, intake and daily goals.\n", programUsage)
	examples(out, []string{
		`ziva-cli recipes list --query "lentil soup"`,
		"ziva-cli recipes get 42",
		"ziva-cli recipes edit --help",
	})
	var rows [][2]string
	for _, noun := range nouns {
		rows = append(rows, [2]string{noun.Name, noun.Summary})
	}
	for _, command := range commands {
		if !strings.Contains(command.Name, " ") {
			rows = append(rows, [2]string{command.Name, command.Summary})
		}
	}
	table(out, "Commands", rows)
	options(out, nil)
	fmt.Fprint(out, `
Output:
  Results are JSON on standard output. Errors are one JSON object on standard
  error, with code, message and fix, and sometimes status, errors and details.
  Only help is plain text. Nothing ever prompts.
`)
	table(out, "Exit codes", [][2]string{{"0", "success"}, {"1", "failure"}, {"2", "wrong usage"}})
	rows = nil
	for _, item := range errorCodes {
		rows = append(rows, [2]string{item.code, item.meaning})
	}
	table(out, "Error codes", rows)
	fmt.Fprint(out, `
Run `+"`ziva-cli <noun> --help`"+` for the commands of a noun.
Setup guide: https://github.com/MarekBleschke/dola/blob/main/apps/ziva/docs/agent-cli.md
`)
}

func examples(out io.Writer, lines []string) {
	fmt.Fprintf(out, "\nExamples:\n  %s\n", strings.Join(lines, "\n  "))
}

func options(out io.Writer, params []Param) {
	var rows [][2]string
	for _, param := range append(params[:len(params):len(params)], globalOptions...) {
		help := param.Help
		if param.Required {
			help += " (required)"
		}
		rows = append(rows, [2]string{param.placeholder(), help})
	}
	table(out, "Options", append(rows, [2]string{"-h, --help", "Show this help"}))
}

func table(out io.Writer, title string, rows [][2]string) {
	if len(rows) == 0 {
		return
	}
	fmt.Fprintf(out, "\n%s:\n", title)
	columns := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		fmt.Fprintf(columns, "  %s\t%s\n", row[0], row[1])
	}
	columns.Flush()
}
