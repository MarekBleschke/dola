package apisync_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/apisync"
	"github.com/MarekBleschke/dola/tools/cli/internal/cli"
)

// TestTheCLIIsInStepWithZivasAPI is the sync check itself. When it fails, an
// operation or an input of Ziva's API needs a decision: support it, or leave it
// out with a reason.
func TestTheCLIIsInStepWithZivasAPI(t *testing.T) {
	document, err := os.ReadFile(filepath.FromSlash("../../../../apps/ziva/web/src/api/openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	problems, err := apisync.Check(document, cli.Commands(), apisync.Exceptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}
