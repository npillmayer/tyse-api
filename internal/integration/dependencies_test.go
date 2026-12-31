package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// Inspect production imports separately. The integration tests themselves
// deliberately connect the API and CSS packages to preparation and painting.
func TestProductionDependencies(t *testing.T) {
	const root = "github.com/npillmayer/"
	// Only extensions may depend on other public API packages. Signature
	// must be usable with the standard library alone.
	allowed := map[string][]string{
		"tyse-api/signature": {},
		"tyse-api/extensions": {
			root + "tyse-api/signature", root + "tyse-api/compose",
			root + "pagelayout/content", root + "css-box-layout/layout",
		},
	}
	for _, pkg := range []string{
		"tyse-api/signature", "tyse-api/extensions", "tyse-api/compose", "tyse-api/flow",
		"css-box-layout/layout", "css-box-layout/registers", "css-box-layout/text",
	} {
		t.Run(pkg, func(t *testing.T) {
			name := root + pkg
			direct, deps := productionImports(t, name)
			imports, limited := allowed[pkg]
			for _, path := range deps {
				if slices.Contains(imports, path) {
					continue
				}
				if limited && slices.Contains(direct, path) {
					t.Errorf("%s directly imports %s outside its public contracts", name, path)
					continue
				}
				if path == root+"pagelayout" || strings.HasPrefix(pkg, "css-box-layout/") && strings.HasPrefix(path, root+"pagelayout/") {
					t.Errorf("%s imports %s", name, path)
				}
				for _, prefix := range []string{
					root + "tyse-api", root + "tyse", root + "tyse-starlark", "go.starlark.net",
					root + "pagelayout/template", root + "pagelayout/paint", root + "pagelayout/preparation",
					root + "typography", root + "khipu", root + "opentype", root + "fontfind",
					root + "docrender", "github.com/carlos7ags/folio",
				} {
					if path == prefix || strings.HasPrefix(path, prefix+"/") {
						t.Errorf("%s imports %s", name, path)
					}
				}
			}
		})
	}
}

// Use Go's standard-library flag so only external packages need to be listed.
func productionImports(t *testing.T, name string) (direct, deps []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "go", "list", "-mod=readonly", "-deps", "-json=ImportPath,Standard,Imports", name).CombinedOutput()
	if err != nil {
		t.Fatalf("inspect imports: %v\n%s", err, out)
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var p struct {
			ImportPath string
			Standard   bool
			Imports    []string
		}
		if err := dec.Decode(&p); err != nil {
			t.Fatal(err)
		}
		if p.ImportPath == name {
			direct = p.Imports
		} else if !p.Standard {
			deps = append(deps, p.ImportPath)
		}
	}

	return direct, deps
}
