package integration_test

import (
	"fmt"
	"image/color"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
)

// The extension can declare its title as soon as the application has
// observed the marker and resolved the section's text style.
func admonitionPrefix(doc content.SourceID, src content.SourceInfo) (content.ParagraphPrefix, error) {
	name, _ := authoredAttribute(src, "data-tyse")
	if name != "admonition" || src.Name != "section" {
		return content.ParagraphPrefix{}, fmt.Errorf("%s: expected a section marked data-tyse=admonition", src.Source.Path)
	}
	title, err := showcaseAttribute(src, "data-title")
	if err != nil {
		return content.ParagraphPrefix{}, err
	}
	if strings.TrimSpace(title) == "" {
		return content.ParagraphPrefix{}, fmt.Errorf("%s: expected a nonblank data-title", src.Source.Path)
	}
	if !src.HasTextStyle || src.TextStyle.WhiteSpace != "normal" {
		return content.ParagraphPrefix{}, fmt.Errorf("%s: data-title requires a resolved style with normal white space", src.Source.Path)
	}
	style := src.TextStyle
	style.Weight = 700
	return content.ParagraphPrefix{
		Document: doc, Host: src.Source,
		Text: content.TextRequest{Text: title, Style: style, Origin: content.GeneratedOrigin{Name: "admonition.title"}},
	}, nil
}

func TestAdmonitionPrefixTitle(t *testing.T) {
	for _, tc := range []struct{ attr, title string }{
		{"", ""},
		{`data-title="  "`, ""},
		{`data-title="Save &amp; verify"`, "Save & verify"},
	} {
		html := strings.Replace(authoredWarningHTML, `data-title="Warning"`, tc.attr, 1)
		_, seen, err := observeAuthored("title.html", html)
		if err != nil || len(seen.hosts) != 1 {
			t.Fatalf("expected one warning for %q: %v", tc.attr, err)
		}
		src := seen.hosts[0]
		q, err := admonitionPrefix(seen.document, src)
		if tc.title == "" {
			if err == nil || !strings.Contains(err.Error(), src.Source.Path) {
				t.Fatalf("missing title diagnostic for %q: %v", tc.attr, err)
			}
			continue
		}
		style := src.TextStyle
		style.Weight = 700
		if err != nil || q.Text.Text != tc.title || q.Text.Style != style {
			t.Fatalf("expected decoded title and inherited style: %v", err)
		}
		src.HasTextStyle = false
		if _, err := admonitionPrefix(seen.document, src); err == nil || !strings.Contains(err.Error(), src.Source.Path) {
			t.Fatalf("expected a located error for an unresolved heading style: %v", err)
		}
	}
}

func prepareShowcases(t *testing.T, story authoredStory) (authoredRun, authoredObservation, *warningPreparer) {
	t.Helper()
	doc, seen, err := observeAuthored(story.name, story.html)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	prefixes, err := seen.showcasePrefixes(doc)
	if err != nil {
		t.Fatal(err)
	}
	run := prepareAuthoredContent(t, doc, prefixes...)
	run.plan = plan
	return run, seen, run.preparer
}

func TestAdmonitionPreparedPrefix(t *testing.T) {
	story := authoredWarningStory()
	control := retainAuthoredPages(t, ordinaryAuthoredRun(t, story), story, nil)
	run, seen, m := prepareShowcases(t, story)
	p := run.prepared
	body := run.doc.Groups(run.doc.Residual().Tree)
	groups := p.Groups()
	if !run.plan.Matches(p.Document()) || m.preflights != 1 || len(m.groups) != 6 ||
		len(body) != 5 || len(groups) != 6 || !reflect.DeepEqual(groups[:5], body) {
		t.Fatal("expected the original five groups and H in one preparation of the planned source")
	}
	inspectAuthoredArguments(t, run, seen, "p", story.text[1:4])
	host := singleAuthoredHost(t, run, seen)
	heading := checkAdmonitionHeading(t, p, host)
	// Preparing H alone must leave the ordinary page program unchanged.
	selected := retainAuthoredPages(t, run, story, nil)
	for _, want := range story.layouts {
		compareAuthoredPages(t, "unbound heading", control.replay(t, want), selected.replay(t, want))
	}
	if m.preflights != 1 || len(m.groups) != 6 {
		t.Fatal("selection or delivery repeated preparation")
	}
	if text, ok := p.GeneratedText(heading.Owner); !ok || text != "Warning" {
		t.Fatal("heading unavailable after closing the document session")
	}
}

// The heading is prepared last, in its own source scope. Its decoded
// ranges address the supplied title, even when HTML text IDs overlap.
func checkAdmonitionHeading(t *testing.T, p *content.PreparedSnapshot, host authoredHost) content.GroupInput {
	t.Helper()
	groups := p.Groups()
	info, _ := host.block.Info()
	h, ok := p.Prefix(info.Root)
	if !ok || len(groups) == 0 || h.Root() != groups[len(groups)-1].Owner || h.Prepared().ID() != info.Preparation || h.Continuation().Valid() {
		t.Fatal("expected a whole heading in the body preparation")
	}
	style := host.src.TextStyle
	style.Weight = 700
	title, present := authoredAttribute(host.src, "data-title")
	g, ok := p.Input(groups[len(groups)-1].Group)
	if !present || title == "" || !ok || g.Source != host.src.Source || g.Generated.Name != "admonition.title" ||
		g.Generated.Template != info.Root.SourceIdentity() || g.Text != title ||
		g.TextStyle != style || g.TextStyle.Foreground != (color.NRGBA{0x62, 0x35, 0x08, 0xff}) {
		t.Fatal("heading lost its title, host or style", g)
	}
	id := g.Group.SourceIdentity()
	if !id.Valid() || id.Scope() == info.Root.SourceIdentity().Scope() || id.Scope() != h.Root().SourceIdentity().Scope() {
		t.Fatal("expected a separate source for the heading owner and group")
	}
	var end uint64
	for _, span := range g.TextSources {
		raw, ok := p.GeneratedText(span.Box)
		if !ok || raw != title || span.Source != (content.SourceRef{}) || span.Box.SourceIdentity().Scope() != id.Scope() ||
			span.Start != end || span.End <= span.Start || span.Range.Start != span.Start || span.Range.End != span.End ||
			span.Style.Weight != 700 || span.Style.Foreground != g.TextStyle.Foreground {
			t.Fatalf("unexpected heading source at byte %d: %+v", end, span)
		}
		end = span.End
	}
	if end != uint64(len(title)) {
		t.Fatalf("expected title coverage [0,%d), got [0,%d)", len(title), end)
	}
	return g
}
