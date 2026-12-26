// Package internal_test checks the layers of Mera's packages.
package internal_test

import (
	"testing"

	"github.com/MarekBleschke/dola/packages/backend/layers"
)

func TestDependenciesPointInward(t *testing.T) {
	layers.Rules{
		Root: "github.com/MarekBleschke/dola/apps/mera/internal",
	}.Check(t)
}
