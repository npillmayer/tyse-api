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

var (
	errLabelledMarker   = errors.New("expected a div marked data-tyse=labelled")
	errLabelledChildren = errors.New("labelled block requires two direct div blocks")
)

func labelledGap(src content.SourceInfo) (float32, error) {
	name, _ := authoredAttribute(src, "data-tyse")
	if src.Name != "div" || name != "labelled" {
		return 0, fmt.Errorf("%s: %w", src.Source.Path, errLabelledMarker)
	}
	return blockGap(src)
}

// This compose control keeps the exact handles for direct trials. Extracting from
// the same host again would issue new scopes for those original blocks.
func declareLabelled(h authoredHost) (arrangement, []compose.Content, error) {
	gap, err := labelledGap(h.src)
	if err != nil {
		return arrangement{}, nil, err
	}
	args, err := h.divPair(errLabelledChildren)
	if err != nil {
		return arrangement{}, nil, err
	}
	pair, err := arrange(h.src.Source, "labelled", LabelledBlock{Gap: gap}, args...)
	if err != nil {
		return arrangement{}, nil, err
	}
	return pair, args, nil
}

func (d columnsDocument) bindLabelled() ([]arrangement, *compose.Execution, error) {
	return d.bindHosts(func(host authoredHost) (arrangement, error) {
		pair, _, err := declareLabelled(host)
		return pair, err
	})
}

func TestLabelledDeclaration(t *testing.T) {
	const (
		children = "<div><p>Requires</p></div><div><p>Go</p></div>"
		start    = `<div data-tyse="labelled" data-gap="12">`
		first    = start + children + "</div>"
	)
	// Every failing input follows a valid occurrence. No prefix of the
	// batch should escape, even when only the last child's shape is wrong.
	for _, tc := range []struct {
		name, second string
		cause        error
	}{
		{"marker", `<div data-tyse="columns" data-gap="12">` + children + "</div>", errLabelledMarker},
		{"host", `<section data-tyse="labelled" data-gap="12">` + children + "</section>", errLabelledMarker},
		{"missing-child", start + "<div><p>Requires</p></div></div>", errLabelledChildren},
		{"extra-child", start + children + "<div><p>More</p></div></div>", errLabelledChildren},
		{"wrong-child", start + "<div><p>Requires</p></div><p>Go</p></div>", errLabelledChildren},
		{"mixed", start + "Visible" + children + "</div>", errAuthoredInline},
		{"missing-gap", `<div data-tyse="labelled">` + children + "</div>", strconv.ErrSyntax},
		{"signed-gap", strings.Replace(first, "12", "-1", 1), strconv.ErrSyntax},
		{"fractional-gap", strings.Replace(first, "12", "1.5", 1), strconv.ErrSyntax},
		{"inexact-gap", strings.Replace(first, "12", "16777217", 1), strconv.ErrRange},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := prepareObservedDocument(t, "labelled.html", authoredPrefix+first+tc.second+"</body>")
			if len(d.seen.hosts) != 2 {
				t.Fatal("expected two observed markers")
			}
			before := d.counts()
			pairs, e, err := d.bindLabelled()
			if e != nil || pairs != nil || !errors.Is(err, tc.cause) || !strings.Contains(err.Error(), d.seen.hosts[1].Source.Path) {
				t.Fatalf("expected no declarations and a source-qualified %v, got %v", tc.cause, err)
			}
			d.checkCalls(t, "abandoned labelled batch", before)
		})
	}

	// Suppressed and routed material does not supply an argument. Neither
	// child needs a particular class, and zero is a valid explicit gap.
	second := strings.Replace(first, "12", "0", 1)
	second = strings.Replace(second, "</div><div>", `</div><div style="display:none">Hidden</div><aside style="flow-into:notes">Note</aside><div>`, 1)
	d := prepareObservedDocument(t, "labelled.html", authoredPrefix+first+second+"</body>")
	before := d.counts()
	pairs, e, err := d.bindLabelled()
	if err != nil || e == nil || len(pairs) != 2 {
		t.Fatalf("expected two bound occurrences: %v", err)
	}
	defer e.Close()
	for i, gap := range []float32{12, 0} {
		pair := pairs[i]
		c := pair.binding.Container
		if pair.host != d.seen.hosts[i].Source || c.Capability().Name() != "labelled" || pair.binding.Callback != (LabelledBlock{Gap: gap}) {
			t.Fatalf("occurrence %d lost its host, marker or gap", i)
		}
		host, err := d.seen.preparedHost(d.run, i)
		if err != nil {
			t.Fatal(err)
		}
		// Looking up the host again gives a fresh scope. Compare the
		// declaration's sources here and check exact scopes in the trials.
		args, err := host.arguments()
		if err != nil || len(args) != 2 {
			t.Fatalf("occurrence %d: expected two participating children: %v", i, err)
		}
		block, err := c.FormattedBlock()
		if err != nil || len(block.Children()) != 2 {
			t.Fatalf("occurrence %d: expected two declared children: %v", i, err)
		}
		for j, ref := range block.Children() {
			info, _ := args[j].Info()
			if ref != info.Root.SourceIdentity() {
				t.Fatalf("occurrence %d lost the source of child %d", i, j)
			}
		}
	}
	if pairs[0].binding.Container.Capability() == pairs[1].binding.Container.Capability() {
		t.Fatal("labelled occurrences share a capability")
	}
	d.checkCalls(t, "bound labelled batch", before)

	// Dispatch through the collected bindings only after checking that
	// declaration was idle. Both rows contain the same two words.
	var bounds [2]layout.IntrinsicWidths
	for i, pair := range pairs {
		bounds[i], err = e.Intrinsic(t.Context(), pair.binding.Container, layout.ContainerRequest{Width: 360})
		if err != nil {
			t.Fatalf("occurrence %d: %v", i, err)
		}
	}
	if bounds[0].MinContent != bounds[1].MinContent+12 || bounds[0].MaxContent != bounds[1].MaxContent+12 {
		t.Fatalf("expected only the first row to include the 12 px gap, got %+v", bounds)
	}
	before.measures += 4
	d.checkCalls(t, "first explicit measurements", before)
}
