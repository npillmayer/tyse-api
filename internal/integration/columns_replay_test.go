package integration_test

import (
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/typography/render"
	"github.com/npillmayer/tyse-api/compose"
)

// Detached source identities connect finished boxes to the input. Reading
// them once lets playback check the originals without consulting Content.
type columnOrigin struct {
	root, group, owner layout.BoxSourceRef
	text               string
}

type columnOrigins [2]columnOrigin

func (f columnsFixture) columnOrigins() columnOrigins {
	var out columnOrigins
	for i, g := range f.groups {
		arg, _ := f.args[i].Info()
		out[i].root = arg.Root.SourceIdentity()
		out[i].group = g.Group.SourceIdentity()
		out[i].owner = g.Owner.SourceIdentity()
		out[i].text = f.sources.groups[out[i].group].input.Text
	}
	return out
}

// Compare the same facts across independent trials. Glyph coordinates
// are local big points, and each placement records its CSS pixel origin.
type columnProof struct {
	interior layout.BoxInfo
	children [3]struct {
		x, y float64
		size layout.BoxInfo
		text *render.ParagraphProof
	}
}

// A zero panel identity denotes a directly composed row or stack. For a
// panel, WalkBox already descends through the wrapper into the selected
// interior. Visiting that interior again would deliver the text twice.
func (originals columnOrigins) proof(t *testing.T, box compose.Box, panel layout.BoxSourceRef) columnProof {
	t.Helper()
	inside := box
	if panel.Valid() {
		inside = columnInterior(t, box, panel)
	}
	var out columnProof
	out.interior, _ = inside.Info()
	children := inside.Children()
	if len(children) != len(out.children) {
		t.Fatalf("expected L, gap, R, got %d placements", len(children))
	}
	next, visits := 0, 0
	err := layout.WalkBox(box, func(v layout.BoxVisit) error {
		visits++
		fragment, err := content.BoxFragment(v.Box)
		if err != nil {
			return err
		}
		if v.Box == box || v.Box == inside {
			if fragment != nil || v.X != 0 || v.Y != 0 {
				t.Fatal("expected a plain composition at the origin")
			}
			return nil
		}
		if panel.Valid() && fragment != nil && fragment.Root().SourceIdentity() == panel {
			return nil // the wrapper was checked separately
		}
		i := next
		next++
		if i >= len(children) || v.Box != children[i].Box || v.X != float64(children[i].X) || v.Y != float64(children[i].Y) {
			t.Fatalf("unexpected placement at %v (%g,%g)", v.Occurrence.Path(), v.X, v.Y)
		}
		placed := &out.children[i]
		placed.x, placed.y = v.X, v.Y
		placed.size, _ = v.Box.Info()
		if i == 1 {
			if fragment != nil {
				t.Fatal("spacer retained source material")
			}
			return nil
		}
		placed.text = originals[i/2].paragraph(t, fragment)
		return nil
	})
	want := 1 + len(children)
	if panel.Valid() {
		want += 2 // selection aggregate and custom wrapper
	}
	if err != nil || next != len(children) || visits != want {
		t.Fatalf("visited %d of %d boxes, %d of %d placements: %v", visits, want, next, len(children), err)
	}
	return out
}

func (want columnOrigin) paragraph(t *testing.T, fragment *content.FitFragment) *render.ParagraphProof {
	t.Helper()
	parts := fragment.Paragraphs()
	if len(parts) != 1 || fragment.Root().SourceIdentity() != want.root {
		t.Fatalf("expected the original block with one paragraph for %q", want.text)
	}
	p := parts[0]
	if p.Group.SourceIdentity() != want.group || p.Owner.SourceIdentity() != want.owner ||
		p.X != 0 || p.Y != 0 || !p.Complete || p.From != (layout.ParagraphPosition{}) || p.To.Offset != uint64(len(want.text)) {
		t.Fatalf("expected the complete original group at its local origin for %q", want.text)
	}
	frozen, err := prep.InspectFragment(fragment)
	if err != nil {
		t.Fatal(err)
	}
	g, ok := frozen.Group(p.ID)
	if !ok || g.Input.Group != p.Group || g.Input.Text != want.text ||
		g.Info.From.Offset != p.From.Offset || g.Info.To.Offset != p.To.Offset {
		t.Fatalf("lost original text or range for %q", want.text)
	}
	proofs := realFragmentProofs(t, frozen)
	if len(proofs) != 1 || len(proofs[0].Glyphs) == 0 || len(proofs[0].Lines) != len(g.Paragraph.Lines()) {
		t.Fatalf("expected one positioned paragraph for %q", want.text)
	}
	return proofs[0]
}

func TestColumnsReplay(t *testing.T) {
	for _, policy := range columnPolicies() {
		t.Run(policy.name, func(t *testing.T) {
			f := prepareColumns(t)
			trace := &tracedColumns{policy: policy.formatter}
			pair := f.declare(t, trace)
			e := f.open(t, pair)
			panel, _ := pair.panel.Info()
			originals := f.columnOrigins()
			type retained struct {
				box     compose.Box
				wrapper layout.BoxSourceRef
				before  columnProof
			}
			var results []retained
			save := func(box compose.Box, wrapper layout.BoxSourceRef) {
				t.Helper()
				before := f.counts()
				proof := originals.proof(t, box, wrapper)
				f.checkCalls(t, "inspection before closure", before)
				results = append(results, retained{box, wrapper, proof})
			}
			for _, trial := range policy.trials {
				direct := f.composeColumns(t, e, pair, trial.width, trial.track)
				save(direct, layout.BoxSourceRef{})
				info, _ := direct.Info()
				selected := fillColumnPanel(t, e, pair.panel, trial.width, info.Height, true)
				save(selected.Box(), panel.Block.SourceIdentity())
			}

			// Font resources belong to the fixture and stay live for proof rendering.
			if err := e.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.service.Close(); err != nil {
				t.Fatal(err)
			}
			f.fitter.sealed = true
			f.run.seal(t)
			before := f.counts()
			measures, layouts := trace.measures, trace.layouts
			for pass := range 2 {
				for i, result := range results {
					got := originals.proof(t, result.box, result.wrapper)
					if !reflect.DeepEqual(got, result.before) {
						t.Fatalf("replay %d changed result %d", pass+1, i)
					}
				}
				f.checkCalls(t, "replay after closure", before)
				if trace.measures != measures || trace.layouts != layouts {
					t.Fatal("replay called the formatter")
				}
			}
		})
	}
}
