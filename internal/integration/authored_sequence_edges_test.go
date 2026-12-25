package integration_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

func TestAuthoredSequenceExcludedChildren(t *testing.T) {
	// Both excluded elements occur between P1 and P2. The link in P3 owns
	// the note so the same document can be planned and fully paginated.
	markup := warningWithChild(`<p style="display:none">Hidden</p>
		<aside id="n" style="flow-into:notes">Note</aside>`)
	markup = strings.Replace(markup, "Store the backup", `<a href="#n" data-flow-anchor>Store</a> the backup`, 1)
	run, seen := observeWarnings(t, "excluded.html", markup)
	a, err := newAuthoredProduction(run, seen)
	if err != nil || len(a.occurrences) != 1 {
		t.Fatalf("expected one warning: %v", err)
	}
	main := run.doc.Groups(run.doc.Residual().Tree)
	notes := run.doc.Branches("notes")
	if len(main) != 3 || len(notes) != 1 || len(run.plan.Anchors()) != 1 {
		t.Fatal("expected three main paragraphs and one anchored note")
	}
	src, _ := run.doc.NodeSource(notes[0].Source.NodeID)
	note := checkAuthoredNote(t, run, src)
	checkAuthoredGroupOrder(t, run, append(slices.Clone(main), note))
	interiors, err := a.bind(t, t.Context(), 0, func(r compose.ProduceRequest) (compose.Content, error) {
		if len(r.Inputs) != len(main) {
			t.Fatalf("got %d arguments, want only P1, P2, P3", len(r.Inputs))
		}
		for i, text := range []string{authoredSave, authoredVerify, authoredStore} {
			checkArgumentParagraph(t, run, r.Inputs[i], "p", main[i], text)
		}
		return flatWarning(r)
	})
	if err != nil || len(interiors) != 1 {
		t.Fatalf("binding failed: %v", err)
	}

	// Both flows fit on one sheet. Check the original group identities in
	// each frame to catch a duplicated or misplaced note.
	const sheet = `<body><template id="sheet" data-type="page"><div style="width:520px;height:520px">
		<div style="position:fixed;flow-from:main;left:0;top:0;width:412px;height:370px"></div>
		<div style="position:fixed;flow-from:notes;left:0;top:400px;width:412px;height:100px"></div>
	</div></template></body>`
	catalog, err := template.Load(strings.NewReader(sheet), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pages := selectAuthoredPages(t, run.paginationConfig(catalog, interiors)).Pages()
	if len(pages) != 1 || len(pages[0].Page().Frames()) != 2 {
		t.Fatal("expected one sheet with a main frame and a notes frame")
	}
	for i, frame := range pages[0].Page().Frames() {
		flow, want := "main", main
		if i == 1 {
			flow, want = "notes", []content.GroupInfo{note}
		}
		if frame.Frame.Flow != flow || len(frame.Fragments()) != 1 {
			t.Fatalf("expected one %s fragment", flow)
		}
		parts := frame.Fragments()[0].Paragraphs()
		if len(parts) != len(want) {
			t.Fatalf("%s: got %d paragraphs, want %d", flow, len(parts), len(want))
		}
		for j, part := range parts {
			if !part.Complete || part.Group.SourceIdentity() != want[j].Group.SourceIdentity() {
				t.Fatalf("%s: lost or substituted paragraph %d", flow, j)
			}
		}
	}
	a.occurrences[0].checkCounts(t, 1, 1)
}

func TestAuthoredSequenceMixedContent(t *testing.T) {
	run, seen := observeWarnings(t, "mixed.html", warningWithChild("Direct text"))
	a, err := newAuthoredProduction(run, seen)
	if !errors.Is(err, errAuthoredInline) || !strings.Contains(err.Error(), seen.hosts[0].Source.Path) || len(a.occurrences) != 0 {
		t.Fatalf("mixed text should stop extraction at the marked section: %v", err)
	}
	// The HTML itself remains valid, including its anonymous paragraph.
	selectAuthoredPages(t, authoredPageConfig(t, run, authoredFrame{412, 150}, nil))
}

func TestAuthoredSequenceRepeatedHosts(t *testing.T) {
	body := authoredPrefix + strings.Repeat(authoredWarningSection, 2) + "</body>"
	run, seen := observeWarnings(t, "repeated.html", body)
	a, err := newAuthoredProduction(run, seen)
	if err != nil || len(a.occurrences) != 2 {
		t.Fatalf("expected two warnings: %v", err)
	}
	first, second := &a.occurrences[0], &a.occurrences[1]
	if first.producer.Capability() == second.producer.Capability() || first.args[1] == second.args[1] {
		t.Fatal("identical warnings shared a capability or P2 handle")
	}
	// Substitution in the first occurrence stops the second from running.
	interiors, err := a.bind(t, t.Context(), 0, func(r compose.ProduceRequest) (compose.Content, error) {
		r.Inputs[1] = second.args[1]
		return flatWarning(r)
	})
	if interiors != nil {
		t.Fatal("first substitution published interiors")
	}
	first.checkFailure(t, err, compose.ErrUnadmittedContent)
	first.checkCounts(t, 1, 0)
	second.checkCounts(t, 0, 0)

	// A failure at the second occurrence must discard the first acceptance.
	interiors, err = a.bind(t, t.Context(), 0, func(r compose.ProduceRequest) (compose.Content, error) {
		if r.Inputs[0] == second.args[0] {
			r.Inputs[1] = first.args[1]
		}
		return flatWarning(r)
	})
	if interiors != nil {
		t.Fatal("second substitution published a partial set of interiors")
	}
	second.checkFailure(t, err, compose.ErrUnadmittedContent)
	first.checkCounts(t, 2, 1)
	second.checkCounts(t, 1, 0)

	interiors, err = a.bind(t, t.Context(), 0, flatWarning)
	if err != nil || len(interiors) != 2 {
		t.Fatalf("could not bind both original sections after failure: %v", err)
	}
	selectAuthoredPages(t, authoredPageConfig(t, run, authoredFrame{412, 150}, interiors))
	first.checkCounts(t, 3, 2)
	second.checkCounts(t, 2, 1)
}

func TestAuthoredSequenceFailureRecovery(t *testing.T) {
	story := authoredWarningStory()
	a := warningProduction(t, story)
	p := &a.occurrences[0]
	var saved authoredSequenceBuilder
	var group compose.Content
	interiors, err := a.bind(t, t.Context(), 0, func(r compose.ProduceRequest) (compose.Content, error) {
		saved = r.Services.(authoredSequenceBuilder)
		var err error
		group, err = saved.Sequence(r.Inputs[:2]...)
		if err != nil {
			return compose.Content{}, err
		}
		result, err := saved.Sequence(group, r.Inputs[2])
		// The declaration, issued handles and next request must survive
		// mutation of the callback's own copies.
		clear(r.Inputs)
		clear(r.Parameters)
		return result, err
	})
	if err != nil || len(interiors) != 1 {
		t.Fatalf("initial binding failed: %v", err)
	}
	p.checkCounts(t, 1, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for _, tc := range []struct {
		name     string
		ctx      context.Context
		maxWork  uint64
		want     error
		callback compose.ProducerFunc
	}{
		{"cancel after grouping", ctx, 0, context.Canceled, func(r compose.ProduceRequest) (compose.Content, error) {
			out, err := flatWarning(r)
			cancel()
			return out, err
		}},
		// Entry, Check and one successful Sequence use all three units.
		{"ignored budget failure", t.Context(), 3, layout.ErrWorkLimit, func(r compose.ProduceRequest) (compose.Content, error) {
			if err := r.Services.Check(); err != nil {
				return compose.Content{}, err
			}
			good, err := flatWarning(r)
			if err != nil {
				t.Errorf("initial sequence should fit the work budget: %v", err)
				return compose.Content{}, err
			}
			if bad, err := flatWarning(r); bad.Valid() || !errors.Is(err, layout.ErrWorkLimit) {
				t.Errorf("expected exhausted sequence service: %v", err)
			}
			return good, nil
		}},
		{"expired service", t.Context(), 0, compose.ErrExpiredInvocation, func(r compose.ProduceRequest) (compose.Content, error) {
			return saved.Sequence(r.Inputs...)
		}},
		{"earlier group", t.Context(), 0, compose.ErrUnadmittedContent, func(r compose.ProduceRequest) (compose.Content, error) {
			return r.Services.(authoredSequenceBuilder).Sequence(group, r.Inputs[2])
		}},
		{"reordered request", t.Context(), 0, compose.ErrInvalidExtensionOutput, func(r compose.ProduceRequest) (compose.Content, error) {
			r.Inputs[0], r.Inputs[1] = r.Inputs[1], r.Inputs[0]
			r.Parameters["title"] = "Changed"
			return flatWarning(r)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := p.calls
			out, err := a.bind(t, tc.ctx, tc.maxWork, tc.callback)
			if out != nil {
				t.Fatal("failed invocation published a binding")
			}
			p.checkFailure(t, err, tc.want)
			p.checkCounts(t, before+1, 1)
		})
	}
	// Reuse the same capability, arguments and borrowed document pair.
	before := p.calls
	retry, err := a.bind(t, t.Context(), 0, flatWarning)
	if err != nil || len(retry) != 1 {
		t.Fatalf("retry failed: %v", err)
	}
	p.checkCounts(t, before+1, 2)
	ordinary := retainAuthoredPages(t, a.run, story, nil)
	for _, trial := range story.layouts {
		ordinary.replay(t, trial)
	}
	p.checkCounts(t, before+1, 2)
}
