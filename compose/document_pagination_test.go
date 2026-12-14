package compose_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

func TestDocumentPaginationBindings(t *testing.T) {
	service, backend, items := hookInputs(t, "Heading", "Body")
	warning, err := compose.NewContainer("backup", items...)
	if err != nil {
		t.Fatal(err)
	}
	other, err := compose.NewContainer("backup", items...)
	if err != nil {
		t.Fatal(err)
	}
	declaration, err := warning.DocumentBlock()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := content.Load(strings.NewReader("<body><div></div></body>"), content.LoadOptions{ResolveContainer: func(src content.SourceInfo) (content.ContainerDeclaration, bool, error) {
		return declaration, src.Name == "div", nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	p, s, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	catalog, err := template.Load(strings.NewReader(`<body><template id="test" data-type="page"><div style="width:300px;height:300px"><div style="position:fixed;flow-from:main;left:0;top:0;width:180px;height:100px"></div></div></template>`), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		binding compose.Container
		limit   uint64
		want    error
	}{
		{"wrong", other, 0, layout.ErrInvalidCapability},
		{"limited", warning, 1, layout.ErrWorkLimit},
		{"closed after success", warning, 0, compose.ErrClosedService},
	} {
		t.Run(tc.name, func(t *testing.T) {
			execution, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{service}, Formatters: []compose.FormatterBinding{{Container: tc.binding, Callback: compose.FormatterFunc(twoColumns)}}, MaxWork: tc.limit})
			if err != nil {
				t.Fatal(err)
			}
			defer execution.Close()
			run, err := pagelayout.NewPagination(pagelayout.PaginationConfig{Plan: plan, Catalog: catalog, Prepared: p, Session: s, Fitter: backend, Containers: execution})
			if err != nil {
				t.Fatal(err)
			}
			input := run.InitialState()
			if tc.want == compose.ErrClosedService {
				a, err := run.PageAttempt(t.Context(), input, "test")
				if err != nil || a.Candidate() == nil {
					t.Fatal(a, err)
				}
				if err := execution.Close(); err != nil {
					t.Fatal(err)
				}
			}
			a, err := run.PageAttempt(t.Context(), input, "test")
			var detail *layout.ExtensionError
			if a.Outcome() != 0 || a.Candidate() != nil || !errors.Is(err, tc.want) || !errors.As(err, &detail) || detail.Capability != warning.Capability() {
				t.Fatal(a, err)
			}
			if tc.limit != 0 && !errors.Is(err, pagelayout.ErrLimit) {
				t.Fatal(err)
			}
		})
	}
}
