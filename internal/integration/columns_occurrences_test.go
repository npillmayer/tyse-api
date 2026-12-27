package integration_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

func siblingColumns(a, b int) string {
	marker := func(gap int) string {
		return strings.Replace(authoredColumnsDiv, `data-gap="12"`, fmt.Sprintf(`data-gap="%d"`, gap), 1)
	}
	return authoredPrefix + marker(a) + marker(b) + "</body>"
}

type columnOccurrence struct {
	columnsFixture
	pair arrangement
	gap  float32
}

// Both occurrences have exactly the same paragraph text. Give each control
// only its own two original groups, so a substitution fails at source lookup.
func (d columnsDocument) occurrences(t *testing.T, gaps [2]float32) [2]columnOccurrence {
	t.Helper()
	if len(d.seen.hosts) != 2 {
		t.Fatalf("got %d markers, want two siblings", len(d.seen.hosts))
	}
	before := d.counts()
	story := authoredColumnsStory()
	groups := d.checkPreparation(t, slices.Concat(story.text, story.text))
	seen := make(map[layout.BoxSourceRef]bool)
	record := func(id layout.BoxSourceRef) {
		t.Helper()
		if !id.Valid() || seen[id] {
			t.Fatalf("missing or repeated source identity for box %d", id.ID())
		}
		seen[id] = true
	}

	var out [2]columnOccurrence
	for i, wantGap := range gaps {
		host, err := d.seen.preparedHost(d.run, i)
		if err != nil {
			t.Fatal(err)
		}
		info, ok := host.block.Info()
		if !ok || info.Preparation != d.run.prepared.ID() {
			t.Fatalf("host %d has a foreign preparation", i)
		}
		gap, err := columnsGap(host.src)
		if err != nil || gap != wantGap {
			t.Fatalf("host %d: gap %g, %v, want %g", i, gap, err, wantGap)
		}
		args, err := host.arguments()
		if err != nil || len(args) != 2 {
			t.Fatalf("host %d: expected two original arguments: %v", i, err)
		}
		sources := authoredSources{host: info.Root.SourceIdentity(), groups: make(map[layout.BoxSourceRef]authoredPageGroup)}
		record(sources.host)
		local := groups[2*i : 2*i+2]
		for j, arg := range args {
			child, _ := arg.Info()
			record(child.Root.SourceIdentity())
			input := checkArgumentParagraph(t, d.run, arg, story.element, local[j], story.text[j])
			id := input.Group.SourceIdentity()
			record(id)
			sources.groups[id] = authoredPageGroup{story.roles[j], input}
		}
		f := columnsFixture{columnHost{d, host, sources}, args, local}
		pair := f.declare(t, &tracedColumns{policy: TwoColumns{Gap: gap}})
		out[i] = columnOccurrence{f, pair, wantGap}
	}
	if out[0].pair.binding.Container.Capability() == out[1].pair.binding.Container.Capability() {
		t.Fatal("two columns occurrences share a capability")
	}
	d.checkCalls(t, "sibling declarations", before)
	return out
}

func (o columnOccurrence) checkRow(t *testing.T, e *compose.Execution, width float32) {
	t.Helper()
	track := (width - o.gap) / 2
	controls := o.direct(t, track)
	l, r := controls[0].bounds, controls[1].bounds
	o.measureColumns(t, e, o.pair, width, layout.IntrinsicWidths{
		MinContent: 2*max(l.MinContent, r.MinContent) + o.gap,
		MaxContent: 2*max(l.MaxContent, r.MaxContent) + o.gap,
	})
	row := o.composeColumns(t, e, o.pair, width, track)
	o.sources.checkEqualRow(t, row, width, o.gap, controls)
}

func (o columnOccurrence) checkDispatch(t *testing.T, want int) {
	t.Helper()
	trace := o.pair.binding.Callback.(*tracedColumns)
	if trace.measures != want || trace.layouts != want {
		t.Fatalf("%s: got %d measurements and %d layouts, want %d each", o.pair.host.Path, trace.measures, trace.layouts, want)
	}
}

func TestColumnsOccurrences(t *testing.T) {
	for _, secondGap := range []int{20, 12} {
		t.Run(fmt.Sprintf("gaps_12_%d", secondGap), func(t *testing.T) {
			d := prepareColumnsDocument(t, siblingColumns(12, secondGap))
			hosts := d.occurrences(t, [2]float32{12, float32(secondGap)})
			a, b := hosts[0], hosts[1]
			run := func(e *compose.Execution) {
				t.Helper()
				a.checkRow(t, e, 412)
				b.checkRow(t, e, 272)
				a.checkRow(t, e, 272)
				b.checkRow(t, e, 412)
				a.checkRow(t, e, 412)
			}
			first := d.open(t, hosts[0].pair, hosts[1].pair)
			run(first)

			// Bind value copies in reverse order. Closing the original must
			// leave both direct controls and the second execution usable.
			reversed := d.open(t, b.pair, a.pair)
			for i, pair := range []arrangement{a.pair, b.pair} {
				info, ok := pair.panel.Info()
				key := hosts[i].pair.binding.Container.Capability()
				if !ok || !key.Valid() || pair.binding.Container.Capability() != key || info.Block.Custom().Capability() != key {
					t.Fatalf("copy of host %d lost its container capability", i)
				}
			}
			if err := first.Close(); err != nil {
				t.Fatal(err)
			}
			before := d.counts()
			box, err := first.Compose(t.Context(), a.pair.binding.Container, layout.ContainerRequest{Width: 412})
			if box.Valid() || !errors.Is(err, compose.ErrClosedService) {
				t.Fatalf("closed execution returned a box or lost the closure error: %v", err)
			}
			d.checkCalls(t, "closed execution", before)
			run(reversed)
			a.checkDispatch(t, 6)
			b.checkDispatch(t, 4)
		})
	}
}

// Neither the copied container nor the panel can dispatch by name. Check
// the failing key as well as the absence of a published result.
func checkUnboundColumns(t *testing.T, e *compose.Execution, pair arrangement) {
	t.Helper()
	container := pair.binding.Container
	check := func(op string, valid bool, err error) {
		t.Helper()
		var ext *layout.ExtensionError
		if valid || !errors.Is(err, layout.ErrInvalidCapability) || !errors.As(err, &ext) || ext.Capability != container.Capability() {
			t.Fatalf("%s: %s should reject the unbound capability, got %v", pair.host.Path, op, err)
		}
	}
	q := layout.ContainerRequest{Width: 412}
	bounds, err := e.Intrinsic(t.Context(), container, q)
	check("Intrinsic", bounds != (layout.IntrinsicWidths{}), err)
	box, err := e.Compose(t.Context(), container, q)
	check("Compose", box.Valid(), err)
	selected, err := e.Layout(t.Context(), pair.panel, compose.LayoutRequest{Width: q.Width})
	check("Layout", selected.Valid(), err)
}

func TestColumnsJobIsolation(t *testing.T) {
	d := prepareColumnsDocument(t, siblingColumns(12, 20))
	before := d.counts()
	// Fail the second factory after staging the first binding. The same
	// document and borrowed service must support a fresh attempt.
	var abandoned columnTraces
	partial, failed, err := d.bindColumns(func(gap float32) compose.ContainerFormatter {
		if gap == 20 {
			return nil
		}
		return abandoned.newFormatter(gap)
	})
	if partial != nil || failed != nil || !errors.Is(err, layout.ErrInvalidCapability) ||
		len(d.seen.hosts) != 2 || !strings.Contains(err.Error(), d.seen.hosts[1].Source.Path) {
		t.Fatalf("expected the second factory to abort the batch: %v", err)
	}
	abandoned.checkIdle(t, 1)
	d.checkCalls(t, "abandoned job", before)

	hosts := d.occurrences(t, [2]float32{12, 20})
	e := d.open(t, hosts[0].pair, hosts[1].pair)
	hosts[0].checkRow(t, e, 412)

	// Reload under the same filename with the gaps exchanged. Even the
	// repaired DOM paths match, but the job owns new capabilities.
	other := prepareColumnsDocument(t, siblingColumns(20, 12))
	foreign := other.occurrences(t, [2]float32{20, 12})
	second := other.open(t, foreign[0].pair, foreign[1].pair)
	before, elsewhere := d.counts(), other.counts()
	for i, host := range hosts {
		a, b := host.pair, foreign[i].pair
		if a.host != b.host || a.binding.Container.Capability() == b.binding.Container.Capability() {
			t.Fatalf("expected the same source path and fresh capability for host %d", i)
		}
		checkUnboundColumns(t, e, b)
		checkUnboundColumns(t, second, a)
	}
	d.checkCalls(t, "foreign lookup", before)
	other.checkCalls(t, "foreign lookup", elsewhere)
	foreign[0].checkRow(t, second, 412)
	hosts[1].checkRow(t, e, 272)
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}

	// Drop the application's callbacks and declare the exact same sources
	// again. The old panels remain inspectable but cannot supply a binding.
	for i := range hosts {
		hosts[i].checkDispatch(t, 1)
		hosts[i].pair.binding.Callback = nil
	}
	before = d.counts()
	pairs, fresh, err := d.bindColumns(equalColumns)
	if err != nil || fresh == nil || len(pairs) != len(hosts) {
		t.Fatalf("redeclare both hosts: %v", err)
	}
	defer fresh.Close()
	for _, old := range hosts {
		checkColumnsPanel(t, old.host, old.pair)
		checkUnboundColumns(t, fresh, old.pair)
	}
	d.checkCalls(t, "retained panels", before)
	for i, pair := range pairs {
		row, err := fresh.Compose(t.Context(), pair.binding.Container, layout.ContainerRequest{Width: 412})
		if err != nil {
			t.Fatal(err)
		}
		o := hosts[i]
		o.sources.checkEqualRow(t, row, 412, o.gap, o.direct(t, (412-o.gap)/2))
	}
	foreign[1].checkRow(t, second, 272)
	foreign[0].checkDispatch(t, 1)
	foreign[1].checkDispatch(t, 1)
	abandoned.checkIdle(t, 1)
}
