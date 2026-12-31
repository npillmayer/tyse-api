package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Use an unrelated main module. Even a checkout under tyse-api/internal
// would give the client access that a Go author outside this tree lacks.
func TestIndependentClient(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/book")); err != nil {
		t.Fatal(err)
	}
	for dst, src := range map[string]string{
		"go.sum":      "go.sum",
		"regular.ttf": "../opentype/testdata/fonts/GentiumPlus-R.ttf",
	} {
		data, err := os.ReadFile(filepath.Join(root, src))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, dst), data, 0600); err != nil {
			t.Fatal(err)
		}
	}

	const client = "example.org/book"
	api := writeClientModule(t, root, dir, client)

	// Let Go fill in the client's own requirements using the local cache.
	// Inspect the whole graph for TySE, and only direct imports for internal
	// packages (dependencies may legitimately use their own internals).
	deps := clientGo(t, dir, "list", "-mod=mod", "-deps", "-test", ".")
	const tyse = "github.com/npillmayer/tyse"
	for path := range strings.FieldsSeq(string(deps)) {
		if path == tyse || strings.HasPrefix(path, tyse+"/") {
			t.Fatalf("client depends on the TySE application through %s", path)
		}
	}
	var pkg struct {
		ImportPath                         string
		Imports, TestImports, XTestImports []string
	}
	out := clientGo(t, dir, "list", "-mod=readonly", "-json=ImportPath,Imports,TestImports,XTestImports", ".")
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatal(err)
	}
	if pkg.ImportPath != client {
		t.Fatalf("expected independent module %s, got %s", client, pkg.ImportPath)
	}
	for _, name := range []string{"compose", "extensions", "signature"} {
		if !slices.Contains(pkg.Imports, api+"/"+name) {
			t.Errorf("expected %s itself to import %s/%s, got %v", client, api, name, pkg.Imports)
		}
	}
	for _, path := range slices.Concat(pkg.Imports, pkg.TestImports, pkg.XTestImports) {
		if strings.Contains("/"+path+"/", "/internal/") {
			t.Fatalf("client imports private package %s", path)
		}
	}
	// A successful build with no tests would prove only that the imports work.
	events := clientGo(t, dir, "test", "-mod=readonly", "-count=1", "-json", ".")
	var passed []string
	var log strings.Builder
	dec := json.NewDecoder(bytes.NewReader(events))
	for dec.More() {
		var event struct{ Action, Test, Output string }
		if err := dec.Decode(&event); err != nil {
			t.Fatal(err)
		}
		log.WriteString(event.Output)
		if event.Action == "pass" {
			passed = append(passed, event.Test)
		}
	}
	t.Log(log.String())
	for _, name := range []string{
		"TestInset", "TestInset/12px", "TestInset/4px", "TestChapterOpening",
		"TestServiceInset", "TestServiceInset/12px", "TestServiceInset/4px", "TestServiceChapterOpening",
		"TestRepeatedInset", "TestInsetRetry", "TestMalformedInset", "TestSectionMarkup", "TestBadInsetChild",
	} {
		if !slices.Contains(passed, name) {
			t.Errorf("missing successful client test %s", name)
		}
	}
}

func writeClientModule(t *testing.T, root, dir, client string) string {
	t.Helper()
	// Go ignores a dependency's replace directives. Resolve the local
	// engine checkouts relative to the API module before changing directory.
	var api struct {
		Go      string
		Module  struct{ Path string }
		Replace []struct {
			Old, New struct{ Path, Version string }
		}
	}
	if err := json.Unmarshal(clientGo(t, root, "mod", "edit", "-json"), &api); err != nil {
		t.Fatal(err)
	}
	var mod strings.Builder
	fmt.Fprintf(&mod, "module %s\n\ngo %s\n\nrequire %s v0.0.0\n", client, api.Go, api.Module.Path)
	fmt.Fprintf(&mod, "replace %s => %q\n", api.Module.Path, filepath.ToSlash(root))
	for _, r := range api.Replace {
		if r.New.Version == "" {
			path := r.New.Path
			if !filepath.IsAbs(path) {
				path = filepath.Join(root, path)
			}
			old := r.Old.Path
			if r.Old.Version != "" {
				old += " " + r.Old.Version
			}
			fmt.Fprintf(&mod, "replace %s => %q\n", old, filepath.ToSlash(path))
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod.String()), 0600); err != nil {
		t.Fatal(err)
	}
	return api.Module.Path
}

func clientGo(t *testing.T, where string, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = where
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			out = append(out, exit.Stderr...)
		}
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}
