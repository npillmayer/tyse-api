package integration_test

import (
	"html"
	"reflect"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/tyse-api/compose"
)

func TestSuppliedTextMatchesSourcePreparation(t *testing.T) {
	for _, tc := range []struct{ name, text, policy, direction, font string }{
		{"normal", " Page\t7 and a longer label\nwith spaces ", "normal", "ltr", "GentiumPlus-R.ttf"},
		{"pre", "\nPage\t7\n\nLast line\n", "pre", "ltr", "GentiumPlus-R.ttf"},
		{"rtl", "שלום עולם שלום", "normal", "rtl", "NotoSansHebrew-Regular.ttf"},
		{"empty", "", "normal", "ltr", "GentiumPlus-R.ttf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, calls := fontPreparation(t, tc.font)
			d := load(t, `<body style="font-size:20px;hyphens:none;white-space:`+tc.policy+`;direction:`+tc.direction+`">`+html.EscapeString(tc.text)+`</body>`)
			p, session, err := content.Prepare(d, b)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			sourceService, err := compose.NewLayoutService(p, session, prep.FittingAdapter())
			if err != nil {
				t.Fatal(err)
			}
			defer sourceService.Close()
			whole, err := compose.NewContent(p, d.Residual().Root)
			if err != nil {
				t.Fatal(err)
			}
			items, err := whole.Items()
			if err != nil || len(items) != 1 {
				t.Fatal(items, err)
			}
			source, err := items[0].Content()
			if err != nil {
				t.Fatal(err)
			}
			service, err := compose.NewTextService(b, prep.FittingAdapter())
			if err != nil {
				t.Fatal(err)
			}
			defer service.Close()
			origin := content.GeneratedOrigin{Name: tc.name, Template: p.Groups()[0].Owner.SourceIdentity()}
			supplied, err := service.PrepareText(t.Context(), compose.TextRequest{Text: tc.text, Style: p.Groups()[0].TextStyle, Origin: origin})
			if err != nil {
				t.Fatal(err)
			}
			base := calls.counts()
			calls.sealed = true
			for _, width := range []float32{70, 180} {
				a, err := sourceService.Intrinsic(t.Context(), source, compose.IntrinsicRequest{Width: width})
				if err != nil {
					t.Fatal(err)
				}
				z, err := service.Intrinsic(t.Context(), supplied, compose.IntrinsicRequest{Width: width})
				if err != nil || a != z {
					t.Fatal("intrinsic mismatch", a, z, err)
				}
				left, err := sourceService.Layout(t.Context(), source, compose.LayoutRequest{Width: width})
				if err != nil {
					t.Fatal(err)
				}
				right, err := service.Layout(t.Context(), supplied, compose.LayoutRequest{Width: width})
				if err != nil {
					t.Fatal(err)
				}
				lf, err := prep.InspectFragment(extensionFragment(left))
				if err != nil {
					t.Fatal(err)
				}
				rf, err := prep.InspectFragment(extensionFragment(right))
				if err != nil {
					t.Fatal(err)
				}
				lg, _ := lf.Group(lf.Groups()[0])
				rg, _ := rf.Group(rf.Groups()[0])
				li, _ := left.Box().Info()
				ri, _ := right.Box().Info()
				// Independently prepared paragraphs have different incarnations;
				// compare their logical coordinates and retained geometry.
				rg.Info.From.Incarnation = lg.Info.From.Incarnation
				rg.Info.To.Incarnation = lg.Info.To.Incarnation
				if li.Width != ri.Width || li.Height != ri.Height || lg.Info != rg.Info || lg.Input.Text != rg.Input.Text || !reflect.DeepEqual(lg.Paragraph.Lines(), rg.Paragraph.Lines()) {
					t.Fatal("source/supplied paragraph mismatch", li, ri, lg.Info, rg.Info)
				}
				if rg.Input.Generated != origin || rg.Input.Source != (content.SourceRef{}) || len(rg.Events) != 0 {
					t.Fatal("generated provenance", rg.Input)
				}
				for _, c := range rg.Coverage {
					if c.Generated != origin || c.Source != (content.SourceRef{}) || c.Range.End > uint64(len(tc.text)) {
						t.Fatal("generated coverage", c)
					}
				}
				if _, err := compose.HBox(left.Box(), right.Box()); err != nil {
					t.Fatal("mixed source composition", err)
				}
				if width == 70 && rg.Info.Lines > 1 {
					first, err := service.Fill(t.Context(), supplied, compose.FillRequest{Width: width, Height: ri.Height / 2, Policy: compose.MostProgress})
					if err != nil || !first.Progress() || first.Rest().Empty() {
						t.Fatal("generated prefix", first, err)
					}
					last, err := service.Layout(t.Context(), first.Rest(), compose.LayoutRequest{Width: 180})
					if err != nil || !last.Rest().Empty() {
						t.Fatal("changed-width generated suffix", last, err)
					}
					if _, err := compose.VBox(first.Box(), last.Box()); err != nil {
						t.Fatal("generated disjoint coverage", err)
					}
				}
			}
			if calls.counts() != base {
				t.Fatal("repeated base preparation", base, calls.counts())
			}
		})
	}
}
