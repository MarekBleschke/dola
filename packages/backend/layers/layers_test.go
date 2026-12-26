package layers_test

import (
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/MarekBleschke/dola/packages/backend/layers"
)

const (
	root = "example.com/pantry/internal"
	huma = "github.com/danielgtaylor/huma/v2"
)

// rules are a made-up app's: its domain and use cases may use one platform package.
func rules() layers.Rules {
	return layers.Rules{Root: root, Pure: []string{"platform/diagnostics"}}
}

// source is a Go file that imports imports.
func source(imports ...string) *fstest.MapFile {
	var file strings.Builder
	fmt.Fprintln(&file, "package p")
	for _, path := range imports {
		fmt.Fprintf(&file, "import _ %q\n", path)
	}
	return &fstest.MapFile{Data: []byte(file.String())}
}

// pantry is an app that keeps the rules, with files added to it.
func pantry(files fstest.MapFS) fstest.MapFS {
	app := fstest.MapFS{
		"command/command.go":            source(root+"/shelves/api", root+"/shelves/store", root+"/platform/config"),
		"platform/config/config.go":     source("os"),
		"platform/diagnostics/d.go":     source("strings"),
		"platform/plumbing/plumbing.go": source(huma),
	}
	for _, module := range []string{"shelves", "health"} {
		app[module+"/domain/domain.go"] = source("strings", root+"/platform/diagnostics")
		app[module+"/app/app.go"] = source("context", root+"/"+module+"/domain")
		app[module+"/store/store.go"] = source("database/sql", root+"/"+module+"/app", root+"/"+module+"/domain")
		app[module+"/api/api.go"] = source(huma, root+"/"+module+"/app", root+"/"+module+"/domain", root+"/platform/config")
	}
	maps.Copy(app, files)
	return app
}

func violations(t *testing.T, r layers.Rules, app fs.FS) []string {
	t.Helper()
	found, err := r.Violations(app)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestAnAppThatKeepsTheRulesHasNoViolations(t *testing.T) {
	if found := violations(t, rules(), pantry(nil)); len(found) != 0 {
		t.Errorf("violations = %q, want none", found)
	}
}

func TestEachImport(t *testing.T) {
	for _, tt := range []struct {
		from, to string
		allowed  bool
	}{
		{"shelves/app", root + "/shelves/domain", true},
		{"shelves/store", root + "/shelves/app", true},
		{"shelves/api", root + "/platform/plumbing", true},
		{"shelves/api", huma, true},
		{"shelves/domain", root + "/platform/diagnostics", true},
		{"command", root + "/health/store", true},
		{"command", root + "/platform/plumbing", true},
		{"platform/config", root + "/platform/plumbing", true},

		{"shelves/domain", root + "/shelves/app", false},
		{"shelves/domain", root + "/shelves/store", false},
		{"shelves/domain", root + "/platform/config", false},
		{"shelves/domain", huma, false},
		{"shelves/app", root + "/shelves/store", false},
		{"shelves/app", root + "/shelves/api", false},
		{"shelves/app", root + "/platform/config", false},
		{"shelves/app", huma, false},
		{"shelves/app", root + "/health/domain", false},
		{"shelves/store", root + "/shelves/api", false},
		{"shelves/api", root + "/shelves/store", false},
		{"shelves/api", root + "/health/api", false},
		{"shelves/api", root + "/command", false},
		{"platform/config", root + "/shelves/api", false},
		{"platform/config", root + "/shelves/domain", false},
		{"platform/config", root + "/command", false},
	} {
		t.Run(tt.from+" to "+tt.to, func(t *testing.T) {
			found := violations(t, rules(), pantry(fstest.MapFS{tt.from + "/more.go": source(tt.to)}))

			if tt.allowed && len(found) != 0 {
				t.Errorf("violations = %q, want none", found)
			}
			if want := tt.from + " must not import " + strings.TrimPrefix(tt.to, root+"/"); !tt.allowed && !slices.Contains(found, want) {
				t.Errorf("violations = %q, want %q", found, want)
			}
		})
	}
}

// Each import on the way is allowed, so only following them all finds it.
func TestPureLayersReachNoThirdPartyCodeThroughPlatform(t *testing.T) {
	app := pantry(fstest.MapFS{"platform/diagnostics/more.go": source(root + "/platform/plumbing")})

	found := violations(t, rules(), app)

	if want := "shelves/domain must not reach " + huma; !slices.Contains(found, want) {
		t.Errorf("violations = %q, want %q", found, want)
	}
}

func TestTestFilesMayImportAnything(t *testing.T) {
	app := pantry(fstest.MapFS{"shelves/domain/domain_test.go": source(huma, root+"/command")})

	if found := violations(t, rules(), app); len(found) != 0 {
		t.Errorf("violations = %q, want none", found)
	}
}

// Without this, a moved or misspelled folder would leave nothing to check.
func TestAMissingLayerIsAViolation(t *testing.T) {
	for _, missing := range []string{"command/command.go", "shelves/domain/domain.go", "shelves/app/app.go", "shelves/store/store.go", "shelves/api/api.go"} {
		app := pantry(nil)
		delete(app, missing)

		want := missing[:strings.LastIndex(missing, "/")] + " is missing"
		if found := violations(t, rules(), app); !slices.Contains(found, want) {
			t.Errorf("violations = %q, want %q", found, want)
		}
	}
}

func TestAnExemptPackageMayImportAnything(t *testing.T) {
	r := rules()
	r.Exempt = map[string]string{"history": "a one-off import, removed after it has run"}
	app := pantry(fstest.MapFS{
		"history/history.go": source(huma, root+"/shelves/store", root+"/health/domain"),
		"command/history.go": source(root + "/history"),
	})

	if found := violations(t, r, app); len(found) != 0 {
		t.Errorf("violations = %q, want none", found)
	}

	app["shelves/api/history.go"] = source(root + "/history")
	if found, want := violations(t, r, app), "shelves/api must not import history"; !slices.Contains(found, want) {
		t.Errorf("violations = %q, want %q", found, want)
	}
}

func TestAnExemptionNeedsItsPackageAndAReason(t *testing.T) {
	r := rules()
	r.Exempt = map[string]string{"history": "a one-off import", "shelves/store": ""}

	found := violations(t, r, pantry(nil))

	for _, want := range []string{
		"history is exempt but doesn't exist: remove the exemption",
		"shelves/store is exempt without a reason",
	} {
		if !slices.Contains(found, want) {
			t.Errorf("violations = %q, want %q", found, want)
		}
	}
}

// failures records what Check reports.
type failures struct {
	testing.TB
	reported []string
}

func (f *failures) Helper() {}
func (f *failures) Errorf(format string, args ...any) {
	f.reported = append(f.reported, fmt.Sprintf(format, args...))
}

func TestCheckFailsTheTestOfAnAppThatBreaksTheRules(t *testing.T) {
	t.Chdir(t.TempDir())
	recorded := &failures{TB: t}

	rules().Check(recorded)

	if len(recorded.reported) != 1 || !strings.Contains(recorded.reported[0], "command is missing") {
		t.Errorf("Check reported %q, want the missing command package", recorded.reported)
	}
}
