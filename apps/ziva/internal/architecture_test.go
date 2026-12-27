// Package internal_test checks the layers of ziva's packages.
package internal_test

import (
	"testing"

	"github.com/MarekBleschke/dola/packages/backend/layers"
)

func TestDependenciesPointInward(t *testing.T) {
	layers.Rules{
		Root: "github.com/MarekBleschke/dola/apps/ziva/internal",
		Pure: []string{"platform/diagnostics", "platform/requestkeys"},
	}.Check(t)
}
