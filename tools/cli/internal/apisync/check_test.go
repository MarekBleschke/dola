package apisync_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/apisync"
	"github.com/MarekBleschke/dola/tools/cli/internal/cli"
)

// madeUpAPI is a small API of made-up operations. Its schemas have what Ziva's
// have: references, lists, nested objects, nullable and read-only fields.
const madeUpAPI = `{
  "paths": {
    "/lamps": {
      "get": {"operationId": "list-lamps", "parameters": [{"name": "q", "in": "query"}]},
      "post": {"operationId": "create-lamp", "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Lamp"}}}}}
    },
    "/lamps/{id}": {
      "delete": {"operationId": "delete-lamp", "parameters": [{"name": "id", "in": "path"}]}
    }
  },
  "components": {"schemas": {
    "Lamp": {"type": "object", "properties": {
      "id": {"type": "integer", "readOnly": true},
      "name": {"type": "string"},
      "tags": {"type": ["array", "null"], "items": {"type": "string"}},
      "bulbs": {"type": "array", "items": {"$ref": "#/components/schemas/Bulb"}}
    }},
    "Bulb": {"type": "object", "properties": {"watts": {"type": "number"}, "colour": {"type": "string"}}}
  }}
}`

var (
	listLamps  = cli.Operation{ID: "list-lamps", Method: "GET", Path: "/lamps"}
	createLamp = cli.Operation{ID: "create-lamp", Method: "POST", Path: "/lamps"}
	deleteLamp = cli.Operation{ID: "delete-lamp", Method: "DELETE", Path: "/lamps/{id}"}
)

func command(name string, uses ...cli.Use) cli.Command { return cli.Command{Name: name, Uses: uses} }

// inStep is a table that covers the whole made-up API.
func inStep() []cli.Command {
	return []cli.Command{
		command("lamps list", cli.Use{Operation: listLamps, Fields: []string{"q"}}),
		command("lamps create", cli.Use{Operation: createLamp, Fields: []string{"name", "tags", "bulbs.watts", "bulbs.colour"}}),
		command("lamps delete", cli.Use{Operation: deleteLamp, Fields: []string{"id"}}),
	}
}

func check(t *testing.T, commands []cli.Command, exceptions ...apisync.Exception) []string {
	t.Helper()
	problems, err := apisync.Check([]byte(madeUpAPI), commands, exceptions)
	if err != nil {
		t.Fatal(err)
	}
	return problems
}

// wantProblem requires exactly one problem, which contains every text.
func wantProblem(t *testing.T, problems []string, texts ...string) {
	t.Helper()
	if len(problems) != 1 {
		t.Fatalf("got %d problems, want 1: %q", len(problems), problems)
	}
	for _, text := range texts {
		if !strings.Contains(problems[0], text) {
			t.Errorf("problem %q lacks %q", problems[0], text)
		}
	}
}

func TestATableThatCoversTheAPIHasNoProblems(t *testing.T) {
	if problems := check(t, inStep()); len(problems) > 0 {
		t.Errorf("problems = %q, want none", problems)
	}
}

func TestAnOperationWithoutACommandIsAProblem(t *testing.T) {
	commands := inStep()[:2]
	wantProblem(t, check(t, commands), "delete-lamp", "DELETE /lamps/{id}", "Uses", "exceptions.go")

	excepted := apisync.Exception{Operation: "delete-lamp", Reason: "lamps are kept"}
	if problems := check(t, commands, excepted); len(problems) > 0 {
		t.Errorf("with an exception: %q, want no problems", problems)
	}
}

func TestAnInputNoCommandSendsIsAProblem(t *testing.T) {
	for _, test := range []struct {
		index            int
		operation, field string
	}{
		{0, "list-lamps", "q"},
		{1, "create-lamp", "tags"},
		{1, "create-lamp", "bulbs.colour"},
		{2, "delete-lamp", "id"},
	} {
		t.Run(test.operation+" "+test.field, func(t *testing.T) {
			commands := inStep()
			use := &commands[test.index].Uses[0]
			use.Fields = slices.DeleteFunc(use.Fields, func(field string) bool { return field == test.field })
			wantProblem(t, check(t, commands), test.operation, `"`+test.field+`"`, commands[test.index].Name, "Uses", "exceptions.go")

			excepted := apisync.Exception{Operation: test.operation, Field: test.field, Reason: "not useful"}
			if problems := check(t, commands, excepted); len(problems) > 0 {
				t.Errorf("with an exception: %q, want no problems", problems)
			}
		})
	}
}

func TestCommandsCoverAnOperationTogether(t *testing.T) {
	commands := append(inStep()[1:],
		command("lamps list", cli.Use{Operation: listLamps}),
		command("lamps find", cli.Use{Operation: listLamps, Fields: []string{"q"}}))
	if problems := check(t, commands); len(problems) > 0 {
		t.Errorf("problems = %q, want none", problems)
	}
}

func TestACommandThatNamesWhatTheAPILacksIsAProblem(t *testing.T) {
	for name, test := range map[string]struct {
		use   cli.Use
		texts []string
	}{
		"operation":     {cli.Use{Operation: cli.Operation{ID: "dim-lamp", Method: "POST", Path: "/lamps"}}, []string{"dim-lamp"}},
		"method":        {cli.Use{Operation: cli.Operation{ID: "list-lamps", Method: "POST", Path: "/lamps"}}, []string{"list-lamps", "POST /lamps", "GET /lamps"}},
		"path":          {cli.Use{Operation: cli.Operation{ID: "list-lamps", Method: "GET", Path: "/lights"}}, []string{"list-lamps", "GET /lights", "GET /lamps"}},
		"field":         {cli.Use{Operation: createLamp, Fields: []string{"height"}}, []string{"create-lamp", `"height"`}},
		"not innermost": {cli.Use{Operation: createLamp, Fields: []string{"bulbs"}}, []string{"create-lamp", `"bulbs"`, "innermost"}},
		"read-only":     {cli.Use{Operation: createLamp, Fields: []string{"id"}}, []string{"create-lamp", `"id"`}},
	} {
		t.Run(name, func(t *testing.T) {
			problems := check(t, append(inStep(), command("lamps extra", test.use)))
			wantProblem(t, problems, append(test.texts, "lamps extra")...)
		})
	}
}

func TestAnOutdatedExceptionIsAProblem(t *testing.T) {
	for name, test := range map[string]struct {
		exception apisync.Exception
		text      string
	}{
		"operation gone":      {apisync.Exception{Operation: "dim-lamp", Reason: "too bright"}, "no longer"},
		"field gone":          {apisync.Exception{Operation: "create-lamp", Field: "height", Reason: "too tall"}, "no longer"},
		"operation supported": {apisync.Exception{Operation: "delete-lamp", Reason: "lamps are kept"}, "lamps delete"},
		"field supported":     {apisync.Exception{Operation: "create-lamp", Field: "tags", Reason: "unused"}, "lamps create"},
	} {
		t.Run(name, func(t *testing.T) {
			wantProblem(t, check(t, inStep(), test.exception), test.exception.Operation, test.exception.Field, test.text, "Remove")
		})
	}
}

func TestAnExceptionNeedsAReasonAndIsListedOnce(t *testing.T) {
	commands := inStep()[:2]
	wantProblem(t, check(t, commands, apisync.Exception{Operation: "delete-lamp", Reason: " "}), "delete-lamp", "reason")
	excepted := apisync.Exception{Operation: "delete-lamp", Reason: "lamps are kept"}
	wantProblem(t, check(t, commands, excepted, excepted), "delete-lamp", "twice")
}

// A field can be left out for good before its operation has a command.
func TestAFieldExceptionDoesNotCoverItsOperation(t *testing.T) {
	commands := inStep()[:2]
	field := apisync.Exception{Operation: "delete-lamp", Field: "id", Reason: "not useful"}
	wantProblem(t, check(t, commands, field), "delete-lamp", "DELETE /lamps/{id}")
	if problems := check(t, commands, field, apisync.Exception{Operation: "delete-lamp", Reason: "later"}); len(problems) > 0 {
		t.Errorf("problems = %q, want none", problems)
	}
}

// The check must not pass over an input that it can't read.
func TestADocumentTheCheckCannotReadIsAnError(t *testing.T) {
	for name, document := range map[string]string{
		"not JSON":      `{`,
		"no operations": `{"paths": {}}`,
		"choice of schemas": strings.Replace(madeUpAPI, `"name": {"type": "string"}`,
			`"name": {"oneOf": [{"type": "string"}, {"type": "object", "properties": {"en": {"type": "string"}}}]}`, 1),
		"free keys": strings.Replace(madeUpAPI, `"name": {"type": "string"}`,
			`"name": {"type": "object", "additionalProperties": {"type": "string"}}`, 1),
		"schema inside itself": strings.Replace(madeUpAPI, `"watts": {"type": "number"}`,
			`"watts": {"$ref": "#/components/schemas/Lamp"}`, 1),
		"missing schema":      strings.Replace(madeUpAPI, "schemas/Bulb", "schemas/Tube", 1),
		"shared parameters":   strings.Replace(madeUpAPI, `"/lamps/{id}": {`, `"/lamps/{id}": {"parameters": [{"name": "id", "in": "path"}],`, 1),
		"body without fields": strings.Replace(madeUpAPI, `{"$ref": "#/components/schemas/Lamp"}`, `{"type": "string"}`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if problems, err := apisync.Check([]byte(document), inStep(), nil); err == nil {
				t.Errorf("no error, problems %q", problems)
			}
		})
	}
}
