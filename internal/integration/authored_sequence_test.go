package integration_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/tyse-api/compose"
)

// The occurrence owns one extraction. Even identical markers get distinct
// producer capabilities and separate counts for entries and accepted results.
type authoredProducer struct {
	host            authoredHost
	args            []compose.Content
	producer        compose.Producer
	calls, accepted int
}

type authoredProduction struct {
	run         authoredRun
	occurrences []authoredProducer
}

func observeWarnings(t *testing.T, name, markup string) (authoredRun, authoredObservation) {
	t.Helper()
	doc, seen, err := observeAuthored(name, markup)
	if err != nil {
		t.Fatal(err)
	}
	return prepareAuthored(t, doc), seen
}

func newAuthoredProduction(run authoredRun, seen authoredObservation) (authoredProduction, error) {
	if len(seen.hosts) == 0 {
		return authoredProduction{}, errors.New("no observed warnings")
	}
	occurrences := make([]authoredProducer, len(seen.hosts))
	for i := range seen.hosts {
		host, err := seen.preparedHost(run, i)
		if err != nil {
			return authoredProduction{}, err
		}
		args, err := host.arguments()
		if err != nil {
			return authoredProduction{}, err
		}
		occurrences[i], err = newAuthoredProducer(host, args)
		if err != nil {
			return authoredProduction{}, err
		}
	}
	return authoredProduction{run, occurrences}, nil
}

// The direct compose controls exercise producer parameters and work limits.
// In the showcase client the prepared prefix carries the title on its own.
func newAuthoredProducer(host authoredHost, args []compose.Content) (authoredProducer, error) {
	name, ok := authoredAttribute(host.src, "data-tyse")
	title, hasTitle := authoredAttribute(host.src, "data-title")
	if !ok || name != "admonition" || !hasTitle {
		return authoredProducer{}, fmt.Errorf("%s: expected a marked warning with a title", host.src.Source.Path)
	}
	p, err := compose.NewProducer(name, args, map[string]string{"title": title})
	if err != nil {
		return authoredProducer{}, err
	}
	return authoredProducer{host: host, args: args, producer: p}, nil
}

func warningProduction(t *testing.T, story authoredStory) authoredProduction {
	t.Helper()
	run, seen := observeWarnings(t, story.name, story.html)
	checkAuthoredParagraphs(t, run, story.text)
	production, err := newAuthoredProduction(run, seen)
	if err != nil || len(production.occurrences) != 1 {
		t.Fatalf("expected one warning producer: %v", err)
	}
	return production
}

type authoredSequenceBuilder interface {
	Sequence(...compose.Content) (compose.Content, error)
}

func (p *authoredProducer) binding(t *testing.T, callback compose.ProducerFunc) compose.ProducerBinding {
	title, _ := authoredAttribute(p.host.src, "data-title")
	checked := func(r compose.ProduceRequest) (compose.Content, error) {
		p.calls++
		if len(r.Parameters) != 1 || r.Parameters["title"] != title || !slices.Equal(r.Inputs, p.args) {
			t.Fatalf("%s: expected the title and exact issued arguments in order", p.host.src.Source.Path)
		}
		if _, ok := r.Services.(authoredSequenceBuilder); !ok {
			t.Fatal("missing sequence service")
		}
		return callback(r)
	}
	return compose.ProducerBinding{Producer: p.producer, Callback: compose.ProducerFunc(checked)}
}

// Stage one result per observed marker. A later failure discards the entire
// set. Only the document session and the checked bindings cross into pagination.
func (a authoredProduction) bind(t *testing.T, ctx context.Context, maxWork uint64, callback compose.ProducerFunc) ([]content.PreparedInterior, error) {
	t.Helper()
	before := a.run.calls.counts()
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	defer func() {
		if err := a.run.session.Check(a.run.prepared); err != nil {
			t.Errorf("document preparation unavailable after production: %v", err)
		}
		if after := a.run.calls.counts(); after != before {
			t.Errorf("typography calls changed during production: %v to %v", before, after)
		}
		if fitter.calls != 0 {
			t.Errorf("production made %d measurement or fitting calls", fitter.calls)
		}
	}()
	service, err := compose.NewLayoutService(a.run.prepared, a.run.session, fitter)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := service.Close(); err != nil {
			t.Errorf("close borrowed layout service: %v", err)
		}
	}()
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{service}, MaxWork: maxWork}
	for i := range a.occurrences {
		cfg.Producers = append(cfg.Producers, a.occurrences[i].binding(t, callback))
	}
	execution, err := compose.NewExecution(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := execution.Close(); err != nil {
			t.Errorf("close producer execution: %v", err)
		}
	}()
	staged := make([]content.PreparedInterior, len(a.occurrences))
	for i := range a.occurrences {
		p := &a.occurrences[i]
		in, err := execution.ProduceInterior(ctx, p.host.block, p.producer)
		if err != nil {
			if in.Valid() {
				t.Fatal("failed producer published an interior")
			}
			return nil, err
		}
		if !in.Valid() {
			t.Fatalf("%s: missing interior", p.host.src.Source.Path)
		}
		p.accepted++
		staged[i] = in
	}
	return staged, nil
}

// Never pass an absent or partial set to the paginator. An empty slice would
// silently select ordinary HTML and produce the same reference pages.
func (a authoredProduction) selectWarning(t *testing.T, story authoredStory, callback compose.ProducerFunc) (authoredSelection, error) {
	t.Helper()
	interiors, err := a.bind(t, t.Context(), 0, callback)
	if err != nil {
		if interiors != nil {
			t.Fatal("producer failure leaked a partial set of interiors")
		}
		return authoredSelection{}, err
	}
	if len(interiors) == 0 || len(interiors) != len(a.occurrences) {
		t.Fatal("incomplete set of interiors")
	}
	for i := range a.occurrences {
		a.occurrences[i].checkCounts(t, 1, 1)
	}
	return retainAuthoredPages(t, a.run, story, interiors), nil
}

func TestAuthoredSequence(t *testing.T) {
	story := authoredWarningStory()
	refs := authoredReferences(t, story)
	for _, shape := range []string{"flat", "left", "right"} {
		t.Run(shape, func(t *testing.T) {
			a := warningProduction(t, story)
			retained, err := a.selectWarning(t, story, func(r compose.ProduceRequest) (compose.Content, error) {
				checkAuthoredArgumentParagraphs(t, a.run, r.Inputs, story.element, story.text[1:4])
				s := r.Services.(authoredSequenceBuilder)
				p1, p2, p3 := r.Inputs[0], r.Inputs[1], r.Inputs[2]
				switch shape {
				case "left":
					left, err := s.Sequence(p1, p2)
					if err != nil {
						return compose.Content{}, err
					}
					return s.Sequence(left, p3)
				case "right":
					right, err := s.Sequence(p2, p3)
					if err != nil {
						return compose.Content{}, err
					}
					return s.Sequence(p1, right)
				default:
					return s.Sequence(r.Inputs...)
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			p := &a.occurrences[0]
			p.checkCounts(t, 1, 1)
			for _, ref := range refs {
				t.Run(fmt.Sprintf("%dpx", ref.size.width), func(t *testing.T) {
					got := retained.replay(t, ref.authoredLayout)
					compareAuthoredPages(t, "sequence vs ordinary HTML", ref.ordinary, got)
					compareAuthoredPages(t, "sequence vs inspected arguments", ref.inspected, got)
					p.checkCounts(t, 1, 1)
					t.Logf("%d pages, %d producer call, %d accepted interior", len(got), p.calls, p.accepted)
				})
			}
		})
	}
}

func (p *authoredProducer) checkCounts(t *testing.T, calls, accepted int) {
	t.Helper()
	if p.calls != calls || p.accepted != accepted {
		t.Fatalf("%s: got %d calls and %d acceptances, want %d and %d", p.host.src.Source.Path, p.calls, p.accepted, calls, accepted)
	}
}

func (p *authoredProducer) checkFailure(t *testing.T, err, want error) {
	t.Helper()
	var failure *layout.ExtensionError
	var location *compose.Error
	info, _ := p.host.block.Info()
	if !errors.Is(err, want) ||
		!errors.As(err, &failure) || failure.Capability != p.producer.Capability() ||
		!errors.As(err, &location) || location.Root != info.Root {
		t.Fatalf("%s: expected a located %v, got %v", p.host.src.Source.Path, want, err)
	}
}

func TestAuthoredSequenceProducerFailure(t *testing.T) {
	story := authoredWarningStory()
	a := warningProduction(t, story)
	stop := errors.New("stop before pagination")
	out, err := a.selectWarning(t, story, func(r compose.ProduceRequest) (compose.Content, error) {
		checkAuthoredArgumentParagraphs(t, a.run, r.Inputs, story.element, story.text[1:4])
		return compose.Content{}, stop
	})
	if out.sequences != nil || a.run.calls.sealed {
		t.Fatal("producer failure reached page selection")
	}
	a.occurrences[0].checkCounts(t, 1, 0)
	a.occurrences[0].checkFailure(t, err, stop)
}

func flatWarning(r compose.ProduceRequest) (compose.Content, error) {
	return r.Services.(authoredSequenceBuilder).Sequence(r.Inputs...)
}

func TestAuthoredSequenceForeignPreparation(t *testing.T) {
	story := authoredWarningStory()
	story.layouts = append(story.layouts, flatOpeningLayouts()...)
	a := warningProduction(t, story)
	interiors, err := a.bind(t, t.Context(), 0, flatWarning)
	if err != nil || len(interiors) != 1 {
		t.Fatalf("binding failed: %v", err)
	}
	// The same document and plan with a second valid preparation must
	// fail through the very configuration path used by the comparison.
	other := prepareAuthoredContent(t, a.run.doc)
	other.plan = a.run.plan
	for _, trial := range story.layouts {
		cfg := authoredPageConfig(t, other, trial.size, interiors)
		if r, err := pagelayout.NewPagination(cfg); r != nil || !errors.Is(err, pagelayout.ErrInvalidRequest) || !errors.Is(err, content.ErrInvalidPreparation) {
			t.Fatalf("%+v: foreign binding dropped or accepted: %v", trial.size, err)
		}
	}
	a.occurrences[0].checkCounts(t, 1, 1)
}
