package integration_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// The title and style were declared before preparation. The producer
// only needs the prepared heading and one or more original paragraphs.
func composeAdmonition(r compose.ProduceRequest) (compose.Content, error) {
	s, ok := r.Services.(interface {
		Prefix() (compose.Content, error)
		Sequence(...compose.Content) (compose.Content, error)
		Keep(...compose.Content) (compose.Content, error)
	})
	if !ok || len(r.Inputs) == 0 {
		return compose.Content{}, errors.New("expected sequence services and at least one warning paragraph")
	}
	h, err := s.Prefix()
	if err != nil {
		return compose.Content{}, err
	}
	opening, err := s.Keep(h, r.Inputs[0])
	if err != nil {
		return compose.Content{}, err
	}
	parts := slices.Clone(r.Inputs)
	parts[0] = opening
	return s.Sequence(parts...)
}

func admonitionProduction(t *testing.T, story authoredStory) (authoredProduction, *warningPreparer) {
	t.Helper()
	run, seen, backend := prepareShowcases(t, story)
	a, err := newAuthoredProduction(run, seen)
	if err != nil {
		t.Fatal(err)
	}
	return a, backend
}

func repeatedAdmonitions(second string) authoredStory {
	next := strings.Replace(authoredWarningSection, `data-title="Warning"`, `data-title="`+second+`"`, 1)
	return authoredStory{name: "two-warnings.html", html: authoredPrefix + authoredWarningSection + next + "</body>"}
}

func TestAdmonitionSequence(t *testing.T) {
	for _, tc := range []struct{ name, attr, title string }{
		{"equal titles", "Warning", "Warning"},
		{"changed title", "Save &amp; verify", "Save & verify"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, backend := admonitionProduction(t, repeatedAdmonitions(tc.attr))
			interiors, err := a.bind(t, t.Context(), 4, composeAdmonition)
			if err != nil || len(interiors) != 2 {
				t.Fatalf("expected both interiors with four units per call: %v", err)
			}
			if a.occurrences[0].producer.Capability() == a.occurrences[1].producer.Capability() {
				t.Fatal("two markers shared a producer capability")
			}
			p := a.run.prepared
			var headings []content.Box
			for i, title := range []string{"Warning", tc.title} {
				host, _ := a.occurrences[i].host.block.Info()
				h, ok := p.Prefix(host.Root)
				if !ok {
					t.Fatalf("no heading for host %d", i)
				}
				if got, ok := p.GeneratedText(h.Root()); !ok || got != title {
					t.Fatalf("host %d has title %q, want %q", i, got, title)
				}
				headings = append(headings, h.Root())
			}
			if headings[0].SourceIdentity() == headings[1].SourceIdentity() {
				t.Fatal("two headings shared a source")
			}

			// bind has closed the execution and borrowed service. The document
			// session alone must suffice to select each heading exactly once.
			cfg := authoredPageConfig(t, a.run, authoredFrame{412, 480}, interiors)
			var selected []content.Box
			for _, page := range selectAuthoredPages(t, cfg).Pages() {
				frames := page.Page().Frames()
				if len(frames) != 1 || len(frames[0].Fragments()) != 1 {
					t.Fatal("expected one main fragment per page")
				}
				for _, part := range frames[0].Fragments()[0].Paragraphs() {
					g, ok := p.Input(part.Group)
					if !ok {
						t.Fatal("selection lost a prepared group")
					}
					if g.Generated.Valid() {
						selected = append(selected, g.Owner)
					}
				}
			}
			if !slices.Equal(selected, headings) {
				t.Fatal("expected both distinct headings in occurrence order")
			}
			if backend.preflights != 1 || len(backend.groups) != 8 {
				t.Fatalf("expected one preflight and eight preparations, got %d and %d", backend.preflights, len(backend.groups))
			}
			for i := range a.occurrences {
				a.occurrences[i].checkCounts(t, 1, 1)
			}
		})
	}
}

func TestAdmonitionSequenceSecondFailure(t *testing.T) {
	a, _ := admonitionProduction(t, repeatedAdmonitions("Warning"))
	if len(a.occurrences) != 2 {
		t.Fatal("expected two warnings")
	}
	stop := errors.New("second warning failed")
	first, second := &a.occurrences[0], &a.occurrences[1]
	interiors, err := a.bind(t, t.Context(), 4, func(r compose.ProduceRequest) (compose.Content, error) {
		out, err := composeAdmonition(r)
		if err == nil && r.Inputs[0] == second.args[0] {
			return out, stop
		}
		return out, err
	})
	if interiors != nil {
		t.Fatal("second failure leaked a partial set of interiors")
	}
	first.checkCounts(t, 1, 1)
	second.checkCounts(t, 1, 0)
	second.checkFailure(t, err, stop)
}

// A two-line frame leaves room for the heading after the lead, but not
// for the opening pair. Later paragraphs can use the next frame.
func TestAdmonitionParagraphs(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		count      int
		want       []string
	}{
		{"one", "<p>First</p>", 1, []string{"Lead", "Save & verify|First"}},
		{"two", "<p>First</p><p>Second</p>", 2, []string{"Lead", "Save & verify|First", "Second"}},
		{"four", "<p>First</p><p>Second</p><p>Third</p><p>Last</p>", 4,
			[]string{"Lead", "Save & verify|First", "Second|Third", "Last"}},
		// An empty authored block still supplies a whole argument.
		{"empty first", "<p></p><p>Second</p>", 2, []string{"Lead|Save & verify|", "Second"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			story := authoredStory{name: "warning.html", html: authoredPrefix +
				`<p>Lead</p><section data-tyse="admonition" data-title="Save &amp; verify">` + tc.body + "</section></body>"}
			a, backend := admonitionProduction(t, story)
			interiors, err := a.bind(t, t.Context(), 4, composeAdmonition)
			if err != nil || len(interiors) != 1 || len(a.occurrences[0].args) != tc.count || backend.preflights != 1 {
				t.Fatalf("expected one binding for %d paragraphs: %v", tc.count, err)
			}
			a.occurrences[0].checkCounts(t, 1, 1)
			cfg := authoredPageConfig(t, a.run, authoredFrame{412, 60}, interiors)
			var got []string
			for _, page := range selectAuthoredPages(t, cfg).Pages() {
				var text []string
				for _, frag := range page.Page().Frames()[0].Fragments() {
					for _, part := range frag.Paragraphs() {
						g, ok := a.run.prepared.Input(part.Group)
						if !ok || !part.Complete {
							t.Fatal("expected a complete prepared paragraph")
						}
						text = append(text, g.Text)
					}
				}
				got = append(got, strings.Join(text, "|"))
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("page texts %q, want %q", got, tc.want)
			}
		})
	}
}
