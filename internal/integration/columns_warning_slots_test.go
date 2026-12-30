package integration_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

// Extract each slot once from this panel. Only a section with a prepared
// prefix needs production. Ordinary blocks keep their original handles.
type warningPanel struct {
	columnsDocument
	panel    authoredHost
	items    []compose.Content
	slots    []int
	warnings []authoredProducer
}

func openWarningPanel(t *testing.T, titles [2]string) warningPanel {
	t.Helper()
	var children string
	for _, title := range titles {
		if title == "" {
			children += "<div><p>Plain</p></div>"
		} else {
			children += strings.Replace(authoredWarningSection, "Warning", title, 1)
		}
	}
	story := authoredStory{name: "slots.html", html: authoredPrefix +
		`<div data-tyse="columns" data-gap="12">` + children + "</div></body>"}
	run, seen, backend := prepareShowcases(t, story)
	d := openColumnsDocument(t, run, seen)
	panel, err := seen.preparedHost(run, 0)
	if err != nil {
		t.Fatal(err)
	}
	items, err := panel.arguments()
	if err != nil || len(items) != 2 || backend.preflights != 1 {
		t.Fatalf("expected two slots in one preparation: %v", err)
	}
	f := warningPanel{columnsDocument: d, panel: panel, items: items}
	info, _ := panel.block.Info()
	if _, ok := run.prepared.Prefix(info.Root); ok {
		t.Fatal("panel acquired a heading")
	}
	for i, item := range items {
		info, _ := item.Info()
		h, ok := run.prepared.Prefix(info.Root)
		if !ok {
			if titles[i] != "" {
				t.Fatalf("missing heading at slot %d", i)
			}
			continue
		}
		root, _ := info.Root.Info()
		src, found := run.doc.NodeSource(root.Source.NodeID)
		title, generated := run.prepared.GeneratedText(h.Root())
		if !found || src.Parent != panel.src.Source.NodeID || !generated || title != titles[i] {
			t.Fatalf("slot %d: unexpected heading %q or parent", i, title)
		}
		section := authoredHost{src, item, run.prepared}
		args, err := section.arguments()
		if err != nil {
			t.Fatal(err)
		}
		o, err := newAuthoredProducer(section, args)
		if err != nil {
			t.Fatal(err)
		}
		f.slots = append(f.slots, i)
		f.warnings = append(f.warnings, o)
	}
	return f
}

func (f warningPanel) produce(t *testing.T) []compose.Content {
	t.Helper()
	out, err := f.produceWarnings(t, t.Context(), f.warnings, composeAdmonition)
	if err != nil || len(out) != len(f.slots) {
		t.Fatalf("produce panel children: %v", err)
	}
	items := slices.Clone(f.items)
	for i, slot := range f.slots {
		checkWarningChild(t, f.warnings[i], out[i])
		items[slot] = out[i]
	}
	return items
}

func (f warningPanel) bind(t *testing.T, items []compose.Content) (arrangement, content.PreparedInterior, error) {
	t.Helper()
	gap, err := columnsGap(f.panel.src)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := arrange(f.panel.src.Source, "columns", TwoColumns{Gap: gap}, items...)
	if err != nil {
		t.Fatal(err)
	}
	in, err := pair.binding.Container.BindInterior(f.panel.block)
	return pair, in, err
}

func TestColumnsWarningSlots(t *testing.T) {
	for _, tc := range []struct {
		name   string
		titles [2]string
	}{
		{"left", [2]string{"Warning", ""}},
		{"right", [2]string{"", "Warning"}},
		{"both", [2]string{"Caution", "Warning"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := openWarningPanel(t, tc.titles)
			items := f.produce(t)
			f.checkWholeSlots(t, items)

			// Only the panel enters the document. The first receiver misses
			// the row by 0.375 px. Retry the whole row at a narrower width.
			pair, in, err := f.bind(t, items)
			if err != nil {
				t.Fatal(err)
			}
			cfg := f.run.paginationConfig(warningColumnCatalog(t), []content.PreparedInterior{in})
			cfg.Containers = openDocumentColumns(t, pair)
			r := startColumnRun(t, cfg)
			initial := r.InitialState()
			r.noFit(t, initial, "short")
			retry := r.attempt(t, initial, "retry")
			if !retry.Successor().DocumentComplete() {
				t.Fatal("selected panel left a continuation")
			}
			f.run.seal(t)
			f.checkPaint(t, retry.Page(), tc.titles)
			for i := range f.warnings {
				f.warnings[i].checkCounts(t, 1, 1)
			}
		})
	}
}

func (f warningPanel) checkWholeSlots(t *testing.T, items []compose.Content) {
	t.Helper()
	if inPair, in, err := f.bind(t, []compose.Content{items[1], items[0]}); in.Valid() || !errors.Is(err, compose.ErrUnadmittedContent) {
		t.Fatalf("%s: accepted swapped children: %v", inPair.host.Path, err)
	}
	// A warning can split in isolation. Its remainder cannot fill the
	// original slot, even though its source and preparation match.
	for _, slot := range f.slots {
		sel, err := f.service.Fill(t.Context(), items[slot], compose.FillRequest{Width: 412, Height: 170, Policy: compose.MostProgress})
		if err != nil || !sel.Progress() || sel.Rest().Empty() {
			t.Fatalf("slot %d: expected independent continuation: %v", slot, err)
		}
		bad := slices.Clone(items)
		bad[slot] = sel.Rest()
		if _, in, err := f.bind(t, bad); in.Valid() || !errors.Is(err, compose.ErrUnadmittedContent) {
			t.Fatalf("slot %d: accepted a remainder: %v", slot, err)
		}
		bad[slot] = f.items[slot]
		var child *content.InteriorChildError
		if _, in, err := f.bind(t, bad); in.Valid() || !errors.Is(err, content.ErrInvalidPreparation) ||
			!errors.As(err, &child) || child.Ordinal != slot {
			t.Fatalf("slot %d: expected a located raw section error: %v", slot, err)
		}
	}
}

func (f warningPanel) checkPaint(t *testing.T, page *pagelayout.Page, titles [2]string) {
	t.Helper()
	var painted [2][]string
	decorations := quiet()
	decorations.Page = func(template.PageInfo) error { return nil }
	decorations.Frame = func(template.FrameInfo) error { return nil }
	err := paint.WalkPage(t.Context(), page, decorations, func(p paint.Paragraph, _ func(content.Box) error) error {
		fragment, err := prep.InspectFragment(p.Fragment)
		if err != nil {
			return err
		}
		g, ok := fragment.Group(p.Info.ID)
		if !ok || !p.Info.Complete {
			t.Fatal("missing or partial painted paragraph")
		}
		// The frame starts at 13. Two 272 px tracks have a 12 px gap.
		slot := 0
		if p.PageX >= 297 {
			slot = 1
		}
		x := float32(13 + slot*284)
		if titles[slot] != "" {
			x += 17 // warning border and padding
		}
		if p.PageX != x {
			t.Fatalf("slot %d: paragraph at x=%g, want %g", slot, p.PageX, x)
		}
		src, _ := f.items[slot].Info()
		if p.Fragment.Root().SourceIdentity() != src.Root.SourceIdentity() {
			t.Fatalf("slot %d painted a different child", slot)
		}
		painted[slot] = append(painted[slot], g.Input.Text)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, title := range titles {
		want := []string{"Plain"}
		if title != "" {
			want = []string{title, authoredSave, authoredVerify, authoredStore}
		}
		if !slices.Equal(painted[i], want) {
			t.Fatalf("slot %d: painted %q, want %q", i, painted[i], want)
		}
	}
}

func TestColumnsWarningCancelSecondSlot(t *testing.T) {
	f := openWarningPanel(t, [2]string{"Warning", "Warning"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var last compose.PreparationServices
	out, err := f.produceWarnings(t, ctx, f.warnings, func(r compose.ProduceRequest) (compose.Content, error) {
		v, err := composeAdmonition(r)
		if slices.Equal(r.Inputs, f.warnings[1].args) {
			last = r.Services
			cancel()
		}
		return v, err
	})
	if out != nil || last == nil || !errors.Is(last.Check(), compose.ErrExpiredInvocation) {
		t.Fatalf("canceled batch published a child or retained live services: %v", err)
	}
	f.warnings[0].checkCounts(t, 1, 1)
	f.warnings[1].checkCounts(t, 1, 0)
	f.warnings[1].checkFailure(t, err, context.Canceled)
	items := f.produce(t)
	if _, in, err := f.bind(t, items); err != nil || !in.Valid() {
		t.Fatalf("retry with original panel and children: %v", err)
	}
	f.warnings[0].checkCounts(t, 2, 2)
	f.warnings[1].checkCounts(t, 2, 1)
}
