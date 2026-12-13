package integration_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Inspect production imports separately. The integration tests themselves
// deliberately connect both packages to concrete preparation and painting.
func TestProductionDependencies(t *testing.T) {
	const root = "github.com/npillmayer/"
	for _, pkg := range []string{"compose", "flow"} {
		t.Run(pkg, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			name := root + "tyse-api/" + pkg
			out, err := exec.CommandContext(ctx, "go", "list", "-mod=readonly", "-deps", name).CombinedOutput()
			if err != nil {
				t.Fatalf("inspect imports: %v\n%s", err, out)
			}
			for _, path := range strings.Fields(string(out)) {
				if path == name {
					continue
				}
				if path == root+"pagelayout" {
					t.Errorf("%s imports the document paginator", name)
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
