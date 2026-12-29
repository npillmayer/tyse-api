// These tests connect the public composition and flow APIs to the typography
// preparation and paint adapters. No engine needs to import tyse-api.
package integration_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/typography/style"
	"github.com/npillmayer/tyse-api/compose"
)

// Each fixture owns one serial preparation backend. Sealing the counters
// makes an unexpected return to live font services fail immediately.
type services struct {
	sealed                                             bool
	shapes, factories, coverage, finishes, discoveries int
	trace                                              *[]shapeCall
}

func (s *services) counts() [5]int {
	return [5]int{s.shapes, s.factories, s.coverage, s.finishes, s.discoveries}
}

type boxFitter struct {
	content.GroupFitter
	sealed          bool
	calls, measures int // calls includes both fitting and measurement
}

func (f *boxFitter) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	if f.sealed {
		return layout.FitFailed, errors.New("fitting after closure")
	}
	f.calls++
	return f.GroupFitter.FitGroup(ctx, h, r, yield)
}

func (f *boxFitter) MeasureGroup(ctx context.Context, h content.GroupHandle, r content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	if f.sealed {
		return layout.IntrinsicWidths{}, errors.New("measurement after closure")
	}
	f.calls++
	f.measures++
	return f.GroupFitter.(content.GroupMeasurer).MeasureGroup(ctx, h, r)
}

type shapeCall struct {
	text string
	size dimen.DU
}

type stream struct {
	contracts.StreamingShaper
	services *services
	finished atomic.Bool
}

func (s *stream) Finish() error {
	// A caller may finish the same stream again during cleanup.
	if s.finished.CompareAndSwap(false, true) {
		s.services.finishes++
	}
	return s.StreamingShaper.Finish()
}

func (s *stream) Shape(ctx context.Context, p contracts.ShapeParams, r contracts.RuneReader, o contracts.ShapeBufferOptions) error {
	if s.services.sealed {
		return errors.New("shaping after preparation closed")
	}
	s.services.shapes++
	if trace := s.services.trace; trace != nil {
		reader := &recordingReader{RuneReader: r}
		err := s.StreamingShaper.Shape(ctx, p, reader, o)
		*trace = append(*trace, shapeCall{reader.text.String(), p.Font.EmSize()})
		return err
	}
	return s.StreamingShaper.Shape(ctx, p, r, o)
}

func (s *services) Discretionaries(word string, _ *khipu.Params) ([]khipu.HyphenationFragment, error) {
	if s.sealed || word != "\u00ad" {
		return nil, errors.New("unexpected hyphenation request")
	}
	s.discoveries++
	return []khipu.HyphenationFragment{{PreBreak: "-"}}, nil
}

func quiet() paint.Decorations {
	return paint.Decorations{Box: func(content.FitContainer, layout.Rect) error { return nil }}
}

type submission struct {
	result *render.FragmentResult
	span   render.IndexRange
	x, y   float64
}

func record(out *[]submission) func(*render.FragmentResult, render.IndexRange, float64, float64) error {
	return func(r *render.FragmentResult, s render.IndexRange, x, y float64) error {
		*out = append(*out, submission{r, s, x, y})
		return nil
	}
}

type recordingReader struct {
	contracts.RuneReader
	text strings.Builder
}

func (r *recordingReader) ReadRune() (rune, int, error) {
	c, n, err := r.RuneReader.ReadRune()
	if err == nil {
		r.text.WriteRune(c)
	}
	return c, n, err
}

func load(t *testing.T, source string) *content.Document {
	t.Helper()
	d, err := content.Load(strings.NewReader(source), content.LoadOptions{SourceName: "test.html"})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// A source service borrows its session. Tests can close both before
// replay. Cleanup also releases them when a trial fails early.
type sourceFixture struct {
	prepared *content.PreparedSnapshot
	session  *content.PreparationSession
	service  *compose.LayoutService
	whole    compose.Content
}

func prepareSource(t *testing.T, doc *content.Document, backend *prep.Backend, fitter content.GroupFitter) sourceFixture {
	t.Helper()
	p, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	service, err := compose.NewLayoutService(p, session, fitter)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { service.Close() })
	whole, err := compose.NewContent(p, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	return sourceFixture{p, session, service, whole}
}

func textService(t *testing.T, backend *prep.Backend, fitter content.GroupFitter) *compose.LayoutService {
	t.Helper()
	service, err := compose.NewTextService(backend, fitter)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { service.Close() })
	return service
}

func fitRequest(width, height float32, continuation content.FitContinuation) prep.FitRequest {
	return prep.FitRequest{FitRequest: content.FitRequest{Width: width, Height: height, Continuation: continuation}, Breaker: paragraph.FirstFit}
}

func fitted(t *testing.T, p *content.PreparedSnapshot, s *content.PreparationSession, f *content.Fitter, r prep.FitRequest) []prep.FitAlternative {
	t.Helper()
	out, err := prep.Fit(t.Context(), p, s, f, r)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func realFragmentProofs(t testing.TB, f *prep.Fragment) []*render.ParagraphProof {
	t.Helper()
	backend := renderot.New()
	var out []*render.ParagraphProof
	for _, id := range f.Groups() {
		g, _ := f.Group(id)
		paint := make([]style.PaintSpan, len(g.Input.Paint))
		for i, s := range g.Input.Paint {
			c := s.Color
			paint[i] = style.PaintSpan{Start: s.Start, End: s.End, Paint: style.Paint{Color: fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)}}
		}
		proof, err := render.BuildFragmentProof(render.FragmentInput{Fragment: g.Paragraph, Text: g.Input.Text, Paint: paint}, render.Services{Backend: backend, Identity: backend})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, proof)
	}
	return out
}

func boxPreparation(t *testing.T) (*prep.Backend, *services) {
	t.Helper()
	return fontPreparation(t, "GentiumPlus-R.ttf")
}

func fontPreparation(t *testing.T, name string) (*prep.Backend, *services) {
	t.Helper()
	expected := map[string]string{
		"GentiumPlus-R.ttf":          gentiumRegular,
		"NotoSansHebrew-Regular.ttf": "a7fa16fffb27bedb060a0866267c29e9859aeb9c21cc33f5b3aaf6eb062eca85",
	}
	face := boxTestFace(t, "../../../opentype/testdata/fonts/"+name, expected[name])
	return selectedBoxPreparation(t, glyphing.SelectedFonts{Default: face.Resource.ID(), Size: 15 * dimen.BP, Faces: []glyphing.FaceEntry{face}})
}

const (
	gentiumRegular = "fa09788adcc651d77eba7d96f8cc3a600d6484c58e3b4ff79c2b2464dbfea6f8"
	gentiumBold    = "716c4a16887550b13f40b408df5dad6c410c72a00867c5fe802a9ed483e3fb8d"
)

func gentiumPreparation(t *testing.T) (*prep.Backend, *services) {
	t.Helper()
	regular := boxTestFace(t, "../../../opentype/testdata/fonts/GentiumPlus-R.ttf", gentiumRegular)
	bold := boxTestFace(t, "../../../tytui/demo/testdata/tables/fonts/GentiumPlus-Bold.ttf", gentiumBold)
	return selectedBoxPreparation(t, glyphing.SelectedFonts{
		Default: regular.Resource.ID(), Size: 15 * dimen.BP, Faces: []glyphing.FaceEntry{regular, bold},
		Rules: []glyphing.SelectedRule{{Weight: 700, ResourceID: bold.Resource.ID()}},
	})
}

func boxTestFace(t *testing.T, path, sha string) glyphing.FaceEntry {
	t.Helper()
	face, err := (glyphot.Services{}).Load(t.Context(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if face.Resource.SHA256() != sha {
		t.Fatal("font fixture changed", path, face.Resource.SHA256())
	}
	return face
}

func selectedBoxPreparation(t *testing.T, selection glyphing.SelectedFonts) (*prep.Backend, *services) {
	t.Helper()
	svc := &services{}
	fonts := glyphot.Services{}
	mapper, err := glyphing.NewStyleMapper(selection, glyphing.CoverageFuncs{Check: fonts.CheckFace, Lookup: func(f contracts.FontFace, r rune) (uint32, error) {
		if svc.sealed {
			return 0, errors.New("coverage after closure")
		}
		svc.coverage++
		return fonts.GlyphIndex(f, r)
	}})
	if err != nil {
		t.Fatal(err)
	}
	backend, err := prep.New(prep.Config{Resolver: mapper, Hyphenator: svc, NewShaper: func() (contracts.StreamingShaper, error) {
		if svc.sealed {
			return nil, errors.New("shaper after closure")
		}
		svc.factories++
		s, err := glyphot.NewStream(32)
		if err != nil {
			return nil, err
		}
		return &stream{StreamingShaper: s, services: svc}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return backend, svc
}
