package integration_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Inspect production imports separately. The integration tests themselves
// deliberately connect the API and CSS packages to preparation and painting.
func TestProductionDependencies(t *testing.T) {
	const root = "github.com/npillmayer/"
	for _, pkg := range []string{"tyse-api/compose", "tyse-api/flow", "css-box-layout/layout", "css-box-layout/registers", "css-box-layout/text"} {
		t.Run(pkg, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			name := root + pkg
			out, err := exec.CommandContext(ctx, "go", "list", "-mod=readonly", "-deps", name).CombinedOutput()
			if err != nil {
				t.Fatalf("inspect imports: %v\n%s", err, out)
			}
			for _, path := range strings.Fields(string(out)) {
				if path == name {
					continue
				}
				if path == root+"pagelayout" || strings.HasPrefix(pkg, "css-box-layout/") && strings.HasPrefix(path, root+"pagelayout/") {
					t.Errorf("%s imports %s", name, path)
				}
				for _, prefix := range []string{
					root + "tyse-api", root + "tyse",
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
