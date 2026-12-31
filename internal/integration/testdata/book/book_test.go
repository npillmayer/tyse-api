package book

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/tyse-api/extensions"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func sectionHTML(attr string) string {
	return `<section ` + attr + `><p>Birch</p><p>Beneath the alder</p><p>Willow</p></section>`
}

func source(body string) *strings.Reader {
	return strings.NewReader(`<style>body,p{margin:0;font-size:20px;hyphens:none}</style><body>` + body + "</body>")
}

// The application selects its font, prepares once and supplies its page frames.
func prepare(t *testing.T, plan *pagelayout.SpanPlan, prefixes ...content.ParagraphPrefix) pagelayout.PaginationConfig {
	t.Helper()
	fonts := glyphot.Services{}
	face, err := fonts.Load(t.Context(), "regular.ttf", nil)
	check(t, err)
	mapper, err := glyphing.NewStyleMapper(glyphing.SelectedFonts{
		Default: face.Resource.ID(), Size: 15 * dimen.BP, Faces: []glyphing.FaceEntry{face},
	}, fonts)
	check(t, err)
	backend, err := prep.New(prep.Config{Resolver: mapper, NewShaper: func() (contracts.StreamingShaper, error) {
		return glyphot.NewStream(32)
	}})
	check(t, err)
	p, session, err := content.PrepareWithPrefixes(plan.Document(), backend, prefixes...)
	check(t, err)
	t.Cleanup(func() { check(t, session.Close()) })

	const sheets = `<style>
	.sheet {width:340px; height:220px}
	.frame {position:fixed; flow-from:main; left:0; top:0; width:300px; height:30px}
	</style><body>
	<template id="wide" data-type="page"><div class="sheet">
		<div class="frame" style="height:90px"></div></div></template>
	<template id="short" data-type="page"><div class="sheet">
		<div class="frame" style="height:60px"></div></div></template>
	<template id="narrow" data-type="page"><div class="sheet">
		<div class="frame" style="width:120px;height:120px"></div></div></template>
	<template id="edge" data-type="page"><div class="sheet">
		<div class="frame" style="width:152px;height:120px"></div></div></template>
	<template id="chapter" data-type="page"><div class="sheet">
		<div class="frame"></div>
		<div class="frame" style="top:40px;height:60px"></div>
		<div class="frame" style="top:110px"></div></div></template>
	</body>`
	catalog, err := template.Load(strings.NewReader(sheets), template.LoadOptions{})
	check(t, err)
	return pagelayout.PaginationConfig{
		Plan: plan, Prepared: p, Session: session, Catalog: catalog, Fitter: prep.FittingAdapter(),
	}
}

func bindBook(t *testing.T, body string) (pagelayout.PaginationConfig, extensions.Bindings) {
	t.Helper()
	plan, calls, err := loadBook(t.Context(), source(body))
	check(t, err)
	cfg := prepare(t, plan, calls.Prefixes()...)
	b, err := calls.Bind(t.Context(), cfg.Prepared, cfg.Session, cfg.Fitter)
	check(t, err)
	t.Cleanup(func() { check(t, b.Close()) })
	cfg.Interiors, cfg.Containers = b.Interiors, b.Containers()
	return cfg, b
}

func TestServiceInset(t *testing.T) {
	insetCases(t, func(t *testing.T, attr string, left, edgeLines float32) {
		cfg, _ := bindBook(t, sectionHTML(attr))
		checkInset(t, cfg, left, edgeLines)
	})
}

func insetCases(t *testing.T, run func(*testing.T, string, float32, float32)) {
	t.Helper()
	// At 152 px, the middle paragraph fits in 148 px but wraps in 140 px.
	t.Run("12px", func(t *testing.T) { run(t, `data-inset="12"`, 12, 4) })
	t.Run("4px", func(t *testing.T) { run(t, `data-inset="4"`, 4, 3) })
}

func checkInset(t *testing.T, cfg pagelayout.PaginationConfig, wantX, edgeLines float32) {
	t.Helper()
	// Compare with the unmodified section, independently of our formatter.
	root := cfg.Prepared.Document().Residual().Root
	plain, err := content.NewFitter(cfg.Prepared, cfg.Session, root)
	check(t, err)
	bound, err := content.NewFitterWithInteriors(cfg.Prepared, cfg.Session, root, cfg.Interiors...)
	check(t, err)
	measure := func(fitter *content.Fitter, width float32) (float32, float32) {
		t.Helper()
		w, err := fitter.MeasureIntrinsic(t.Context(), cfg.Prepared, cfg.Session,
			content.IntrinsicRequest{Width: width, Containers: cfg.Containers}, cfg.Fitter.(content.GroupMeasurer))
		check(t, err)
		return w.MinContent, w.MaxContent
	}
	for _, width := range []float32{300, 120} {
		lo, hi := measure(plain, width-wantX)
		if a, b := measure(bound, width); a != lo+wantX || b != hi+wantX {
			t.Fatalf("width %g: measured [%g,%g], expected [%g,%g]", width, a, b, lo+wantX, hi+wantX)
		}
	}

	run, err := pagelayout.NewPagination(cfg)
	check(t, err)
	start := run.InitialState()
	// Try the same original content in each frame. A short frame cannot
	// consume just the first two blocks of an indivisible stack.
	for _, trial := range []struct {
		id           string
		width, lines float32
	}{
		{"wide", 300, 3}, {"short", 300, 0}, {"narrow", 120, 4}, {"edge", 152, edgeLines},
	} {
		result, err := run.PageAttempt(t.Context(), start, trial.id)
		check(t, err)
		c := result.Candidate()
		if trial.lines == 0 {
			if result.Outcome() != pagelayout.NoFit || c != nil {
				t.Fatal("short frame accepted a partial stack")
			}
			continue
		}
		if c == nil || !c.Successor().DocumentComplete() {
			t.Fatalf("%s: expected one complete stack", trial.id)
		}
		checkStack(t, c.Page(), cfg.Prepared, 0, trial.width, trial.lines, wantX)
	}
}

// Inspect the frozen selection. The prepared paragraph owners give us an
// independent reference for the source identity of each selected child.
func checkStack(t *testing.T, page *pagelayout.Page, prepared *content.PreparedSnapshot, index int, width, lines, wantX float32) {
	t.Helper()
	groups := prepared.Groups()
	if len(groups) < 3*(index+1) {
		t.Fatalf("missing prepared paragraphs for section %d", index+1)
	}
	groups = groups[3*index : 3*(index+1)]
	fragments := page.Frames()[0].Fragments()
	if len(fragments) != 1 {
		t.Fatalf("expected one fragment, got %d", len(fragments))
	}
	hosts := fragments[0].SelectedRoot().Children()
	if len(hosts) != 1 {
		t.Fatalf("expected one selected section, got %d", len(hosts))
	}
	host, _ := hosts[0].Box().Info()
	first, _ := groups[0].Owner.Info()
	paragraph, ok := prepared.Document().NodeSource(first.Source.NodeID)
	if !ok || !prepared.Covers(hosts[0].Box()) || host.Source.NodeID != paragraph.Parent {
		t.Fatalf("selected the wrong host for section %d", index+1)
	}
	box := hosts[0].Interior()
	size, valid := box.Info()
	children := box.Children()
	const line = 29.296875 // Gentium Plus at 20 CSS px
	if !valid || size.Width != width || size.Height != lines*line || len(children) != 3 {
		t.Fatalf("unexpected stack %+v, %d children", size, len(children))
	}
	// Only the middle paragraph can wrap.
	for i, y := range []float32{0, line, (lines - 1) * line} {
		p := children[i]
		child, _ := p.Box.Info()
		frag, err := content.BoxFragment(p.Box)
		check(t, err)
		if p.X != wantX || p.Y != y || child.Width != width-wantX || frag.Root().SourceIdentity() != groups[i].Owner.SourceIdentity() {
			t.Fatalf("wrong child %d at (%g,%g), width %g", i, p.X, p.Y, child.Width)
		}
	}
	t.Logf("%g × %g, three paragraphs at x=%g", size.Width, size.Height, wantX)
}

func TestRepeatedInset(t *testing.T) {
	cfg, _ := bindBook(t, sectionHTML(`data-inset="12"`)+sectionHTML(`data-inset="4"`))
	run, err := pagelayout.NewPagination(cfg)
	check(t, err)
	if len(cfg.Prepared.Groups()) != 6 || len(cfg.Interiors) != 2 {
		t.Fatal("expected two sections of three paragraphs")
	}
	state := run.InitialState()
	for i, want := range []struct{ left, lines float32 }{{12, 4}, {4, 3}} {
		result, err := run.PageAttempt(t.Context(), state, "edge")
		check(t, err)
		c := result.Candidate()
		if c == nil || c.Successor().DocumentComplete() != (i == 1) {
			t.Fatalf("expected section %d on its own page", i+1)
		}
		checkStack(t, c.Page(), cfg.Prepared, i, 152, want.lines, want.left)
		state = c.Successor()
	}
}

// A valid inset can still be too wide for a particular frame. The same
// binding must work when the application retries with a wider template.
func TestInsetRetry(t *testing.T) {
	cfg, b := bindBook(t, sectionHTML(`data-inset="120"`))
	run, err := pagelayout.NewPagination(cfg)
	check(t, err)
	start := run.InitialState()
	failed, err := run.PageAttempt(t.Context(), start, "narrow")
	var at *extensions.CallError
	if failed.Candidate() != nil || !errors.As(b.TrialError(err), &at) || !errors.Is(at, err) ||
		at.Name != "inset" || at.Source.Path != "/html[1]/body[1]/section[1]" || !strings.Contains(err.Error(), "leaves no space") {
		t.Fatalf("expected a located formatter failure at 120 px, got %v", err)
	}
	result, err := run.PageAttempt(t.Context(), start, "wide")
	check(t, err)
	c := result.Candidate()
	if c == nil || !c.Successor().DocumentComplete() {
		t.Fatal("expected a complete stack on retry")
	}
	checkStack(t, c.Page(), cfg.Prepared, 0, 300, 3, 120)
}

func TestMalformedInset(t *testing.T) {
	_, calls, err := loadBook(t.Context(), source(sectionHTML(`data-inset="12px"`)))
	var at *extensions.CallError
	if !calls.Empty() || !errors.Is(err, strconv.ErrSyntax) || !errors.As(err, &at) || at.Name != "inset" || at.Op != "declare" ||
		at.Attribute != "data-inset" || at.Source.Path != "/html[1]/body[1]/section[1]" || !strings.Contains(err.Error(), at.Source.Path) ||
		!strings.Contains(err.Error(), `data-inset "12px"`) {
		t.Fatalf("expected a located inset error, got %v", err)
	}
}

func TestSectionMarkup(t *testing.T) {
	// The HTML vocabulary belongs to the book. Reject a missing paragraph
	// or a different element even when it would make a valid block.
	for _, body := range []string{
		`<section><p>A</p><p>B</p></section>`,
		`<section data-inset="4"><p>A</p><div>B</div><p>C</p></section>`,
	} {
		_, calls, err := loadBook(t.Context(), source(body))
		var at *extensions.CallError
		if !calls.Empty() || !errors.As(err, &at) || at.Op != "declare" || at.Attribute != "" ||
			at.Source.Path != "/html[1]/body[1]/section[1]" || !strings.Contains(err.Error(), "paragraph") {
			t.Fatalf("expected a section error for %s, got %v", body, err)
		}
	}
}

func TestBadInsetChild(t *testing.T) {
	// All three source elements are paragraphs. The second child's CSS
	// makes it impossible to supply a whole block in its slot.
	second := strings.Replace(sectionHTML(`data-inset="4"`), "<p>Beneath", `<p style="display:inline">Beneath`, 1)
	plan, calls, err := loadBook(t.Context(), source(sectionHTML(`data-inset="12"`)+second))
	check(t, err)
	cfg := prepare(t, plan, calls.Prefixes()...)
	b, err := calls.Bind(t.Context(), cfg.Prepared, cfg.Session, cfg.Fitter)
	defer func() { check(t, b.Close()) }()
	var at *extensions.CallError
	if !errors.As(err, &at) || !errors.Is(err, layout.ErrUnsupportedCapability) || at.Op != "extract" || at.Name != "inset" ||
		at.Source.Name != "book.html" || at.Source.Path != "/html[1]/body[1]/section[2]" || at.Slot != 1 ||
		b.Interiors != nil || b.Containers() != nil {
		t.Fatalf("expected the second section's middle slot and no partial bindings, got %v", err)
	}
	check(t, cfg.Session.Check(cfg.Prepared))
	t.Log(err)
}

func TestServiceChapterOpening(t *testing.T) {
	cfg, b := bindBook(t, sectionHTML(""))
	if len(cfg.Interiors) != 1 || cfg.Containers != nil {
		t.Fatal("expected a single producer interior")
	}
	checkChapter(t, cfg, b.Close)
}

func checkChapter(t *testing.T, cfg pagelayout.PaginationConfig, closeBindings func() error) {
	t.Helper()
	// Choose one page for each policy, then inspect the frozen paragraphs.
	page := func(bindings ...content.PreparedInterior) *pagelayout.Page {
		cfg.Interiors = bindings
		run, err := pagelayout.NewPagination(cfg)
		check(t, err)
		result, err := run.PageAttempt(t.Context(), run.InitialState(), "chapter")
		check(t, err)
		c := result.Candidate()
		if c == nil || !c.Successor().DocumentComplete() {
			t.Fatal("expected a complete chapter")
		}
		return c.Page()
	}
	interiors := cfg.Interiors
	plain, kept := page(), page(interiors...)
	if closeBindings != nil {
		check(t, closeBindings())
	}
	check(t, cfg.Session.Close())
	for _, tc := range []struct {
		page *pagelayout.Page
		want []string
	}{
		{plain, []string{"Birch", "Beneath the alder|Willow", ""}},
		{kept, []string{"", "Birch|Beneath the alder", "Willow"}},
	} {
		var got []string
		for _, frame := range tc.page.Frames() {
			var texts []string
			for _, fragment := range frame.Fragments() {
				for _, part := range fragment.Paragraphs() {
					input, ok := cfg.Prepared.Input(part.Group)
					if !ok || !part.Complete || input.Generated.Valid() {
						t.Fatal("expected whole authored paragraphs")
					}
					texts = append(texts, input.Text)
				}
			}
			got = append(got, strings.Join(texts, "|"))
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("frame texts %q, want %q", got, tc.want)
		}
		t.Logf("frame texts %q", got)
	}
}
