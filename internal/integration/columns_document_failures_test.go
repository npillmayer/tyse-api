package integration_test

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func TestColumnsDocumentFitFailures(t *testing.T) {
	fault := errors.New("stopped after the first child")
	for _, tc := range []struct {
		mode string
		want error
		fits int
	}{
		{"expired", compose.ErrExpiredInvocation, 0},
		{"fresh L", compose.ErrUnadmittedContent, 0},
		{"sibling R", compose.ErrUnadmittedContent, 0},
		{"callback", fault, 1},
		{"cancellation", context.Canceled, 1},
		{"direct service", content.ErrSessionBusy, 1},
		{"missing", content.ErrIncompleteComposition, 2},
		{"repeated", content.ErrOverlappingContent, 2},
		{"stale", content.ErrIncompleteComposition, 2},
		{"blank", content.ErrIncompleteComposition, 2},
		{"ignored", compose.ErrUnadmittedContent, 2},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			checkDocumentFitFailure(t, tc.mode, tc.want, tc.fits)
		})
	}
}

func checkDocumentFitFailure(t *testing.T, failure string, want error, fits int) {
	t.Helper()
	// Equal-looking siblings make substituting the wrong handle hard to
	// detect from the geometry or the text alone.
	d := prepareColumnsDocument(t, siblingColumns(12, 12))
	hosts := d.occurrences(t, [2]float32{12, 12})
	left, right := hosts[0], hosts[1]
	p := d.documentColumns(t, equalColumns, left.host, right.host)
	pair := p.pairs[0]
	fresh, err := left.host.arguments()
	if err != nil {
		t.Fatal(err)
	}
	normal := pair.binding.Callback
	controls := left.direct(t, 200)
	q := compose.LayoutRequest{Width: 200}
	var saved, latest compose.LayoutServices
	var stale compose.Box
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var mode string
	pair.binding.Callback = compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		latest = r.Services
		switch mode {
		case "expired":
			return saved.Layout(r.Items[1], q)
		case "fresh L":
			return r.Services.Layout(fresh[0], q)
		case "sibling R":
			return r.Services.Layout(right.args[1], q)
		case "callback", "cancellation", "direct service":
			l, err := r.Services.Layout(r.Items[0], q)
			if err != nil {
				return compose.Box{}, err
			}
			switch mode {
			case "cancellation":
				cancel()
				return r.Services.Layout(r.Items[1], q)
			case "direct service":
				sel, err := d.service.Layout(r.Context, r.Items[1], q)
				if sel.Valid() {
					t.Fatal("public service reentered the reserved session")
				}
				return l, err
			}
			return l, want
		}
		row, err := normal.Compose(r)
		if err != nil {
			return compose.Box{}, err
		}
		return faultyColumnRow(r, mode, row, stale, fresh[0])
	})
	e := openDocumentColumns(t, pair, p.pairs[1])
	success := func() {
		t.Helper()
		mode = ""
		full := p.complete(t, e, 412)
		row := left.selectedColumns(t, full)
		left.sources.checkEqualRow(t, row, 412, 12, controls)
		if !errors.Is(latest.Check(), compose.ErrExpiredInvocation) {
			t.Fatal("layout service survived callback")
		}
		stale, saved = row.Children()[2].Box, latest
	}

	success()
	mode = failure
	before := d.counts()
	all, err := p.fit(ctx, e, content.FitRequest{Width: 412, Height: 118, IncludeEmpty: true})
	if all != nil {
		t.Fatal("failed fit published a candidate")
	}
	checkColumnFailure(t, pair, err, want)
	var location *content.PreparationError
	if !errors.As(err, &location) || location.Source != pair.host || !errors.Is(latest.Check(), compose.ErrExpiredInvocation) {
		t.Fatal("lost source location or retained failed invocation", err)
	}
	before.fits += fits
	d.checkCalls(t, "failed parent fit", before)
	success()
}

func faultyColumnRow(r compose.ComposeRequest, mode string, row, stale compose.Box, fresh compose.Content) (compose.Box, error) {
	children := row.Children()
	l, gap := children[0].Box, children[1].Box
	switch mode {
	case "missing":
		return l, nil
	case "repeated":
		return layout.HBox(l, gap, l)
	case "stale":
		return layout.HBox(l, gap, stale)
	case "blank":
		blank, err := layout.EmptyBox(200, authoredLineHeight*2)
		if err != nil {
			return compose.Box{}, err
		}
		return layout.HBox(l, gap, blank)
	case "ignored":
		// A structurally complete row cannot hide a service error.
		_, _ = r.Services.Intrinsic(fresh, compose.IntrinsicRequest{Width: 200})
	}
	return row, nil
}

func TestColumnsDocumentFitRetry(t *testing.T) {
	f := prepareColumns(t)
	p := f.documentColumns(t, equalColumns, f.host)
	e := openDocumentColumns(t, p.pairs...)
	q := content.FitRequest{Width: 412, Complete: true}
	// Measure the cost of this document fit, including the parent traversal.
	const budget = 512
	ctx := layout.WithWorkLimit(t.Context(), budget)
	if all, err := p.fit(ctx, e, q); err != nil || len(all) != 1 {
		t.Fatal("reference fit", err)
	}
	cost := measuredWork(t, ctx, budget)
	if cost <= 1 {
		t.Fatal("missing document charges")
	}
	if all, err := p.fit(layout.WithWorkLimit(t.Context(), cost-1), e, q); all != nil || !errors.Is(err, layout.ErrWorkLimit) {
		t.Fatal("insufficient work published a choice or lost the limit", err)
	}
	if all, err := p.fit(layout.WithWorkLimit(t.Context(), cost), e, q); err != nil || len(all) != 1 || !all[0].Complete() {
		t.Fatal("exact work retry", err)
	}

	// The rounded packing exceeds this offer by one representable step.
	q.Width = math.Nextafter32(250, 251)
	all, err := p.fit(t.Context(), e, q)
	if all != nil {
		t.Fatal("inexact packing published output")
	}
	checkColumnFailure(t, p.pairs[0], err, errColumnWidth)
	f.selectedColumns(t, p.complete(t, e, 250))
}
