package integration_test

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// Only caller-managed trials need a separate panel. In document flow the
// original HTML block already supplies the wrapper.
type arrangement struct {
	host    content.SourceRef
	panel   compose.Content
	binding compose.FormatterBinding
}

func arrange(host content.SourceRef, name string, formatter compose.ContainerFormatter, children ...compose.Content) (arrangement, error) {
	if formatter == nil {
		return arrangement{}, fmt.Errorf("%s: missing formatter: %w", host.Path, layout.ErrInvalidCapability)
	}
	container, err := compose.NewContainer(name, children...)
	if err != nil {
		return arrangement{}, fmt.Errorf("%s: %w", host.Path, err)
	}
	return arrangement{
		host:    host,
		binding: compose.FormatterBinding{Container: container, Callback: formatter},
	}, nil
}

// Give a standalone declaration a CSS wrapper for Execution.Fill.
func (a *arrangement) makePanel() error {
	panel, err := compose.NewContainerContent(a.binding.Container, compose.BlockOptions{})
	if err != nil {
		return fmt.Errorf("%s: %w", a.host.Path, err)
	}
	a.panel = panel
	return nil
}

var (
	errColumnsMarker   = errors.New("expected a div marked data-tyse=columns")
	errColumnsChildren = errors.New("columns require two direct div blocks")
)

func columnsGap(src content.SourceInfo) (float32, error) {
	name, _ := authoredAttribute(src, "data-tyse")
	if src.Name != "div" || name != "columns" {
		return 0, fmt.Errorf("%s: %w", src.Source.Path, errColumnsMarker)
	}
	return blockGap(src)
}

// Both examples use decimal integers in CSS pixels. Check the upper
// bound before converting back because rounding can carry into 2^64.
func blockGap(src content.SourceInfo) (float32, error) {
	raw, err := showcaseAttribute(src, "data-gap")
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: data-gap: %w", src.Source.Path, err)
	}
	gap := float32(n)
	if gap >= 1<<64 || uint64(gap) != n {
		return 0, fmt.Errorf("%s: data-gap %q loses precision in float32: %w", src.Source.Path, raw, strconv.ErrRange)
	}
	return gap, nil
}

type columnsFactory func(gap float32) compose.ContainerFormatter

func declareColumns(h authoredHost, newFormatter columnsFactory) (arrangement, error) {
	gap, err := columnsGap(h.src)
	if err != nil {
		return arrangement{}, err
	}
	args, err := h.divPair(errColumnsChildren)
	if err != nil {
		return arrangement{}, err
	}
	if newFormatter == nil {
		return arrangement{}, fmt.Errorf("%s: missing columns factory: %w", h.src.Source.Path, layout.ErrInvalidCapability)
	}
	return arrange(h.src.Source, "columns", newFormatter(gap), args...)
}

// Extract from the observed host itself. Root metadata alone cannot
// distinguish a whole child from a remainder of the same block.
func (h authoredHost) divPair(shapeErr error) ([]compose.Content, error) {
	info, ok := h.block.Info()
	box, valid := info.Root.Info()
	if !ok || !valid || h.prepared == nil || info.Preparation != h.prepared.ID() || box.Source != h.src.Source {
		return nil, fmt.Errorf("%s: %w", h.src.Source.Path, compose.ErrInvalidContent)
	}
	args, err := h.arguments()
	if err != nil {
		return nil, err
	}
	if len(args) != 2 {
		return nil, fmt.Errorf("%s: %w, got %d", h.src.Source.Path, shapeErr, len(args))
	}
	doc := h.prepared.Document()
	for _, arg := range args {
		// arguments already checked preparation, parent and source order.
		item, _ := arg.Info()
		child, _ := item.Root.Info()
		node, ok := doc.NodeSource(child.Source.NodeID)
		if !ok || node.Name != "div" {
			return nil, fmt.Errorf("%s: %w, got %q at %s", h.src.Source.Path, shapeErr, node.Name, child.Source.Path)
		}
	}
	return args, nil
}

// Publish the source-ordered panels only when the entire job is bound.
func (d columnsDocument) bindColumns(newFormatter columnsFactory) ([]arrangement, *compose.Execution, error) {
	return d.bindHosts(func(host authoredHost) (arrangement, error) {
		pair, err := declareColumns(host, newFormatter)
		if err == nil {
			err = pair.makePanel()
		}
		return pair, err
	})
}

// Stage every occurrence before opening a caller-managed execution.
func (d columnsDocument) bindHosts(declare func(authoredHost) (arrangement, error)) ([]arrangement, *compose.Execution, error) {
	staged := make([]arrangement, len(d.seen.hosts))
	for i, src := range d.seen.hosts {
		host, err := d.seen.preparedHost(d.run, i)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", src.Source.Path, err)
		}
		staged[i], err = declare(host)
		if err != nil {
			return nil, nil, err
		}
	}
	return bindArrangements(d.service, staged)
}

func bindArrangements(service *compose.LayoutService, pairs []arrangement) ([]arrangement, *compose.Execution, error) {
	bindings := make([]compose.FormatterBinding, len(pairs))
	for i, pair := range pairs {
		bindings[i] = pair.binding
	}
	execution, err := compose.NewExecution(compose.ExecutionConfig{
		Services: []*compose.LayoutService{service}, Formatters: bindings,
	})
	if err != nil {
		paths := make([]string, len(pairs))
		for i, pair := range pairs {
			paths[i] = pair.host.Path
		}
		return nil, nil, fmt.Errorf("bind arrangements at %s: %w", strings.Join(paths, ", "), err)
	}
	return pairs, execution, nil
}

// Inspect the HTML block, custom declaration and logical items separately.
// Re-extracting an item can give it a new scope with the same source root.
func checkColumnsPanel(t *testing.T, host authoredHost, pair arrangement) []compose.Content {
	t.Helper()
	original, ok := host.block.Info()
	if !ok || original.Block.Valid() || !original.Root.Valid() || pair.host != host.src.Source {
		t.Fatal("panel lost its association with the ordinary HTML host")
	}
	c := pair.binding.Container
	info, ok := pair.panel.Info()
	id := info.Block.SourceIdentity()
	custom := info.Block.Custom()
	if !ok || pair.panel.Empty() || info.Root.Valid() || info.Preparation.Valid() ||
		!id.Valid() || id == original.Root.SourceIdentity() || custom.Fixed().Valid() ||
		c.Capability().Name() != "columns" || custom.Capability() != c.Capability() {
		t.Fatalf("%s: expected a distinct deferred block with the bound capability", pair.host.Path)
	}
	if _, err := c.DocumentBlock(); !errors.Is(err, layout.ErrUnsupportedCapability) {
		t.Fatalf("%s: document admission of authored divs: %v", pair.host.Path, err)
	}
	children, err := host.block.Items()
	if err != nil || len(children) != 2 {
		t.Fatalf("%s: expected two original divs: %v", pair.host.Path, err)
	}
	items, err := pair.panel.Items()
	refs := custom.Children()
	if err != nil || len(items) != 2 || len(refs) != 2 {
		t.Fatalf("%s: expected two logical items and source references: %v", pair.host.Path, err)
	}
	args := make([]compose.Content, len(items))
	for i, item := range items {
		want, ok := children[i].Info()
		got, valid := item.Info()
		if !ok || !valid || got != want || got.Kind != compose.BlockItem || got.Ordinal != i || got.Continued ||
			refs[i] != want.Box.SourceIdentity() || refs[i] == id {
			t.Fatalf("%s: item %d differs from its original block", pair.host.Path, i)
		}
		args[i], err = item.Content()
		child, ok := args[i].Info()
		if err != nil || !ok || args[i].Empty() || child.Root != want.Box || child.Preparation != original.Preparation {
			t.Fatalf("%s: item %d lost its prepared root: %v", pair.host.Path, i, err)
		}
	}
	return args
}

func TestColumnsDeclaration(t *testing.T) {
	d := prepareColumnsDocument(t, authoredColumnsHTML)
	before := d.counts()
	var traces columnTraces
	pairs, execution, err := d.bindColumns(traces.newFormatter)
	if err != nil || execution == nil || len(pairs) != 1 {
		t.Fatalf("expected one bound panel: %v", err)
	}
	defer execution.Close()
	pair := &pairs[0]
	host := singleAuthoredHost(t, d.run, d.seen)
	args := checkColumnsPanel(t, host, *pair)
	checkAuthoredArgumentParagraphs(t, d.run, args, "div", []string{authoredLeft, authoredRight})
	traces.checkIdle(t, 1)
	if traces[0].policy != (TwoColumns{Gap: 12}) || pair.binding.Callback != traces[0] {
		t.Fatal("expected the formatter constructed for this marker with a 12 px gap")
	}
	d.checkCalls(t, "declaration and inspection", before)

	// A lookalike even with the same two source roots is unbound.
	other, err := arrange(pair.host, "columns", TwoColumns{Gap: 12}, args...)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.makePanel(); err != nil {
		t.Fatal(err)
	}
	checkUnboundColumns(t, execution, other)
	traces.checkIdle(t, 1)
	d.checkCalls(t, "unbound lookup", before)

	// Drop the application's binding. The execution has already copied it.
	pair.binding.Callback = nil
	_, err = execution.Intrinsic(t.Context(), pair.binding.Container, layout.ContainerRequest{Width: 412})
	if err != nil || traces[0].measures != 1 || traces[0].layouts != 0 {
		t.Fatalf("bound lookup: %+v, %v", traces[0], err)
	}
	before.measures += 2
	d.checkCalls(t, "first explicit measurement", before)
}

func TestColumnsGap(t *testing.T) {
	for _, tc := range []struct {
		attr  string
		want  float32
		cause error
	}{
		{`data-gap="0"`, 0, nil},
		{`data-gap="012"`, 12, nil},
		{`data-gap="16777218"`, 16777218, nil}, // exact above 2^24
		{"", 0, strconv.ErrSyntax},
		{`data-gap=""`, 0, strconv.ErrSyntax},
		{`data-gap="-1"`, 0, strconv.ErrSyntax},
		{`data-gap="+12"`, 0, strconv.ErrSyntax},
		{`data-gap="1.5"`, 0, strconv.ErrSyntax},
		{`data-gap="12px"`, 0, strconv.ErrSyntax},
		{`data-gap="12 "`, 0, strconv.ErrSyntax},
		{`data-gap="1e2"`, 0, strconv.ErrSyntax},
		{`data-gap="16777217"`, 0, strconv.ErrRange},
		{`data-gap="18446744073709551615"`, 0, strconv.ErrRange}, // rounds up to 2^64
		{`data-gap="18446744073709551616"`, 0, strconv.ErrRange}, // overflows uint64
	} {
		markup := strings.Replace(authoredColumnsHTML, `data-gap="12"`, tc.attr, 1)
		_, seen, err := observeAuthored("gap.html", markup)
		if err != nil || len(seen.hosts) != 1 {
			t.Fatalf("load %q: %v", tc.attr, err)
		}
		src := seen.hosts[0]
		got, err := columnsGap(src)
		if got != tc.want || !errors.Is(err, tc.cause) || err != nil &&
			(!strings.Contains(err.Error(), src.Source.Path) || !strings.Contains(err.Error(), "data-gap")) {
			t.Fatalf("%q: got %g, %v, want %g, %v", tc.attr, got, err, tc.want, tc.cause)
		}
	}
}

func TestColumnsDeclarationInputs(t *testing.T) {
	const (
		start  = `<div data-tyse="columns" data-gap="0">`
		left   = "<div><p>" + authoredLeft + "</p></div>"
		right  = "<div><p>" + authoredRight + "</p></div>"
		hidden = `<div style="display:none">Hidden</div>`
		routed = `<aside style="flow-into:notes">Note</aside>`
	)
	for _, tc := range []struct {
		name, body string
		cause      error
	}{
		{"missing", left, errColumnsChildren},
		{"extra", left + right + left, errColumnsChildren},
		{"other element", left + "<p>Other</p>", errColumnsChildren},
		{"mixed text", left + "Visible" + right, errAuthoredInline},
		{"only one participates", left + hidden + routed, errColumnsChildren},
		{"suppressed and routed", left + hidden + routed + right, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := prepareColumnsDocument(t, authoredPrefix+start+tc.body+"</div></body>")
			before := d.counts()
			h := singleAuthoredHost(t, d.run, d.seen)
			var traces columnTraces
			pair, err := declareColumns(h, traces.newFormatter)
			if tc.cause != nil {
				if !errors.Is(err, tc.cause) || !strings.Contains(err.Error(), h.src.Source.Path) || pair != (arrangement{}) {
					t.Fatalf("expected no declaration and a host-qualified %v, got %v", tc.cause, err)
				}
				traces.checkIdle(t, 0)
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if err := pair.makePanel(); err != nil {
					t.Fatal(err)
				}
				args := checkColumnsPanel(t, h, pair)
				checkAuthoredArgumentParagraphs(t, d.run, args, "div", []string{authoredLeft, authoredRight})
				traces.checkIdle(t, 1)
				if traces[0].policy != (TwoColumns{Gap: 0}) {
					t.Fatal("lost explicit zero gap")
				}
			}
			d.checkCalls(t, "input validation", before)
		})
	}
}

func TestColumnsDeclarationAssociation(t *testing.T) {
	other := strings.Replace(authoredColumnsDiv, `data-tyse="columns"`, `data-tyse="other"`, 1)
	d := prepareColumnsDocument(t, authoredPrefix+authoredColumnsDiv+other+"</body>")
	before := d.counts()
	first, err := d.seen.preparedHost(d.run, 0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := d.seen.preparedHost(d.run, 1)
	if err != nil {
		t.Fatal(err)
	}
	var traces columnTraces
	reject := func(h authoredHost, cause error) {
		t.Helper()
		pair, err := declareColumns(h, traces.newFormatter)
		if pair != (arrangement{}) || !errors.Is(err, cause) || !strings.Contains(err.Error(), h.src.Source.Path) {
			t.Fatalf("%s: expected no panel and %v, got %v", h.src.Source.Path, cause, err)
		}
	}
	reject(second, errColumnsMarker)
	// Equal text in the same document cannot substitute for the marked
	// block. Preparing that same document again also gives a different ID.
	swapped := first
	swapped.block = second.block
	reject(swapped, compose.ErrInvalidContent)
	swapped = first
	swapped.prepared = prepareAuthoredContent(t, d.run.doc).prepared
	reject(swapped, compose.ErrInvalidContent)
	traces.checkIdle(t, 0)
	d.checkCalls(t, "host association", before)
}

func TestColumnsDeclarationBatch(t *testing.T) {
	markup := siblingColumns(12, 12)
	malformed := strings.Replace(authoredColumnsDiv, `data-gap="12"`, `data-gap="12px"`, 1)
	bad := prepareColumnsDocument(t, authoredPrefix+authoredColumnsDiv+malformed+"</body>")
	if len(bad.seen.hosts) != 2 {
		t.Fatal("expected a pair of marked hosts")
	}
	var abandoned columnTraces
	before := bad.counts()
	pairs, execution, err := bad.bindColumns(abandoned.newFormatter)
	if !errors.Is(err, strconv.ErrSyntax) || !strings.Contains(err.Error(), bad.seen.hosts[1].Source.Path) ||
		pairs != nil || execution != nil {
		t.Fatalf("malformed second host published a partial job or lost the error: %v", err)
	}
	abandoned.checkIdle(t, 1)
	bad.checkCalls(t, "discarded declarations", before)

	d := prepareColumnsDocument(t, markup)
	before = d.counts()
	var traces columnTraces
	pairs, execution, err = d.bindColumns(traces.newFormatter)
	if err != nil || execution == nil || len(pairs) != 2 {
		t.Fatalf("expected two declarations in one execution: %v", err)
	}
	defer execution.Close()
	traces.checkIdle(t, 2)
	for i, pair := range pairs {
		h, err := d.seen.preparedHost(d.run, i)
		if err != nil {
			t.Fatal(err)
		}
		checkColumnsPanel(t, h, pair)
		if pair.binding.Callback != traces[i] || traces[i].policy != (TwoColumns{Gap: 12}) {
			t.Fatalf("%s: wrong formatter", pair.host.Path)
		}
	}
	first, _ := pairs[0].panel.Info()
	second, _ := pairs[1].panel.Info()
	if pairs[0].binding.Container.Capability() == pairs[1].binding.Container.Capability() ||
		first.Block.SourceIdentity() == second.Block.SourceIdentity() {
		t.Fatal("identical markers shared a capability or custom block")
	}

	// Copying a declaration preserves its capability. Retry on the same
	// borrowed service after NewExecution rejects the duplicate.
	partial, duplicate, err := bindArrangements(d.service, []arrangement{pairs[0], pairs[0]})
	if partial != nil || duplicate != nil || !errors.Is(err, layout.ErrInvalidCapability) || !strings.Contains(err.Error(), pairs[0].host.Path) {
		t.Fatalf("duplicate binding: %v", err)
	}
	accepted, retry, err := bindArrangements(d.service, pairs)
	if err != nil || retry == nil || len(accepted) != 2 {
		t.Fatalf("retry with valid bindings: %v", err)
	}
	defer retry.Close()
	traces.checkIdle(t, 2)
	abandoned.checkIdle(t, 1)
	d.checkCalls(t, "batch inspection and retry", before)
}
