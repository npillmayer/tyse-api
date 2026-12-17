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

func prepareWarning(t *testing.T, warning compose.Container, backend *cellBackend) (*content.PreparedSnapshot, *content.PreparationSession) {
	t.Helper()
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
	p, s, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return p, s
}

func TestDocumentExecutionServices(t *testing.T) {
	service, backend, items := hookInputs(t, "Backup")
	warning, err := compose.NewContainer("backup", items...)
	if err != nil {
		t.Fatal(err)
	}
	p, s := prepareWarning(t, warning, backend)
	document, err := compose.NewLayoutService(p, s, backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { document.Close() })
	root := p.Document().Residual().Root
	whole, err := compose.NewContent(p, root)
	if err != nil {
		t.Fatal(err)
	}
	fitter, err := content.NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	bind := func(services ...*compose.LayoutService) *compose.Execution {
		t.Helper()
		callback := hookFormatter{
			compose: func(r compose.ComposeRequest) (compose.Box, error) {
				called = true
				return r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: r.ContentWidth})
			},
			measure: func(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
				called = true
				return r.Services.Intrinsic(r.Items[0], compose.IntrinsicRequest{Width: r.Width})
			},
		}
		e, err := compose.NewExecution(compose.ExecutionConfig{
			Services:   services,
			Formatters: []compose.FormatterBinding{{Container: warning, Callback: callback}},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { e.Close() })
		return e
	}
	// Even an unused document service checks the session held by the fitter.
	both := bind(service, document)
	measure := content.IntrinsicRequest{Width: 180, Containers: both}
	if got, err := fitter.MeasureIntrinsic(t.Context(), p, s, measure, backend); got != (layout.IntrinsicWidths{}) || !errors.Is(err, content.ErrSessionBusy) || called {
		t.Fatal(got, err, called)
	}
	req := content.FitRequest{Width: 180, Complete: true, Containers: both}
	if got, err := content.Fit(t.Context(), p, s, fitter, req, backend); got != nil || !errors.Is(err, content.ErrSessionBusy) || called {
		t.Fatal(got, err, called)
	}
	// A native scope containing a responsive host requires the document fitter.
	if got, err := both.Layout(t.Context(), whole, compose.LayoutRequest{Width: 180}); got.Valid() || !errors.Is(err, layout.ErrUnsupportedCapability) || called {
		t.Fatal(got, err, called)
	}
	fill := compose.FillRequest{Width: 180, Height: 100, Policy: compose.MostProgress}
	if got, err := both.Fill(t.Context(), whole, fill); got.Valid() || !errors.Is(err, layout.ErrUnsupportedCapability) || called {
		t.Fatal(got, err, called)
	}
	textOnly := bind(service)
	measure.Containers = textOnly
	if got, err := fitter.MeasureIntrinsic(t.Context(), p, s, measure, backend); err != nil || got.MinContent == 0 || !called {
		t.Fatal(got, err, called)
	}
	called = false
	req.Containers = textOnly
	if got, err := content.Fit(t.Context(), p, s, fitter, req, backend); err != nil || len(got) != 1 || !got[0].Complete() || !called {
		t.Fatal(got, err, called)
	}
}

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
	p, s := prepareWarning(t, warning, backend)
	plan, err := pagelayout.Plan(p.Document())
	if err != nil {
		t.Fatal(err)
	}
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
