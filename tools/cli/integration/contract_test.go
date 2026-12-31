package integration_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/cli"
	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

// These tests hold for every command. The help test reads the command table, so
// a new command joins it by itself.

// noServer fails the test when a command contacts the server.
func noServer(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestHelpWorksEverywhereWithoutTheServer(t *testing.T) {
	baseURL := noServer(t)
	topics := map[string]bool{"": true}
	for _, command := range cli.Commands() {
		topics[command.Name] = true
		if noun, _, nested := strings.Cut(command.Name, " "); nested {
			topics[noun] = true
		}
	}
	for topic := range topics {
		words := strings.Fields(topic)
		for _, args := range [][]string{
			append(words[:len(words):len(words)], "--help"),
			append(words[:len(words):len(words)], "-h"),
			append([]string{"--help"}, words...),
			append(words[:len(words):len(words)], "--no-such-option", "--revision", "--help"),
			append([]string{"--base-url", "not a url"}, append(words[:len(words):len(words)], "-h")...),
		} {
			result := testsupport.Run(t, baseURL, args...)
			usage := strings.TrimSpace("Usage: ziva-cli " + topic)
			if result.ExitCode != 0 || result.Stderr != "" || !strings.HasPrefix(result.Stdout, usage) {
				t.Errorf("ziva-cli %q exited %d, want help starting with %q\nstdout: %s\nstderr: %s", args, result.ExitCode, usage, result.Stdout, result.Stderr)
			}
			examples := strings.Index(result.Stdout, "\nExamples:\n")
			reference := strings.Index(result.Stdout, "\nOptions:\n")
			if examples < 0 || reference < examples {
				t.Errorf("ziva-cli %q: want the examples before the options:\n%s", args, result.Stdout)
			}
		}
	}

	// Extra or wrong arguments still show the closest help.
	for prefix, args := range map[string][]string{
		"Usage: ziva-cli recipes edit": {"recipes", "edit", "x", "y", "z", "--help"},
		"Usage: ziva-cli recipes <":    {"recipes", "nonsense", "--help"},
		"Usage: ziva-cli <":            {"nonsense", "--help"},
	} {
		if result := testsupport.Run(t, baseURL, args...); result.ExitCode != 0 || !strings.HasPrefix(result.Stdout, prefix) {
			t.Errorf("ziva-cli %q exited %d, want help starting with %q\n%s", args, result.ExitCode, prefix, result.Stdout)
		}
	}
}

func TestWrongUsageIsAJSONErrorAndNeverReachesTheServer(t *testing.T) {
	baseURL := noServer(t)
	for _, test := range []struct {
		args    []string
		input   string
		message string
	}{
		{args: nil, message: "command"},
		{args: []string{"nonsense"}, message: "nonsense"},
		{args: []string{"recipes"}, message: "recipes"},
		{args: []string{"recipes", "nonsense"}, message: "nonsense"},
		{args: []string{"recipes", "list", "--nmae", "soup"}, message: "--nmae"},
		{args: []string{"recipes", "list", "--revision", "3"}, message: "--revision"},
		{args: []string{"recipes", "list", "--query"}, message: "--query"},
		{args: []string{"recipes", "list", "--query", "--base-url", baseURL}, message: "--query"},
		{args: []string{"recipes", "list", "--query", "a", "--query", "b"}, message: "--query"},
		{args: []string{"recipes", "get"}, message: "<id>"},
		{args: []string{"recipes", "get", "soup"}, message: "soup"},
		{args: []string{"recipes", "get", "0"}, message: "0"},
		{args: []string{"recipes", "get", "1", "2"}, message: "2"},
		{args: []string{"recipes", "edit", "1"}, input: `{"name":"Soup"}`, message: "--revision"},
		{args: []string{"recipes", "edit", "1", "--revision", "new"}, input: `{"name":"Soup"}`, message: "--revision"},
		{args: []string{"recipes", "edit", "1", "--revision", "1"}, input: `{}`, message: "empty"},
		{args: []string{"recipes", "edit", "1", "--revision", "1"}, input: `{"id":2}`, message: `"id"`},
		{args: []string{"recipes", "create"}, message: "standard input"},
		{args: []string{"recipes", "create"}, input: `{"name":`, message: "JSON"},
		{args: []string{"recipes", "create"}, input: `["Soup"]`, message: "object"},
		{args: []string{"recipes", "create"}, input: `null`, message: "object"},
		{args: []string{"recipes", "create"}, input: `{"name":"Soup"} {"name":"Stew"}`, message: "one JSON object"},
		{args: []string{"recipes", "create", "--request-key", ""}, input: `{"name":"Soup"}`, message: "--request-key"},
		{args: []string{"recipes", "duplicate", "1"}, message: "--name"},
		{args: []string{"recipes", "edit", "1", "--revision", "1", "--request-key", "a"}, input: `{"name":"Soup"}`, message: "--request-key"},
		{args: []string{"recipes", "delete"}, message: "<id>"},
		{args: []string{"recipes", "delete", "soup", "--yes"}, message: "soup"},
		{args: []string{"recipes", "delete", "1", "--yes=false"}, message: "--yes"},
		{args: []string{"recipes", "parse-ingredient"}, message: "<line>"},
		{args: []string{"recipes", "parse-ingredient-list"}, message: "standard input"},
		{args: []string{"foods", "search"}, message: "--query"},
		{args: []string{"foods", "find-barcode", "590 0259"}, message: "8 to 14 digits"},
		{args: []string{"foods", "find-barcode", "1234567"}, message: "8 to 14 digits"},
		{args: []string{"foods", "get", "oats"}, message: "oats"},
		{args: []string{"foods", "create"}, message: "standard input"},
		{args: []string{"foods", "edit", "1"}, input: `{"name":"Oats"}`, message: "--revision"},
		{args: []string{"foods", "edit", "1", "--revision", "1"}, input: `{"calories":300}`, message: `"calories"`},
		{args: []string{"foods", "delete"}, message: "<id>"},
		{args: []string{"intake", "get", "today"}, message: "YYYY-MM-DD"},
		{args: []string{"intake", "list", "--from", "2026-12-1", "--to", "2026-12-05"}, message: "--from"},
		{args: []string{"intake", "list", "--from", "2026-12-01"}, message: "--to"},
		{args: []string{"intake", "add-food", "2026-12-05", "--meal-type", "1", "--amount", "50", "--unit", "g"}, message: "--catalog-key"},
		{args: []string{"intake", "add-food", "2026-12-05", "--meal-type", "1", "--food", "2", "--catalog-key", "off:1", "--amount", "50", "--unit", "g"}, message: "--catalog-key"},
		{args: []string{"intake", "add-food", "2026-12-05", "--food", "2", "--amount", "50", "--unit", "g"}, message: "--meal-type"},
		{args: []string{"intake", "add-new-food", "2026-12-05", "--meal-type", "1", "--amount", "50", "--unit", "g"}, message: "standard input"},
		{args: []string{"intake", "add-recipe", "yesterday", "--meal-type", "1", "--recipe", "2", "--servings", "1"}, message: "YYYY-MM-DD"},
		{args: []string{"intake", "add-calories", "2026-12-05", "--meal-type", "1", "--name", "Bun"}, message: "--calories"},
		{args: []string{"intake", "copy-plan", "2026-12-05", "--plan", "current"}, message: "whole number"},
		{args: []string{"intake", "copy-plan-day", "2026-12-05", "--plan", "1"}, message: "--day"},
		{args: []string{"intake", "edit-calories", "2026-12-05", "--entry", "1"}, message: "nothing to change"},
		{args: []string{"intake", "clear-day"}, message: "<date>"},
		{args: []string{"goals", "set", "--from", "01.12.2026"}, input: `{}`, message: "--from"},
		{args: []string{"goals", "set-day", "2026-12-05", "--calories", "many", "--protein", "1", "--carbs", "1", "--fat", "1"}, message: "--calories"},
		{args: []string{"goals", "set-day", "2026-12-05", "--calories", "NaN", "--protein", "1", "--carbs", "1", "--fat", "1"}, message: "--calories"},
		{args: []string{"goals", "set-tolerances", "--calories-percent", "5"}, message: "--protein-grams"},
		{args: []string{"books", "create"}, message: "--name"},
		{args: []string{"books", "add-recipe", "1"}, message: "--recipe"},
		{args: []string{"books", "add-variant-group", "1", "--variant-group", "soups"}, message: "soups"},
		{args: []string{"variant-groups", "delete", "1", "--recipes", "drop", "--yes"}, message: "drop"},
		{args: []string{"meal-types", "reorder"}, message: "--ids"},
		{args: []string{"meal-types", "reorder", "--ids", "1,,2"}, message: "--ids"},
		{args: []string{"meal-types", "reorder", "--ids", "1,lunch"}, message: "lunch"},
		{args: []string{"meal-types", "delete", "1", "--reassign-to", "1", "--yes"}, message: "--reassign-to"},
		{args: []string{"groceries", "create", "--plan", "current"}, message: "--plan must be a whole number"},
		{args: []string{"groceries", "add-plan", "1"}, message: "--plan"},
		{args: []string{"groceries", "add-plan", "1", "--plan", "current"}, message: "whole number"},
		{args: []string{"groceries", "add-recipe", "1", "--recipe", "2"}, message: "--servings"},
		{args: []string{"groceries", "add-recipe", "1", "--recipe", "dal", "--servings", "2"}, message: "dal"},
		{args: []string{"groceries", "rename", "1"}, message: "--name"},
		{args: []string{"groceries", "add-items", "1"}, message: "standard input"},
		{args: []string{"groceries", "add-items", "1"}, input: `{"text":"milk","checked":true}`, message: "text"},
		{args: []string{"groceries", "preview-items", "1"}, input: `{"text":2}`, message: "text"},
		{args: []string{"groceries", "edit-item", "1"}, message: "--item"},
		{args: []string{"groceries", "edit-item", "1", "--item", "2"}, message: "nothing to change"},
		{args: []string{"groceries", "edit-item", "1", "--item", "2", "--amount", "NaN"}, message: "--amount"},
		{args: []string{"groceries", "edit-item", "1", "--item", "2", "--amount", "1", "--no-amount"}, message: "--no-amount"},
		{args: []string{"groceries", "edit-item", "1", "--item", "2", "--text", "milk", "--name", "tea"}, message: "--text"},
		{args: []string{"groceries", "check", "1"}, message: "--items"},
		{args: []string{"groceries", "check", "1", "--items", "2,milk"}, message: "milk"},
		{args: []string{"groceries", "check", "1", "--items", "2", "--request-key", "a"}, message: "--request-key"},
		{args: []string{"groceries", "move-items", "1", "--items", "2"}, message: "--after"},
		{args: []string{"groceries", "move-items", "1", "--items", "2", "--top", "--bottom"}, message: "--bottom"},
		{args: []string{"groceries", "undo-removal", "1"}, message: "--token"},
		{args: []string{"plans", "get", "current"}, message: "<id> must be a whole number"},
		{args: []string{"plans", "view", "1", "--only", "macros"}, message: "macros"},
		{args: []string{"plans", "create"}, message: "--name"},
		{args: []string{"plans", "rename", "1"}, message: "--name"},
		{args: []string{"plans", "edit", "1"}, input: `{"name":"Week"}`, message: "--revision"},
		{args: []string{"plans", "edit", "1", "--revision", "1"}, input: `{"current":true}`, message: `"current"`},
		{args: []string{"plans", "set-current", "1"}, message: `no command "set-current"`},
		{args: []string{"plans", "clear-current"}, message: `no command "clear-current"`},
		{args: []string{"plans", "add-day", "1"}, message: "standard input"},
		{args: []string{"plans", "add-day", "1"}, input: `{"meals":[]}`, message: "label"},
		{args: []string{"plans", "add-day", "1"}, input: `{"label":"Tue","id":2}`, message: `"id"`},
		{args: []string{"plans", "add-day", "1", "--top", "--after", "2"}, input: `{"label":"Tue"}`, message: "--after"},
		{args: []string{"plans", "rename-day", "1", "--day", "2"}, message: "--label"},
		{args: []string{"plans", "move-day", "1", "--day", "2"}, message: "--bottom"},
		{args: []string{"plans", "move-day", "1", "--day", "2", "--top", "--bottom"}, message: "--bottom"},
		{args: []string{"plans", "remove-day", "1", "--yes"}, message: "--day"},
		{args: []string{"plans", "add-meal", "1", "--day", "2", "--meal-type", "1", "--servings", "1"}, message: "--recipe"},
		{args: []string{"plans", "add-meal", "1", "--day", "2", "--meal-type", "1", "--servings", "1", "--recipe", "3", "--placeholder", "Out"}, message: "--placeholder"},
		{args: []string{"plans", "edit-meal", "1", "--meal", "2"}, message: "nothing to change"},
		{args: []string{"plans", "edit-meal", "1", "--meal", "2", "--recipe", "3", "--placeholder", "Out"}, message: "contradict"},
		{args: []string{"plans", "remove-meal", "1"}, message: "--meal"},
		{args: []string{"--base-url", "ziva", "recipes", "list"}, message: "ziva"},
		{args: []string{"--base-url", baseURL + "/api/", "recipes", "list"}, message: "/api"},
		{args: []string{"--version", "--query", "soup"}, message: "command"},
	} {
		t.Run(strings.Join(test.args, " ")+test.input, func(t *testing.T) {
			problem := testsupport.RunJSON(t, baseURL, test.input, test.args...).Fails(t, 2, "wrong_usage")
			if !strings.Contains(problem.Message, test.message) {
				t.Errorf("message %q does not name %q", problem.Message, test.message)
			}
			if usage, _ := problem.Details["usage"].(string); !strings.HasPrefix(usage, "ziva-cli ") {
				t.Errorf("details %v lack the usage", problem.Details)
			}
			if example, _ := problem.Details["example"].(string); (problem.Details["usage"] != "ziva-cli <noun> <verb> [arguments] [options]") != strings.Contains(example, "ziva-cli ") {
				t.Errorf("details %v, want an example of the command, if one was recognised", problem.Details)
			}
		})
	}
}

func TestATerminalAsInputIsRefusedInsteadOfWaitedFor(t *testing.T) {
	terminal, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	defer terminal.Close()
	testsupport.RunWithInput(t, noServer(t), terminal, "recipes", "create").Fails(t, 2, "wrong_usage")
}

func TestOptionsWorkInAnyOrder(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	recipe := ziva.CreateRecipe(t, "Lentil soup")
	id := fmt.Sprint(recipe.ID)
	for index, args := range [][]string{
		{"recipes", "edit", id, "--revision", "1"},
		{"recipes", "edit", "--revision", "2", id},
		{"--revision=3", "recipes", "edit", id},
		{"recipes", "--base-url", ziva.BaseURL, "edit", "--revision", "4", "--", id},
	} {
		name := fmt.Sprintf("Soup %d", index)
		saved := testsupport.RunJSON(t, ziva.BaseURL, fmt.Sprintf(`{"name":%q}`, name), args...).Object(t)
		if saved["name"] != name {
			t.Errorf("ziva-cli %q saved %v, want name %q", args, saved, name)
		}
	}
	// The option wins over the environment.
	testsupport.Run(t, "http://127.0.0.1:1", "recipes", "get", id, "--base-url", ziva.BaseURL).Object(t)
}

func TestAnUnreachableServerNamesTheAddress(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	address := server.URL
	server.Close()
	for _, args := range [][]string{{"recipes", "list"}, {"recipes", "create"}, {"version"}} {
		problem := testsupport.RunJSON(t, address, `{"name":"Soup"}`, args...).Fails(t, 1, "server_unreachable")
		if problem.Details["address"] != address || !strings.Contains(problem.Message, address) {
			t.Errorf("ziva-cli %q: %+v does not name %s", args, problem, address)
		}
		if args[0] == "version" && problem.Details["cli"] != testsupport.CLIVersion {
			t.Errorf("version without a server: details %v, want the CLI's version", problem.Details)
		}
	}
}

// A change that takes no request key could be made twice if it were sent again.
func TestALostAnswerToAChangeWithoutAKeyIsReportedAsUnknownAndNotRepeated(t *testing.T) {
	for name, answer := range map[string]http.HandlerFunc{
		"dropped connection": func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"gateway error":      func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) },
		"unreadable answer":  func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") },
	} {
		t.Run(name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					fmt.Fprint(w, `{"id":1,"revision":1,"name":"Soup","ingredients":[]}`)
					return
				}
				requests++
				answer(w, r)
			}))
			defer server.Close()
			testsupport.RunJSON(t, server.URL, `{"name":"Stew"}`, "recipes", "edit", "1", "--revision", "1").Fails(t, 1, "outcome_unknown")
			server.Close()
			if requests != 1 {
				t.Errorf("sent the save %d times, want once", requests)
			}
		})
	}
}

func TestAnAddressThatIsNotZivaIsNotMistakenForAMissingRecord(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	problem := testsupport.Run(t, server.URL, "recipes", "get", "1").Fails(t, 1, "unexpected_response")
	if problem.Details["address"] != server.URL {
		t.Errorf("details %v do not name %s", problem.Details, server.URL)
	}
}

func TestVersionShowsTheCLIAndTheServer(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	for _, spelling := range []string{"version", "--version"} {
		versions := testsupport.Run(t, ziva.BaseURL, spelling).Object(t)
		if versions["cli"] != testsupport.CLIVersion || versions["server"] != testsupport.ServerVersion {
			t.Errorf("%s = %v, want CLI %q and server %q", spelling, versions, testsupport.CLIVersion, testsupport.ServerVersion)
		}
	}
}

// Agents read every list the same way.
func TestEveryListCommandPrintsAnArray(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	options := map[string][]string{
		"intake list":        {"--from", "2026-12-04", "--to", "2026-12-05"},
		"intake list-recent": {"--meal-type", "1"},
	}
	for _, command := range cli.Commands() {
		if _, verb, _ := strings.Cut(command.Name, " "); strings.HasPrefix(verb, "list") {
			var rows []map[string]any
			testsupport.Run(t, ziva.BaseURL, append(strings.Fields(command.Name), options[command.Name]...)...).Decode(t, &rows)
			if rows == nil {
				t.Errorf("%s printed null", command.Name)
			}
		}
	}
}

// Losing the answer to a request that saves nothing leaves no doubt.
func TestALostPreviewChangedNothing(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	list := decodeObject(t, ziva.Request(t, http.MethodPost, "/grocery-lists", map[string]any{"name": "Shop", "key": "made-up"}))
	for _, args := range [][]string{
		{"recipes", "parse-ingredient", "60g oats"},
		{"recipes", "parse-ingredient-list"},
		{"groceries", "preview-items", fmt.Sprint(list["id"])},
	} {
		testsupport.RunJSON(t, ziva.LosingAnswers(t, 1), `{"text":"60g oats"}`, args...).Fails(t, 1, "server_unreachable")
	}
}

// An agent's shell may stop a command that takes too long. The change may be
// saved by then, so the command must still hand over its key.
func TestAnInterruptedChangeStillReportsItsKey(t *testing.T) {
	received, done := make(chan string, 2), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		received <- r.Header.Get("Request-Key")
		<-done
	}))
	defer server.Close()
	defer close(done)
	for _, signal := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		var key string
		problem := testsupport.RunAndSignal(t, server.URL, signal, func() { key = <-received }, "plans", "create", "--name", "Week").Fails(t, 1, "outcome_unknown")
		if key == "" || problem.Details["requestKey"] != key || !strings.Contains(problem.Message, "interrupted") {
			t.Errorf("after %s: %+v, want the key %q", signal, problem, key)
		}
	}
}

// There is no server, so a refusal shows that no request was sent.
func TestEditRefusesNullForAFieldThatItDoesNotClear(t *testing.T) {
	baseURL := noServer(t)
	for _, test := range []struct{ noun, field, empty string }{
		{"recipes", "name", ""},
		{"recipes", "servings", ""},
		{"recipes", "tags", "[]"},
		{"recipes", "description", `""`},
		{"recipes", "ingredients", "[]"},
		{"foods", "name", ""},
		{"foods", "basis", ""},
		{"foods", "macros", ""},
		{"foods", "portions", "[]"},
		{"plans", "name", ""},
		{"plans", "days", "[]"},
		{"plans", "cookOrder", "[]"},
	} {
		t.Run(test.noun+" "+test.field, func(t *testing.T) {
			// Beside a change that is fine: nothing of it is saved either.
			input := fmt.Sprintf(`{%q:null}`, test.field)
			if test.field != "name" {
				input = fmt.Sprintf(`{"name":"Soup",%q:null}`, test.field)
			}
			problem := testsupport.RunJSON(t, baseURL, input, test.noun, "edit", "1", "--revision", "1").Fails(t, 2, "wrong_usage")
			if !strings.Contains(problem.Message, "null") || !strings.Contains(problem.Message, test.field) {
				t.Errorf("message %q does not name null and %q", problem.Message, test.field)
			}
			if !strings.Contains(problem.Fix, "Leave "+test.field+" out to keep it") || !strings.Contains(problem.Fix, test.empty) {
				t.Errorf("fix %q does not say to leave %s out, or to send %s", problem.Fix, test.field, test.empty)
			}
		})
	}
}

func TestRecipesEditHelpDescribesAnEdit(t *testing.T) {
	help := testsupport.Run(t, noServer(t), "recipes", "edit", "--help").Stdout
	for _, ofCreate := range []string{"text, required", "default 1"} {
		if strings.Contains(help, ofCreate) {
			t.Errorf("the help says %q, as for a new recipe:\n%s", ofCreate, help)
		}
	}
}
