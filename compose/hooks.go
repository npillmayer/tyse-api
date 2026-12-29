package compose

import (
	"context"
	"maps"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Producer identifies a source of content and holds its copied parameters
// and inputs. The zero value is invalid. Bind a callback separately with
// [ProducerBinding].
type Producer struct{ data *producerData }
type producerData struct {
	capability layout.Capability
	inputs     []Content
	parameters map[string]string
}

// Container holds the ordered inputs required by a bound [ContainerFormatter].
// Copies share the same identity and contain no callback or service. The
// zero value is invalid.
type Container struct{ data *containerData }
type containerData struct {
	capability layout.Capability
	items      []Content
}

// NewProducer copies inputs and parameters and creates a fresh capability.
// Name must be nonblank UTF-8. Parameters are application-defined strings.
// Inputs must be valid and unexhausted. A prepared empty paragraph is permitted.
// A scoped sequence declaration cannot be used as a new producer input.
// See [ContentProducer] for the results allowed by each operation.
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

// NewContainer copies the required items in order without layout or callbacks.
// Name must be nonblank UTF-8. Each call creates a fresh capability.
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

// ProduceRequest gives a producer private copies of the input slice and
// parameter map. Changing them does not change which results are admitted.
// During [Execution.ProduceInterior] and [Execution.ProduceSequenceChild],
// Inputs contains only the authored children. Retrieve a prepared heading
// through the additional Prefix method described by [Execution.ProduceInterior].
type ProduceRequest struct {
	Context    context.Context
	Inputs     []Content
	Parameters map[string]string
	Services   PreparationServices
}

// ComposeRequest supplies a copy of the required items for one layout trial.
// ContentWidth is the available width in CSS pixels after resolving the
// host's edges. A retry may offer a different width.
type ComposeRequest struct {
	Context      context.Context
	Items        []Content
	ContentWidth float32
	Services     LayoutServices
}

// MeasureRequest supplies a copy of the required items and a definite
// containing width in CSS pixels. Width resolves source constraints and
// can differ from the eventual [ComposeRequest.ContentWidth].
type MeasureRequest struct {
	Context  context.Context
	Items    []Content
	Width    float32
	Services MeasurementServices
}

// ContentProducer supplies content independently of measurement and layout.
// [Execution.Produce] accepts a prepared input, an extracted prepared child,
// a newly prepared paragraph or the exact fixed block supplied to the callback.
// A nested producer's result also becomes an input for this call. A responsive
// formatter declaration cannot be returned. [Execution.ProduceContent]
// requires a prepared result.
//
// [Execution.ProduceInterior] and [Execution.ProduceSequenceChild] require
// a sequence of the supplied blocks and the host's prepared prefix, if present.
type ContentProducer interface {
	// Produce returns one admitted result for this request. Use Services
	// synchronously before returning. For an authored sequence, return
	// one group covering every required block in its original order.
	Produce(ProduceRequest) (Content, error)
}

// ProducerFunc adapts a function to [ContentProducer].
type ProducerFunc func(ProduceRequest) (Content, error)

// Produce calls f with the current producer request.
func (f ProducerFunc) Produce(r ProduceRequest) (Content, error) { return f(r) }

// ContainerFormatter assembles child boxes without consuming input. A
// formatter may also implement [IntrinsicFormatter] for measurement.
type ContainerFormatter interface {
	// Compose returns one complete box for this trial. Place one intact
	// result from Services.Layout for each required item, including empty
	// items. Spacers and retained overflow are allowed. A CSS host requires
	// the result's width to equal ContentWidth. Services expire on return.
	Compose(ComposeRequest) (Box, error)
}

// FormatterFunc adapts a function to [ContainerFormatter].
type FormatterFunc func(ComposeRequest) (Box, error)

// Compose calls f with the current layout request.
func (f FormatterFunc) Compose(r ComposeRequest) (Box, error) { return f(r) }

// IntrinsicFormatter provides optional measurement for a [ContainerFormatter].
// Requests without this implementation fail with [layout.ErrUnsupportedCapability].
type IntrinsicFormatter interface {
	// Intrinsic returns finite widths in CSS pixels with
	// 0 <= MinContent <= MaxContent. Only measurement is available
	// during this call. Services expire when Intrinsic returns.
	Intrinsic(MeasureRequest) (layout.IntrinsicWidths, error)
}

// PreparationServices belongs to one producer callback. Each call checks
// cancellation and charges work. The services expire when Produce returns.
// A failed call aborts production and rolls back new preparations even if
// the producer ignores the error.
//
// [Execution.ProduceInterior] and [Execution.ProduceSequenceChild] offer
// scoped Prefix, Sequence and Keep methods. During those calls paragraph
// preparation and nested production return [layout.ErrUnsupportedCapability].
type PreparationServices interface {
	// Check tests cancellation and prior failure and charges one unit
	// of shared work. Call it in long loops and return any error promptly.
	Check() error

	// PrepareText prepares a literal paragraph in one resolved style
	// using [ExecutionConfig.TextService]. The producer may return it.
	PrepareText(TextRequest) (Content, error)

	// PrepareGroup uses [ExecutionConfig.TextService] to prepare a
	// complete paragraph while retaining its source identity and styles.
	PrepareGroup(content.GroupInput) (Content, error)

	// Produce invokes another bound producer in the same execution.
	// Its result is admitted here. Reentering an active producer fails
	// with [layout.ErrExtensionCycle].
	Produce(Producer) (Content, error)
}

// MeasurementServices measures inputs during Intrinsic or Compose. Use
// the services synchronously. They expire on return. A service failure
// aborts the enclosing call even when the callback ignores the error.
type MeasurementServices interface {
	// Check tests cancellation and prior failure and charges one unit
	// of shared work. Call it in long loops and return any error promptly.
	Check() error

	// Intrinsic measures an item or a child extracted from it without
	// consuming either. For [Container.BindInterior] pass only an exact
	// item supplied to the callback.
	Intrinsic(Content, IntrinsicRequest) (layout.IntrinsicWidths, error)

	// MeasureContainer calls a bound [IntrinsicFormatter] with the same
	// work budget and cycle checks. Nested requests are unsupported
	// during an authored arrangement.
	MeasureContainer(Container, layout.ContainerRequest) (layout.IntrinsicWidths, error)
}

// LayoutServices extends [MeasurementServices] during Compose. It has
// the same lifetime and failure rules. Each trial leaves its inputs intact.
type LayoutServices interface {
	MeasurementServices

	// Layout returns a complete box for an admitted item or extracted
	// child. For [Container.BindInterior] use only the exact supplied
	// items. Keep the chosen boxes intact in the composition.
	Layout(Content, LayoutRequest) (Box, error)

	// Compose calls another bound formatter within the shared work
	// budget. Cycles fail with [layout.ErrExtensionCycle]. Authored
	// arrangements do not allow nested composition.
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
