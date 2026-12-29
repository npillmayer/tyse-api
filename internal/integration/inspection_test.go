package integration_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/tyse-api/compose"
)

func extensionFragment(s compose.Selection) *content.FitFragment {
	if !s.Box().Valid() {
		return nil
	}
	f, err := content.BoxFragment(s.Box())
	if err != nil {
		panic(err)
	}
	return f
}

func inspectSelection(t *testing.T, s compose.Selection) *prep.Fragment {
	t.Helper()
	f, err := prep.InspectFragment(extensionFragment(s))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func extensionGeometry(f *content.FitFragment) map[layout.BoxSourceRef]layout.LayoutGeometry {
	out := make(map[layout.BoxSourceRef]layout.LayoutGeometry)
	for box, g := range f.Geometry() {
		out[box.SourceIdentity()] = g
	}
	return out
}

func sameExtensionCoverage(a, b []prep.FragmentSource) bool {
	if len(a) != len(b) {
		return false
	}
	a, b = slices.Clone(a), slices.Clone(b)
	for i := range a {
		if a[i].Box.SourceIdentity() != b[i].Box.SourceIdentity() {
			return false
		}
		a[i].Box, b[i].Box = content.Box{}, content.Box{}
	}
	return reflect.DeepEqual(a, b)
}
