package book

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// The application selects its font, prepares once and supplies its page frames.
func prepare(t *testing.T, attr string) (section, pagelayout.PaginationConfig) {
	t.Helper()
	source := `<style>body,p{margin:0;font-size:20px;hyphens:none}</style><body>
		<section ` + attr + `><p>Birch</p><p>Beneath the alder</p><p>Willow</p></section></body>`
	doc, err := content.Load(strings.NewReader(source), content.LoadOptions{SourceName: "book.html"})
	check(t, err)
	plan, err := pagelayout.Plan(doc)
	check(t, err)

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
	p, session, err := content.Prepare(doc, backend)
	check(t, err)
	t.Cleanup(func() { check(t, session.Close()) })
	s, err := readSection(p)
	check(t, err)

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
	return s, pagelayout.PaginationConfig{
		Plan: plan, Prepared: p, Session: session, Catalog: catalog, Fitter: prep.FittingAdapter(),
	}
}

func TestInset(t *testing.T) {
	// At 152 px, the middle paragraph fits in 148 px but wraps in 140 px.
	t.Run("12px", func(t *testing.T) { checkInset(t, `data-inset="12"`, 12, 4) })
	t.Run("4px", func(t *testing.T) { checkInset(t, `data-inset="4"`, 4, 3) })
}

func checkInset(t *testing.T, attr string, wantX, edgeLines float32) {
	s, cfg := prepare(t, attr)
	stack, err := s.inset()
	check(t, err)
	panel, err := compose.NewContainer("inset", s.blocks...)
	check(t, err)
	in, err := panel.BindInterior(s.host)
	check(t, err)
	exec, err := compose.NewExecution(compose.ExecutionConfig{
		Formatters: []compose.FormatterBinding{{Container: panel, Callback: stack}},
	})
	check(t, err)
	t.Cleanup(func() { check(t, exec.Close()) })
	cfg.Interiors, cfg.Containers = []content.PreparedInterior{in}, exec

	// Compare with the unmodified section, independently of our formatter.
	root := cfg.Prepared.Document().Residual().Root
	plain, err := content.NewFitter(cfg.Prepared, cfg.Session, root)
	check(t, err)
	bound, err := content.NewFitterWithInteriors(cfg.Prepared, cfg.Session, root, in)
	check(t, err)
	measure := func(fitter *content.Fitter, width float32) (float32, float32) {
		t.Helper()
		w, err := fitter.MeasureIntrinsic(t.Context(), cfg.Prepared, cfg.Session,
			content.IntrinsicRequest{Width: width, Containers: exec}, cfg.Fitter.(content.GroupMeasurer))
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
		host, _ := s.host.Info()
		fragments := c.Page().Frames()[0].Fragments()
		if len(fragments) != 1 {
			t.Fatalf("%s: expected one fragment, got %d", trial.id, len(fragments))
		}
		selected, ok := fragments[0].Selected(host.Root)
		box := selected.Interior()
		size, valid := box.Info()
		children := box.Children()
		const line = 29.296875 // Gentium Plus at 20 CSS px
		if !ok || !valid || size.Width != trial.width || size.Height != trial.lines*line || len(children) != 3 {
			t.Fatalf("%s: unexpected stack %+v, %d children", trial.id, size, len(children))
		}
		// Only the middle paragraph can wrap.
		for i, y := range []float32{0, line, (trial.lines - 1) * line} {
			p := children[i]
			child, _ := p.Box.Info()
			frag, err := content.BoxFragment(p.Box)
			check(t, err)
			src, _ := s.blocks[i].Info()
			if p.X != wantX || p.Y != y || child.Width != trial.width-wantX || frag.Root().SourceIdentity() != src.Root.SourceIdentity() {
				t.Fatalf("%s: wrong child %d at (%g,%g), width %g", trial.id, i, p.X, p.Y, child.Width)
			}
		}
		t.Logf("%s: %g × %g, three paragraphs at x=%g", trial.id, size.Width, size.Height, wantX)
	}
}

func TestMalformedInset(t *testing.T) {
	s, _ := prepare(t, `data-inset="12px"`)
	_, err := s.inset()
	if !errors.Is(err, strconv.ErrSyntax) || !strings.Contains(err.Error(), s.source.Source.Path) ||
		!strings.Contains(err.Error(), `data-inset "12px"`) {
		t.Fatalf("expected a located inset error, got %v", err)
	}
}

func TestChapterOpening(t *testing.T) {
	s, cfg := prepare(t, "")
	producer, err := compose.NewProducer("chapter", s.blocks, nil)
	check(t, err)
	service, err := compose.NewLayoutService(cfg.Prepared, cfg.Session, cfg.Fitter)
	check(t, err)
	exec, err := compose.NewExecution(compose.ExecutionConfig{
		Services:  []*compose.LayoutService{service},
		Producers: []compose.ProducerBinding{{Producer: producer, Callback: compose.ProducerFunc(keepOpening)}},
	})
	if err != nil {
		t.Fatal(errors.Join(err, service.Close()))
	}
	in, err := exec.ProduceInterior(t.Context(), s.host, producer)
	check(t, errors.Join(err, exec.Close(), service.Close()))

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
	plain, kept := page(), page(in)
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
