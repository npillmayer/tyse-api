package compose

import (
	"context"
	"maps"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Producer identifies a source of prepared content and holds its copied
// parameters and inputs. Bind a callback separately with [ProducerBinding].
type Producer struct{ data *producerData }
type producerData struct {
	capability layout.Capability
	inputs     []Content
	parameters map[string]string
}

// Container holds the ordered inputs required by a bound [ContainerFormatter].
// Copies share the same identity and contain no callback or service.
type Container struct{ data *containerData }
type containerData struct {
	capability layout.Capability
	items      []Content
}

// NewProducer snapshots admitted inputs and explicit application parameters.
// Parameters are uninterpreted strings, not placeholder syntax or page context.
// Inputs must be valid and unexhausted. A prepared empty paragraph is permitted.
// A scoped sequence declaration cannot be used as a new producer input.
func NewProducer(name string, inputs []Content, parameters map[string]string) (Producer, error) {
	c, err := layout.NewCapability(name)
	if err != nil {
		return Producer{}, err
	}
	if err := validInputs(inputs); err != nil {
		return Producer{}, err
	}
	return Producer{&producerData{c, slices.Clone(inputs), maps.Clone(parameters)}}, nil
}

// NewContainer snapshots ordered required inputs without layout or callbacks.
// Every input must be valid and unexhausted, including prepared empty paragraphs.
// Use the result of [Execution.ProduceSequenceChild] to pass a sequence.
// A callback's intermediate group fails with [ErrInvalidContent].
// [Container.BindInterior] additionally requires whole inputs from the
// original host, in their original slots.
// A container with no items may produce ordinary source-less geometry.
func NewContainer(name string, items ...Content) (Container, error) {
	c, err := layout.NewCapability(name)
	if err != nil {
		return Container{}, err
	}
	if err := validInputs(items); err != nil {
		return Container{}, err
	}
	return Container{&containerData{c, slices.Clone(items)}}, nil
}

func validInputs(inputs []Content) error {
	for _, c := range inputs {
		if !c.Valid() || c.Empty() || c.data.sequence != nil {
			return ErrInvalidContent
		}
	}
	return nil
}

// Valid reports whether p was created by [NewProducer].
func (p Producer) Valid() bool { return p.data != nil }

// Capability identifies p across copies. Producers with equal names are distinct.
func (p Producer) Capability() layout.Capability {
	if !p.Valid() {
		return layout.Capability{}
	}
	return p.data.capability
}

// Valid reports whether c was created by [NewContainer].
func (c Container) Valid() bool { return c.data != nil }

// Capability identifies c across copies. Containers with equal names are distinct.
func (c Container) Capability() layout.Capability {
	if !c.Valid() {
		return layout.Capability{}
	}
	return c.data.capability
}

// ProduceRequest gives a producer independent copies of its inputs and string
// parameters. During [Execution.ProduceInterior] and
// [Execution.ProduceSequenceChild], Inputs contains only the
// authored children. Use Services synchronously, only until Produce returns.
type ProduceRequest struct {
	Context    context.Context
	Inputs     []Content
	Parameters map[string]string
	Services   PreparationServices
}

// ComposeRequest supplies copied items and their available width in CSS pixels.
// Use Services synchronously to lay out the items before returning the complete box.
type ComposeRequest struct {
	Context      context.Context
	Items        []Content
	ContentWidth float32
	Services     LayoutServices
}

// MeasureRequest supplies copied items and a containing width in CSS pixels.
// Services allows measurement only during the Intrinsic call.
type MeasureRequest struct {
	Context  context.Context
	Items    []Content
	Width    float32
	Services MeasurementServices
}

// ContentProducer returns an admitted or newly prepared Content value.
// [Execution.ProduceInterior] and [Execution.ProduceSequenceChild] require
// a sequence of the supplied blocks and the host's prepared prefix, if present.
// Production runs independently of measurement and layout.
type ContentProducer interface {
	Produce(ProduceRequest) (Content, error)
}

// ProducerFunc adapts a function to [ContentProducer].
type ProducerFunc func(ProduceRequest) (Content, error)

// Produce calls f with the current producer request.
func (f ProducerFunc) Produce(r ProduceRequest) (Content, error) { return f(r) }

// ContainerFormatter assembles child boxes without consuming input. Place
// one intact result from Services.Layout for each required item, including
// empty items. Additional spacers are allowed. The result can retain overflow.
type ContainerFormatter interface {
	Compose(ComposeRequest) (Box, error)
}

// FormatterFunc adapts a function to [ContainerFormatter].
type FormatterFunc func(ComposeRequest) (Box, error)

// Compose calls f with the current layout request.
func (f FormatterFunc) Compose(r ComposeRequest) (Box, error) { return f(r) }

// IntrinsicFormatter is optional. Its callback may measure but not lay out or
// prepare content. Missing capability is an error when measurement is requested.
type IntrinsicFormatter interface {
	Intrinsic(MeasureRequest) (layout.IntrinsicWidths, error)
}

// PreparationServices prepares paragraphs with [ExecutionConfig.TextService]
// and calls nested producers. PrepareText takes a single-style string.
// PrepareGroup preserves the source identity of a complete [content.GroupInput].
// Each call checks cancellation and charges work. All methods expire when the
// callback returns. Failure rolls back preparations made by the invocation.
// [Execution.ProduceInterior] and [Execution.ProduceSequenceChild] offer
// scoped Prefix, Sequence and Keep methods and disable paragraph preparation
// and nested production for that call.
type PreparationServices interface {
	Check() error
	PrepareText(TextRequest) (Content, error)
	PrepareGroup(content.GroupInput) (Content, error)
	Produce(Producer) (Content, error)
}

// MeasurementServices operates on exact admitted inputs and extracted scopes.
// Nested container measurements share the invocation's work/cycle checks.
// For [Container.BindInterior] only the supplied items are admitted and
// nested container calls are unsupported.
type MeasurementServices interface {
	Check() error
	Intrinsic(Content, IntrinsicRequest) (layout.IntrinsicWidths, error)
	MeasureContainer(Container, layout.ContainerRequest) (layout.IntrinsicWidths, error)
}

// LayoutServices lays out admitted inputs and composes nested containers
// without advancing any input. The services expire when Compose returns.
// For [Container.BindInterior] layout is limited to complete, supplied
// items and nested composition is unsupported.
type LayoutServices interface {
	MeasurementServices
	Layout(Content, LayoutRequest) (Box, error)
	Compose(Container, layout.ContainerRequest) (Box, error)
}

// ProducerBinding assigns a producer callback for one [Execution].
type ProducerBinding struct {
	Producer Producer
	Callback ContentProducer
}

// FormatterBinding assigns a container formatter for one [Execution].
// Implement [IntrinsicFormatter] on Callback to support measurement too.
type FormatterBinding struct {
	Container Container
	Callback  ContainerFormatter
}
