// Package cli implements the shell interface for recipes in Ziva.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/MarekBleschke/dola/tools/cli/internal/zivaapi"
)

const defaultBaseURL = "http://127.0.0.1:8580"

// ErrUsage marks a command-line syntax error.
var ErrUsage = errors.New("usage error")

// Run executes one CLI command and writes its JSON result to stdout.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	baseURL := os.Getenv("ZIVA_BASE_URL")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	global := flag.NewFlagSet("ziva-cli", flag.ContinueOnError)
	global.SetOutput(stderr)
	global.StringVar(&baseURL, "base-url", baseURL, "Ziva server base URL (env ZIVA_BASE_URL)")
	global.Usage = func() { writeUsage(stderr) }
	if err := global.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("%w: %v", ErrUsage, err)
	}
	args = global.Args()
	if len(args) == 0 {
		writeUsage(stderr)
		return fmt.Errorf("%w: command is required", ErrUsage)
	}
	if args[0] == "foods" {
		client, err := zivaapi.New(baseURL)
		if err != nil {
			return fmt.Errorf("invalid base URL: %w", err)
		}
		return runFoods(ctx, client, args[1:], stdout, stderr)
	}
	if args[0] != "recipes" || len(args) < 2 {
		writeUsage(stderr)
		return fmt.Errorf("%w: expected a recipes command", ErrUsage)
	}

	client, err := zivaapi.New(baseURL)
	if err != nil {
		return fmt.Errorf("invalid base URL: %w", err)
	}
	switch args[1] {
	case "list":
		return listRecipes(ctx, client, args[2:], stdout, stderr)
	case "edit":
		return editRecipe(ctx, client, args[2:], stdin, stdout, stderr)
	case "get":
		if len(args) != 3 {
			return fmt.Errorf("%w: usage: ziva-cli [--base-url URL] recipes get <id>", ErrUsage)
		}
		id, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil || id <= 0 {
			return fmt.Errorf("%w: recipe ID must be a positive integer", ErrUsage)
		}
		recipe, err := client.GetRecipe(ctx, id)
		if err != nil {
			return err
		}
		return writeJSON(stdout, recipe)
	case "create":
		return createRecipe(ctx, client, args[2:], stdin, stdout, stderr)
	default:
		return fmt.Errorf("%w: unknown recipes command %q", ErrUsage, args[1])
	}
}

func listRecipes(ctx context.Context, client *zivaapi.Client, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("recipes list", flag.ContinueOnError)
	flags.SetOutput(stderr)
	name := flags.String("name", "", "find recipes by name; each word may match any name word prefix")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: ziva-cli [--base-url URL] recipes list [--name QUERY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("%w: %v", ErrUsage, err)
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("%w: unexpected argument %q", ErrUsage, flags.Arg(0))
	}
	recipes, err := client.ListRecipes(ctx)
	if err != nil {
		return err
	}
	if *name != "" {
		recipes, err = filterRecipes(recipes, *name)
		if err != nil {
			return err
		}
	}
	return writeJSON(stdout, recipes)
}

func filterRecipes(recipes []json.RawMessage, query string) ([]json.RawMessage, error) {
	matches := make([]json.RawMessage, 0, len(recipes))
	for index, raw := range recipes {
		var summary struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &summary); err != nil {
			return nil, fmt.Errorf("reading recipe %d from Ziva's response: %w", index, err)
		}
		if recipeNameMatches(summary.Name, query) {
			matches = append(matches, raw)
		}
	}
	return matches, nil
}

// recipeNameMatches follows Ziva's food and recipe search: every query word
// must prefix some name word, in any order, ignoring case and common Latin
// diacritics. The CLI filters the complete API list and keeps every match.
func recipeNameMatches(name, query string) bool {
	nameWords := searchWords(name)
	for _, want := range searchWords(query) {
		found := false
		for _, word := range nameWords {
			if strings.HasPrefix(word, want) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func searchWords(text string) []string {
	folded := strings.Map(func(r rune) rune {
		r = unicode.ToLower(r)
		if plain, ok := withoutDiacritic[r]; ok {
			return plain
		}
		return r
	}, text)
	return strings.FieldsFunc(folded, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

var withoutDiacritic = func() map[rune]rune {
	groups := map[rune]string{
		'a': "ąàáâãäåā",
		'c': "ćçč",
		'e': "ęèéêëēě",
		'i': "ìíîïī",
		'l': "ł",
		'n': "ńñň",
		'o': "óòôõöøō",
		's': "śšş",
		'u': "ùúûüūů",
		'y': "ýÿ",
		'z': "źżž",
		'r': "ř",
		'd': "ď",
		't': "ť",
	}
	table := make(map[rune]rune)
	for plain, marked := range groups {
		for _, character := range marked {
			table[character] = plain
		}
	}
	return table
}()

func writeJSON(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func writeUsage(writer io.Writer) {
	fmt.Fprintln(writer, "usage: ziva-cli [--base-url URL] recipes list [--name QUERY]")
	fmt.Fprintln(writer, "       ziva-cli [--base-url URL] recipes get <id>")
	fmt.Fprintln(writer, "       ziva-cli [--base-url URL] recipes create < draft.json")
	fmt.Fprintln(writer, "       "+recipeEditUsage)
	fmt.Fprintln(writer, "       ziva-cli [--base-url URL] foods search QUERY")
	fmt.Fprintln(writer, "       ZIVA_BASE_URL sets the server URL; default http://127.0.0.1:8580")
}
