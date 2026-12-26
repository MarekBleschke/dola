// Package layers checks that an app's packages keep the layer rules: dependencies
// point inward only.
//
//	domain <- app (use cases) <- store, api (adapters) <- command
//
// platform is the app's plumbing and knows no module. Modules know nothing of each
// other; only the command layer sees them all. An app calls it from a test of its
// own. See the README.md of packages/backend.
package layers

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Rules are what differs between the apps. Packages are named relative to Root,
// such as platform/config.
type Rules struct {
	// Root is the import path of the app's internal folder.
	Root string
	// Pure lists the only platform packages the domain and the use cases may
	// import. They may reach no third-party code through them either.
	Pure []string
	// Exempt gives the packages whose own imports aren't checked, each with the
	// reason. The rules still hold for the packages that import them.
	Exempt map[string]string
}

// Check fails the test once for each way the app breaks the rules. Call it from a
// test in the app's internal folder.
func (r Rules) Check(t testing.TB) {
	t.Helper()
	found, err := r.Violations(os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range found {
		t.Errorf("%s", violation)
	}
}

// Violations describes each way the packages under internal, the app's internal
// folder, break the rules. Test files may import anything.
func (r Rules) Violations(internal fs.FS) ([]string, error) {
	imports, err := r.packageImports(internal)
	if err != nil {
		return nil, err
	}
	found := r.badExemptions(imports)
	found = append(found, r.missingLayers(imports)...)
	for _, pkg := range slices.Sorted(maps.Keys(imports)) {
		if r.exempt(pkg) {
			continue
		}
		for _, to := range imports[pkg] {
			if !r.mayImport(pkg, to) {
				found = append(found, fmt.Sprintf("%s must not import %s", pkg, to.path))
			}
		}
		// mayImport judges one import at a time, so a Pure package that picks up a
		// third-party dependency would pass it. This walks the whole way down.
		if _, layer := classify(pkg); layer.pure() {
			if reached, ok := thirdPartyReachedFrom(pkg, imports); ok {
				found = append(found, fmt.Sprintf("%s must not reach %s", pkg, reached))
			}
		}
	}
	return found, nil
}

// imported is a package that a file imports.
type imported struct {
	// path is relative to Rules.Root for a package of the app's own.
	path string
	own  bool
}

// thirdParty reports whether the package is neither the app's own nor in the
// standard library, whose paths don't start with a domain name.
func (i imported) thirdParty() bool {
	first, _, _ := strings.Cut(i.path, "/")
	return !i.own && strings.Contains(first, ".")
}

// packageImports gives each package under internal what its files import.
func (r Rules) packageImports(internal fs.FS) (map[string][]imported, error) {
	imports := map[string][]imported{}
	err := fs.WalkDir(internal, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || path.Ext(file) != ".go" || strings.HasSuffix(file, "_test.go") {
			return err
		}
		source, err := fs.ReadFile(internal, file)
		if err != nil {
			return err
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, source, parser.ImportsOnly)
		if err != nil {
			return err
		}
		pkg := path.Dir(file)
		found := imports[pkg]
		for _, spec := range parsed.Imports {
			to, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			relative, own := strings.CutPrefix(to, r.Root+"/")
			found = append(found, imported{relative, own})
		}
		imports[pkg] = found
		return nil
	})
	return imports, err
}

// thirdPartyReachedFrom returns the first third-party package pkg depends on,
// directly or through the app's own packages.
func thirdPartyReachedFrom(pkg string, imports map[string][]imported) (string, bool) {
	seen := map[string]bool{pkg: true}
	for queue := []string{pkg}; len(queue) > 0; queue = queue[1:] {
		for _, to := range imports[queue[0]] {
			if to.thirdParty() {
				return to.path, true
			}
			if to.own && !seen[to.path] {
				seen[to.path] = true
				queue = append(queue, to.path)
			}
		}
	}
	return "", false
}

func (r Rules) exempt(pkg string) bool {
	_, ok := r.Exempt[pkg]
	return ok
}

func (r Rules) badExemptions(imports map[string][]imported) (found []string) {
	for _, pkg := range slices.Sorted(maps.Keys(r.Exempt)) {
		if _, ok := imports[pkg]; !ok {
			found = append(found, pkg+" is exempt but doesn't exist: remove the exemption")
		}
		if r.Exempt[pkg] == "" {
			found = append(found, pkg+" is exempt without a reason")
		}
	}
	return found
}

// missingLayers finds the packages that every app and every module must have, so
// that a renamed folder can't slip out of the rules.
func (r Rules) missingLayers(imports map[string][]imported) (found []string) {
	required := map[string]bool{"command": true}
	for pkg := range imports {
		if module, _ := classify(pkg); module != "" && !r.exempt(pkg) {
			for _, layer := range []string{"domain", "app", "store", "api"} {
				required[module+"/"+layer] = true
			}
		}
	}
	for _, pkg := range slices.Sorted(maps.Keys(required)) {
		if _, ok := imports[pkg]; !ok {
			found = append(found, pkg+" is missing")
		}
	}
	return found
}

// layer orders the layers of a module from the inside out.
type layer int

const (
	domain layer = iota
	useCases
	adapter
	command
	platform
)

// pure reports whether the layer does no I/O and imports no third-party code.
func (l layer) pure() bool { return l == domain || l == useCases }

// classify splits a package into its module and layer.
func classify(pkg string) (module string, in layer) {
	if pkg == "command" {
		return "", command
	}
	first, rest, _ := strings.Cut(pkg, "/")
	if first == "platform" {
		return "", platform
	}
	switch rest {
	case "domain":
		return first, domain
	case "app":
		return first, useCases
	default:
		return first, adapter
	}
}

// mayImport reports whether package from may import to.
func (r Rules) mayImport(from string, to imported) bool {
	fromModule, fromLayer := classify(from)
	if !to.own {
		return !to.thirdParty() || !fromLayer.pure()
	}
	toModule, toLayer := classify(to.path)
	switch {
	case fromLayer == command:
		return true
	case fromLayer == platform:
		return toLayer == platform
	case toLayer == command:
		return false
	case toLayer == platform:
		return !fromLayer.pure() || slices.Contains(r.Pure, to.path)
	case fromModule != toModule:
		return false
	default:
		return toLayer < fromLayer
	}
}
