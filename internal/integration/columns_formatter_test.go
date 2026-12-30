package integration_test

import (
	"fmt"
	"math"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

// TwoColumns places two auto-width blocks side by side, aligned at the top.
// The same value can serve any number of independent width trials.
type TwoColumns struct{ Gap float32 }

// AdaptiveColumns stacks the blocks below 320 CSS pixels and delegates
// wider offers to TwoColumns. The gap follows the direction of placement.
type AdaptiveColumns struct{ Gap float32 }

// equalColumns supplies the marker's gap when staging each binding.
func equalColumns(gap float32) compose.ContainerFormatter {
	return TwoColumns{Gap: gap}
}

var (
	_ compose.ContainerFormatter = TwoColumns{}
	_ compose.IntrinsicFormatter = TwoColumns{}
	_ compose.ContainerFormatter = AdaptiveColumns{}
	_ compose.IntrinsicFormatter = AdaptiveColumns{}

	errColumnWidth = fmt.Errorf("columns cannot fill the offered width exactly: %w", compose.ErrInvalidExtensionOutput)
)

func checkColumnInputs(items []compose.Content, width, gap float32) error {
	if len(items) != 2 {
		return fmt.Errorf("columns require two items, got %d: %w", len(items), compose.ErrInvalidContent)
	}
	if !(gap >= 0 && gap <= math.MaxFloat32 && width >= 0 && width <= math.MaxFloat32) {
		return fmt.Errorf("invalid width %g or column gap %g: %w", width, gap, compose.ErrInvalidRequest)
	}
	return nil
}

// The offer resolves the children's CSS dimensions. The widest minimum
// and the widest maximum can come from different items.
func columnRequirements(r compose.MeasureRequest, gap float32) (layout.IntrinsicWidths, error) {
	if err := checkColumnInputs(r.Items, r.Width, gap); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	var bounds layout.IntrinsicWidths
	for i, item := range r.Items {
		child, err := r.Services.Intrinsic(item, compose.IntrinsicRequest{Width: r.Width})
		if err != nil {
			return layout.IntrinsicWidths{}, fmt.Errorf("measure column %d: %w", i, err)
		}
		bounds.MinContent = max(bounds.MinContent, child.MinContent)
		bounds.MaxContent = max(bounds.MaxContent, child.MaxContent)
	}
	return bounds, nil
}

// Round 2*track + gap outward. Subtracting the larger operand from the
// rounded sum is exact for a finite sum of nonnegative operands. This
// also detects a positive gap too small to affect a float64 sum.
func equalColumnsWidth(track, gap float32) float32 {
	tracks := 2 * track
	width := tracks + gap
	if width-max(tracks, gap) < min(tracks, gap) {
		width = math.Nextafter32(width, float32(math.Inf(1)))
	}
	return width
}

// Intrinsic gives each track enough space for the larger child requirement.
func (c TwoColumns) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	bounds, err := columnRequirements(r, c.Gap)
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	bounds.MinContent = equalColumnsWidth(bounds.MinContent, c.Gap)
	bounds.MaxContent = equalColumnsWidth(bounds.MaxContent, c.Gap)
	if !(0 <= bounds.MinContent && bounds.MinContent <= bounds.MaxContent && bounds.MaxContent <= math.MaxFloat32) {
		return layout.IntrinsicWidths{}, fmt.Errorf("unrepresentable column bounds: %w", compose.ErrInvalidExtensionOutput)
	}
	return bounds, nil
}

// A long word can make the finished allocation wider than the CSS block.
// Advance by the chosen width and keep the original box intact so BoxFits
// can still see the overflow.
func layoutBlockAtWidth(services compose.LayoutServices, item compose.Content, width float32) (compose.Box, error) {
	child, err := services.Layout(item, compose.LayoutRequest{Width: width})
	if err != nil {
		return compose.Box{}, err
	}
	info, ok := child.Info()
	if !ok {
		return compose.Box{}, compose.ErrInvalidExtensionOutput
	}
	if info.Width == width {
		return child, nil
	}
	return compose.Compose(compose.CompositionSpec{
		Width: width, Height: info.Height, Children: []compose.Placement{{Box: child}},
	})
}

// Both columns arrangements give the two intact blocks equal widths.
func layoutColumnChildren(r compose.ComposeRequest, track, gap float32) ([2]compose.Box, error) {
	if err := checkColumnInputs(r.Items, r.ContentWidth, gap); err != nil {
		return [2]compose.Box{}, err
	}
	if !(track > 0 && track <= math.MaxFloat32) {
		return [2]compose.Box{}, fmt.Errorf("no positive tracks at width %g with gap %g: %w", r.ContentWidth, gap, compose.ErrInvalidRequest)
	}
	var children [2]compose.Box
	for i, item := range r.Items {
		child, err := layoutBlockAtWidth(r.Services, item, track)
		if err != nil {
			return [2]compose.Box{}, fmt.Errorf("lay out column %d: %w", i, err)
		}
		children[i] = child
	}
	return children, nil
}

// Compose lays out each child once at the final track width. HBox retains
// descendant overflow, even when the row allocation exactly fills the offer.
func (c TwoColumns) Compose(r compose.ComposeRequest) (compose.Box, error) {
	track := (r.ContentWidth - c.Gap) / 2
	children, err := layoutColumnChildren(r, track, c.Gap)
	if err != nil {
		return compose.Box{}, err
	}
	gap, err := compose.HSpace(c.Gap)
	if err != nil {
		return compose.Box{}, err
	}
	row, err := compose.HBox(children[0], gap, children[1])
	if err != nil {
		return compose.Box{}, err
	}
	if info, _ := row.Info(); info.Width != r.ContentWidth {
		return compose.Box{}, fmt.Errorf("%w: packed %g, offered %g", errColumnWidth, info.Width, r.ContentWidth)
	}
	return row, nil
}

// Each request selects its own arrangement using only the current offer.
func (AdaptiveColumns) stacks(width float32) bool { return width < 320 }

// Intrinsic excludes the vertical gap from the stack's width requirements.
func (c AdaptiveColumns) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	if !c.stacks(r.Width) {
		return TwoColumns{Gap: c.Gap}.Intrinsic(r)
	}
	return columnRequirements(r, c.Gap)
}

// Compose gives both stacked children the full width in source order.
func (c AdaptiveColumns) Compose(r compose.ComposeRequest) (compose.Box, error) {
	if !c.stacks(r.ContentWidth) {
		return TwoColumns{Gap: c.Gap}.Compose(r)
	}
	children, err := layoutColumnChildren(r, r.ContentWidth, c.Gap)
	if err != nil {
		return compose.Box{}, err
	}
	gap, err := compose.VSpace(c.Gap)
	if err != nil {
		return compose.Box{}, err
	}
	return compose.VBox(children[0], gap, children[1])
}
