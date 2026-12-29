package integration_test

import (
	"fmt"
	"math"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

// LabelledBlock places a natural-width label beside its description when
// the label takes at most a third of the offer and the description fits.
// Otherwise the gap separates two full-width blocks vertically.
type LabelledBlock struct{ Gap float32 }

var (
	_ compose.IntrinsicFormatter = LabelledBlock{}
	_ compose.ContainerFormatter = LabelledBlock{}
)

type labelledOffer struct{ width, gap float32 }

type labelledPlan struct {
	row                          bool
	labelWidth, descriptionWidth float32
	bounds                       layout.IntrinsicWidths
}

// Validate the request before measuring either child. This formatter accepts
// a zero containing width for measurement and requires positive layout widths.
func (b LabelledBlock) offer(width float32, forLayout bool) (labelledOffer, error) {
	if !(b.Gap >= 0 && b.Gap <= math.MaxFloat32) {
		return labelledOffer{}, fmt.Errorf("invalid labelled block gap %g: %w", b.Gap, compose.ErrInvalidRequest)
	}
	if !(width >= 0 && width <= math.MaxFloat32) || (forLayout && width == 0) {
		return labelledOffer{}, fmt.Errorf("invalid labelled block width %g: %w", width, compose.ErrInvalidRequest)
	}
	return labelledOffer{width, b.Gap}, nil
}

// decide uses only this offer and its two child measurements. The one-third
// limit chooses the arrangement. It adds nothing to the row's intrinsic width.
func (o labelledOffer) decide(label, description layout.IntrinsicWidths) (labelledPlan, error) {
	for i, w := range []layout.IntrinsicWidths{label, description} {
		if !(0 <= w.MinContent && w.MinContent <= w.MaxContent && w.MaxContent <= math.MaxFloat32) {
			return labelledPlan{}, fmt.Errorf("invalid widths for child %d: %+v: %w", i, w, compose.ErrInvalidExtensionOutput)
		}
	}

	natural := label.MaxContent
	remaining := o.remaining(natural)
	if natural > 0 && 3*float64(natural) <= float64(o.width) &&
		remaining > 0 && remaining >= description.MinContent {
		// Even the narrowest row reserves the label's whole natural width.
		bounds := layout.IntrinsicWidths{
			MinContent: labelledRowWidth(natural, o.gap, description.MinContent),
			MaxContent: labelledRowWidth(natural, o.gap, description.MaxContent),
		}
		if bounds.MaxContent > math.MaxFloat32 {
			return labelledPlan{}, fmt.Errorf("unrepresentable labelled row: %w", compose.ErrInvalidExtensionOutput)
		}
		return labelledPlan{
			row: true, labelWidth: natural, descriptionWidth: remaining, bounds: bounds,
		}, nil
	}

	return labelledPlan{
		labelWidth: o.width, descriptionWidth: o.width,
		bounds: layout.IntrinsicWidths{
			MinContent: max(label.MinContent, description.MinContent),
			MaxContent: max(label.MaxContent, description.MaxContent),
		},
	}, nil
}

// Subtract the larger advance first to preserve a small remainder. Round
// inward so the comparison with the description's minimum cannot admit a
// row that is fractionally too wide.
func (o labelledOffer) remaining(label float32) float32 {
	large, small := max(label, o.gap), min(label, o.gap)
	width := float32(max(0, float64(o.width)-float64(large)-float64(small)))
	if width > 0 && labelledRowWidth(label, o.gap, width) > o.width {
		width = math.Nextafter32(width, 0)
	}
	return width
}

// Round the complete sum outward once. Subtract the two largest terms
// from the candidate to detect even a gap too small to affect a float64 sum.
func labelledRowWidth(label, gap, description float32) float32 {
	terms := [...]float64{float64(label), float64(gap), float64(description)}
	slices.Sort(terms[:])
	small, middle, large := terms[0], terms[1], terms[2]
	width := float32(large + middle + small)
	if float64(width)-large-middle < small {
		width = math.Nextafter32(width, float32(math.Inf(1)))
	}
	return width
}

// Each callback measures both children at its own offer. An earlier
// containing width can differ from the host's resolved content width.
func (b LabelledBlock) plan(items []compose.Content, services compose.MeasurementServices, width float32, forLayout bool) (labelledPlan, error) {
	if len(items) != 2 {
		return labelledPlan{}, fmt.Errorf("labelled block requires two items, got %d: %w", len(items), compose.ErrInvalidContent)
	}
	offer, err := b.offer(width, forLayout)
	if err != nil {
		return labelledPlan{}, err
	}
	var bounds [2]layout.IntrinsicWidths
	for i, item := range items {
		bounds[i], err = services.Intrinsic(item, compose.IntrinsicRequest{Width: width})
		if err != nil {
			return labelledPlan{}, fmt.Errorf("measure labelled child %d: %w", i, err)
		}
	}
	return offer.decide(bounds[0], bounds[1])
}

// Intrinsic reports the requirements of the arrangement at this width.
func (b LabelledBlock) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	plan, err := b.plan(r.Items, r.Services, r.Width, false)
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return plan.bounds, nil
}

// Compose lays out each child once at its chosen width. The spacer follows
// the direction of the arrangement. Both boxes stay in one indivisible unit.
func (b LabelledBlock) Compose(r compose.ComposeRequest) (compose.Box, error) {
	plan, err := b.plan(r.Items, r.Services, r.ContentWidth, true)
	if err != nil {
		return compose.Box{}, err
	}
	var children [2]compose.Box
	for i, width := range [2]float32{plan.labelWidth, plan.descriptionWidth} {
		children[i], err = layoutBlockAtWidth(r.Services, r.Items[i], width)
		if err != nil {
			return compose.Box{}, fmt.Errorf("lay out labelled child %d: %w", i, err)
		}
	}
	space, pack := compose.VSpace, compose.VBox
	if plan.row {
		space, pack = compose.HSpace, compose.HBox
	}
	gap, err := space(b.Gap)
	if err != nil {
		return compose.Box{}, err
	}
	box, err := pack(children[0], gap, children[1])
	if err != nil {
		return compose.Box{}, err
	}
	// HBox rounds after each advance. Never publish a different host width.
	if info, _ := box.Info(); info.Width != r.ContentWidth {
		return compose.Box{}, fmt.Errorf("labelled block packed %g px, offered %g px: %w", info.Width, r.ContentWidth, compose.ErrInvalidExtensionOutput)
	}
	return box, nil
}
