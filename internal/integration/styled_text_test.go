package integration_test

import (
	"slices"
	"testing"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	typestyle "github.com/npillmayer/typography/style"
	"github.com/npillmayer/tyse-api/compose"
)

func TestGroupFromStyledTextServiceAndProducer(t *testing.T) {
	s := typestyle.Initial()
	accent := s
	accent.Color = "#a52244"
	text := styled.NewTextBuilder()
	if err := text.AppendString("sun", s); err != nil {
		t.Fatal(err)
	}
	if err := text.AppendString("light", accent); err != nil {
		t.Fatal(err)
	}
	req := prep.StyledTextRequest{Text: text.Text(), Owner: s, Origin: content.GeneratedOrigin{Name: "caption"}}
	input, err := prep.GroupFromStyledText(req)
	if err != nil {
		t.Fatal(err)
	}
	backend, calls := boxPreparation(t)
	var shapes []shapeCall
	calls.trace = &shapes
	service, err := compose.NewTextService(backend, prep.FittingAdapter())
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	direct, err := service.PrepareGroup(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	producer, err := compose.NewProducer("caption", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	callback := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		g, err := prep.GroupFromStyledText(req)
		if err != nil {
			return compose.Content{}, err
		}
		return r.Services.PrepareGroup(g)
	})
	execution, err := compose.NewExecution(compose.ExecutionConfig{
		TextService: service,
		Producers:   []compose.ProducerBinding{{Producer: producer, Callback: callback}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer execution.Close()
	scoped, err := execution.Produce(t.Context(), producer)
	if err != nil || scoped.Producer() != producer.Capability() {
		t.Fatal("producer did not publish its paragraph", err)
	}
	for _, paragraph := range []compose.Content{direct, scoped} {
		result, err := service.Layout(t.Context(), paragraph, compose.LayoutRequest{Width: 180})
		if err != nil || !result.Progress() || !result.Rest().Empty() {
			t.Fatal("incomplete layout", err)
		}
		f, err := prep.InspectFragment(extensionFragment(result))
		if err != nil || len(f.Groups()) != 1 {
			t.Fatal("missing paragraph", err)
		}
		got, ok := f.Group(f.Groups()[0])
		if !ok || got.Input.Generated != req.Origin || got.Input.Text != "sunlight" ||
			!slices.Equal(got.Input.Paint, input.Paint) || !slices.Equal(got.Input.Styles, input.Styles) {
			t.Fatal("prepared styles or origin changed", got.Input)
		}
	}
	if !slices.Equal(shapes, []shapeCall{{"sunlight", s.EmSize}, {"sunlight", s.EmSize}}) {
		t.Fatal("paint boundary split shaping or layout reshaped the text", shapes)
	}
	if calls.finishes != calls.factories {
		t.Fatalf("finished %d of %d shapers", calls.finishes, calls.factories)
	}
}
