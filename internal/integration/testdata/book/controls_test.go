package book

import (
	"errors"
	"fmt"
	"testing"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// These controls exercise compose directly, independently of loadBook,
// declaration and binding. Only these tests extract a host by hand.
func prepareControl(t *testing.T, attr string) (section, pagelayout.PaginationConfig) {
	t.Helper()
	doc, err := content.Load(source(sectionHTML(attr)), content.LoadOptions{SourceName: "book.html"})
	check(t, err)
	plan, err := pagelayout.Plan(doc)
	check(t, err)
	cfg := prepare(t, plan)
	s, err := readSection(cfg.Prepared)
	check(t, err)
	return s, cfg
}

type section struct {
	source content.SourceInfo
	host   compose.Content
	blocks []compose.Content
}

// Each sample has one section in the body. Extract all the children
// through the same host handle that will receive the binding.
func readSection(p *content.PreparedSnapshot) (section, error) {
	doc := p.Document()
	body, err := p.Children(doc.Residual().Root, content.FitContinuation{})
	if err != nil {
		return section{}, err
	}
	if len(body) != 1 {
		return section{}, fmt.Errorf("expected a single section")
	}
	box := body[0].Box
	info, _ := box.Info()
	src, ok := doc.NodeSource(info.Source.NodeID)
	if !ok || src.Name != "section" {
		return section{}, fmt.Errorf("%s: expected a section", info.Source.Path)
	}
	host, err := compose.NewContent(p, box)
	if err != nil {
		return section{}, err
	}
	items, err := host.Items()
	if err != nil {
		return section{}, err
	}
	if len(items) != 3 {
		return section{}, fmt.Errorf("%s: expected three paragraphs", src.Source.Path)
	}
	s := section{source: src, host: host}
	for _, item := range items {
		child, _ := item.Info()
		box, _ := child.Box.Info()
		node, ok := doc.NodeSource(box.Source.NodeID)
		if !ok || child.Kind != compose.BlockItem || node.Parent != src.Source.NodeID || node.Name != "p" {
			return section{}, fmt.Errorf("%s: expected a direct paragraph", src.Source.Path)
		}
		block, err := item.Content()
		if err != nil {
			return section{}, err
		}
		s.blocks = append(s.blocks, block)
	}
	return s, nil
}

func TestInset(t *testing.T) {
	insetCases(t, controlInset)
}

func controlInset(t *testing.T, attr string, wantX, edgeLines float32) {
	t.Helper()
	s, cfg := prepareControl(t, attr)
	value, ok := insetAttribute(s.source)
	if !ok {
		t.Fatal("missing data-inset")
	}
	left, err := parseInset(value)
	check(t, err)
	panel, err := compose.NewContainer("inset", s.blocks...)
	check(t, err)
	in, err := panel.BindInterior(s.host)
	check(t, err)
	exec, err := compose.NewExecution(compose.ExecutionConfig{
		Formatters: []compose.FormatterBinding{{Container: panel, Callback: insetStack{left: left, end: len(s.blocks)}}},
	})
	check(t, err)
	t.Cleanup(func() { check(t, exec.Close()) })
	cfg.Interiors, cfg.Containers = []content.PreparedInterior{in}, exec

	checkInset(t, cfg, wantX, edgeLines)
}

func TestChapterOpening(t *testing.T) {
	s, cfg := prepareControl(t, "")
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

	cfg.Interiors = []content.PreparedInterior{in}
	checkChapter(t, cfg, nil)
}
