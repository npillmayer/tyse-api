package integration_test

import (
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/tyse-api/compose"
)

// Two otherwise identical entries have different gaps. At 330 px only
// the first description fits beside its label. Retry both at 360 px.
func TestLabelledDocumentExample(t *testing.T) {
	entry := labelledMaterial{"Requires", 700, labelledWord}.html()
	second := strings.Replace(entry, `data-gap="12"`, `data-gap="20"`, 1)
	doc, seen, err := observeAuthored("labelled.html", authoredPrefix+entry+second+"</body>")
	if err != nil {
		t.Fatal(err)
	}
	job := newShowcaseClient(t, doc).open(t, seen)
	if len(job.bindings.Interiors) != 2 {
		t.Fatal("expected a document interior for each entry")
	}

	// A caller can use the same bindings directly on the document fitter.
	fitter, err := content.NewFitterWithInteriors(job.prepared, job.session, doc.Residual().Root, job.bindings.Interiors...)
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []float32{330, 360, 330} {
		q := content.FitRequest{Width: width, Complete: true, Containers: job.bindings.Containers()}
		all, err := content.Fit(t.Context(), job.prepared, job.session, fitter, q, prep.FittingAdapter())
		if err != nil {
			t.Fatal(job.bindings.TrialError(err))
		}
		if len(all) != 1 || !all[0].Complete() {
			t.Fatalf("expected one complete layout at %g px", width)
		}
		entries := all[0].Fragment().SelectedRoot().Children()
		if len(entries) != 2 {
			t.Fatalf("expected two entries, got %d", len(entries))
		}
		for i, gap := range []float32{12, 20} {
			info, _ := entries[i].Box().Info()
			parts := entries[i].Interior().Children()
			if info.Source != seen.hosts[i].Source || len(parts) != 3 {
				t.Fatalf("entry %d lost its host or arrangement", i)
			}
			x, y := float32(76.640625+gap), float32(0)
			if i == 1 && width == 330 {
				x, y = 0, authoredLineHeight+gap
			}
			if parts[2].X != x || parts[2].Y != y {
				t.Fatalf("entry %d at %g px: description at (%g,%g), want (%g,%g)", i, width, parts[2].X, parts[2].Y, x, y)
			}
			t.Logf("%g px, gap %g, description at (%g,%g)", width, gap, x, y)
		}
	}
	job.close(t)
}

// TestLabelledExample runs the compose guide's example. Run with -v to
// compare the measured inputs and the actual placements in CSS pixels.
func TestLabelledExample(t *testing.T) {
	const (
		requires = iota
		system
		regular
	)
	material := [...]labelledMaterial{
		requires: {"Requires", 700, labelledDescription},
		system:   {"Operating system", 700, labelledDescription},
		regular:  {"Requires", 400, labelledDescription},
	}
	html := authoredPrefix
	for _, m := range material {
		html += m.html()
	}
	d := prepareObservedDocument(t, "labelled.html", html+"</body>")

	// Declare a distinct container for each marker. Keep its original
	// arguments so we can display their measurements independently.
	var pairs [len(material)]arrangement
	var args [len(material)][]compose.Content
	for i := range material {
		host, err := d.seen.preparedHost(d.run, i)
		if err != nil {
			t.Fatal(err)
		}
		pairs[i], args[i], err = declareLabelled(host)
		if err != nil {
			t.Fatal(err)
		}
	}
	e := d.open(t, pairs[:]...)
	ctx := t.Context()
	measure := func(item compose.Content, width float32) layout.IntrinsicWidths {
		t.Helper()
		bounds, err := d.service.Intrinsic(ctx, item, compose.IntrinsicRequest{Width: width})
		if err != nil {
			t.Fatal(err)
		}
		return bounds
	}
	show := func(i int, width float32, wantMode string, wantHeight float32) {
		t.Helper()
		label, body := measure(args[i][0], width), measure(args[i][1], width)

		// Each callback measures for itself. Intrinsic reports the block's
		// requirements at this width. Compose makes the placements.
		container := pairs[i].binding.Container
		q := layout.ContainerRequest{Width: width}
		bounds, err := e.Intrinsic(ctx, container, q)
		if err != nil {
			t.Fatal(err)
		}
		box, err := e.Compose(ctx, container, q)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%q weight %d at %g px  label max=%g  description min=%g  block intrinsic=%g–%g",
			material[i].label, material[i].weight, width, float64(label.MaxContent), float64(body.MinContent),
			float64(bounds.MinContent), float64(bounds.MaxContent))
		showLabelledBox(t, box, width, wantMode, wantHeight)
	}

	// Change the words at 360 px, then just the label's weight at 220 px.
	show(requires, 360, "row", 87.890625)
	show(system, 360, "stack", 99.890625)
	show(regular, 220, "row", 175.78125)
	show(requires, 220, "stack", 158.484375)

	// A finite frame takes a deferred block. The wide row needs slightly
	// more than 58 px. Both calls to Execution.Fill use the same execution.
	show(system, 540, "row", 58.59375)
	panel, err := compose.NewContainerContent(pairs[system].binding.Container, compose.BlockOptions{})
	if err != nil {
		t.Fatal(err)
	}
	miss := fillColumnPanel(t, e, panel, 540, 58, false)
	retry := fillColumnPanel(t, e, miss.Rest(), 360, 100, true)
	info, _ := panel.Info()
	t.Log("540 × 58 px deferred the whole block, retry at 360 × 100 px")
	showLabelledBox(t, columnInterior(t, retry.Box(), info.Block.SourceIdentity()), 360, "stack", 99.890625)
}

// Read the two allocations and the arrangement from the finished box.
// The placement between the two children is the gap.
func showLabelledBox(t *testing.T, box compose.Box, width float32, wantMode string, wantHeight float32) {
	t.Helper()
	info, ok := box.Info()
	parts := box.Children()
	if !ok || info.Width != width || info.Height != wantHeight || len(parts) != 3 {
		t.Fatalf("expected a %g × %g block with label, gap and description, got %+v", width, wantHeight, info)
	}
	first, last := parts[0], parts[2]
	label, _ := first.Box.Info()
	body, _ := last.Box.Info()
	var mode string
	switch {
	case last.Y == 0 && last.X == label.Width+12 && last.X+body.Width == width:
		mode = "row"
	case last.X == 0 && last.Y == label.Height+12 && label.Width == width && body.Width == width:
		mode = "stack"
	}
	if mode != wantMode || first.X != 0 || first.Y != 0 {
		t.Fatalf("expected a %s with a 12 px gap at %g px, got %+v", wantMode, width, parts)
	}
	t.Logf("%s  label %g × %g at (%g,%g)  description %g × %g at (%g,%g)  height=%g px",
		mode, float64(label.Width), float64(label.Height), first.X, first.Y,
		float64(body.Width), float64(body.Height), float64(last.X), float64(last.Y), float64(info.Height))
}
