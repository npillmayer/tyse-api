package extensions

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func (j job) stage(t *testing.T) ([]callArguments, []stagedCall) {
	t.Helper()
	args, err := j.extract(t.Context(), j.p)
	if err != nil {
		t.Fatal(err)
	}
	hosts, err := stageCalls(t.Context(), j.p, j.s, j.backend, args)
	if err != nil {
		t.Fatal(err)
	}
	if j.backend.measurements != 0 || j.backend.fits != 0 {
		t.Fatal("unexpected layout during production")
	}
	return args, hosts
}

func TestProducedSlots(t *testing.T) {
	// Only the anchor paragraph consumes a slot ahead of the first host.
	const before = `<p><a href="#n" data-flow-anchor>Note</a></p>
        <aside id="n" style="flow-into:notes" data-call>Note</aside>
        <section style="display:none" data-call></section>`
	pair := panel(section + section)
	j := prepareJob(t, "<main><article>"+before+section+pair+"<p>Between</p>"+pair+"</article></main>")
	args, hosts := j.stage(t)
	positions := [][2]int{{-1, 1}, {-1, 2}, {1, 0}, {1, 1}, {-1, 4}, {4, 0}, {4, 1}}
	if len(args) != len(positions) || len(hosts) != 3 || !hosts[0].interior.Valid() {
		t.Fatalf("got %d calls and %d document hosts", len(args), len(hosts))
	}
	for i, pos := range positions {
		a := args[i]
		if a.parent != pos[0] || a.ordinal != pos[1] || !strings.Contains(a.decl.host.Path, "/main[1]/article[1]/") {
			t.Fatalf("call %d at %s: parent=%d slot=%d", i, a.decl.host.Path, a.parent, a.ordinal)
		}
		root := checkArgument(t, j.p, a.host, a.decl.host)
		prefix, ok := j.p.Prefix(root)
		if ok != (a.decl.def.Prefix != nil) {
			t.Fatalf("prefix on wrong host %d", i)
		}
		if ok {
			if title, valid := j.p.GeneratedText(prefix.Root()); !valid || title != "Heading" || prefix.Prepared().ID() != j.p.ID() {
				t.Fatalf("prefix at %d: %q", i, title)
			}
		}
		for k, arg := range a.inputs {
			checkArgument(t, j.p, arg, a.decl.children[k])
		}
	}

	seen := map[layout.Capability]bool{}
	for i, parent := range []int{1, 4} {
		items := hosts[i+1].items
		if len(items) != 2 || hosts[i+1].host != args[parent].host {
			t.Fatal("missing or reordered formatter host")
		}
		for slot, child := range items {
			a := args[parent+slot+1]
			checkProducedChild(t, j.p, child, a)
			key := child.Producer()
			if key.Name() != "group" || seen[key] || args[parent].inputs[slot] != a.host {
				t.Fatal("shared capability or changed original slot")
			}
			seen[key] = true
		}
	}
	if !errors.Is(j.log.production.Check(), compose.ErrExpiredInvocation) || j.s.Check(j.p) != nil {
		t.Fatal("producer lifetime")
	}
	plan, err := stageBindings(t.Context(), hosts)
	if err != nil || len(plan.interiors) != 3 || len(plan.formatters) != 2 || len(plan.sources) != 2 ||
		!slices.Equal(j.log.events, []string{"produce", "produce", "produce", "produce", "produce", "construct", "construct"}) {
		t.Fatalf("unexpected binding order: %v, %v", j.log.events, err)
	}
	for i, f := range plan.formatters {
		if plan.sources[f.Container.Capability()] != hosts[i+1].decl.host {
			t.Fatal("formatter attributed to a different occurrence")
		}
	}
}

// The child keeps its host identity. Its sequence exposes the prepared
// heading followed by the exact authored paragraph handles, even empty ones.
func checkProducedChild(t *testing.T, p *content.PreparedSnapshot, child compose.Content, a callArguments) {
	t.Helper()
	host, _ := a.host.Info()
	info, ok := child.Info()
	if !ok || info != host || !child.Producer().Valid() {
		t.Fatal("lost producer host identity")
	}
	h, ok := p.Prefix(host.Root)
	items, err := child.Items()
	if !ok || err != nil || len(items) != len(a.inputs)+1 {
		t.Fatalf("expected heading and %d paragraphs: %v", len(a.inputs), err)
	}
	for j, item := range items {
		part, err := item.Content()
		got, ok := part.Info()
		if err != nil || !ok || j == 0 && got.Root != h.Root() || j > 0 && part != a.inputs[j-1] {
			t.Fatalf("wrong sequence member %d: %v", j, err)
		}
	}
}

func TestStandaloneProducerFailure(t *testing.T) {
	j := prepareJob(t, section)
	b, err := j.Bind(t.Context(), j.p, j.s, nil)
	j.failed(t, b, err)
	if !errors.Is(err, content.ErrInvalidPreparation) || len(j.log.events) != 0 {
		t.Fatalf("missing producer backend: %v", err)
	}

	stop := errors.New("producer failed")
	j.log.afterProduce = func() error { return stop }
	b, err = j.Bind(t.Context(), j.p, j.s, j.backend)
	j.failed(t, b, err)
	var at *CallError
	if !errors.Is(err, stop) || !errors.As(err, &at) || at.Op != "produce" ||
		at.Source != j.calls[0].host || at.Slot != -1 {
		t.Fatalf("wrong standalone producer location: %v", err)
	}
}

func TestProducerRetry(t *testing.T) {
	stop := errors.New("last group failed")
	for _, cause := range []error{stop, context.Canceled} {
		t.Run(cause.Error(), func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			j := prepareJob(t, section+panel(section+section))
			j.log.afterProduce = func() error {
				if len(j.log.events) != 3 {
					return nil
				}
				if cause == context.Canceled {
					cancel()
					return nil
				}
				return stop
			}
			b, err := j.Bind(ctx, j.p, j.s, j.backend)
			j.failed(t, b, err)
			var at *CallError
			var failure *layout.ExtensionError
			if !errors.Is(err, cause) || !errors.As(err, &at) || !errors.As(err, &failure) ||
				at.Op != "produce" || at.Source != j.calls[3].host || at.Slot != 1 || !strings.Contains(err.Error(), "slot 1") ||
				!errors.Is(j.log.production.Check(), compose.ErrExpiredInvocation) {
				t.Fatalf("lost failure or invocation remained live: %v", err)
			}
			retry := j.bind(t)
			if len(retry.Interiors) != 2 || !slices.Equal(j.log.events, []string{"produce", "produce", "produce", "produce", "produce", "produce", "construct"}) {
				t.Fatalf("retry: %v", j.log.events)
			}
		})
	}
}

func TestWholeSlots(t *testing.T) {
	j := prepareJob(t, panel(section+section))
	raw, hosts := j.stage(t)
	service, err := compose.NewLayoutService(j.p, j.s, j.backend)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := service.Close(); err != nil {
			t.Error(err)
		}
	}()

	// A heading and the first paragraph form one keep. The checked
	// sequence can split after them, but the slot needs the whole sequence.
	items := hosts[0].items
	for slot, whole := range items {
		short, err := service.Fill(t.Context(), whole, compose.FillRequest{Width: 412, Height: 10, Policy: compose.MostProgress})
		if err != nil || short.Progress() {
			t.Fatalf("slot %d: heading escaped its keep: %v", slot, err)
		}
		partial, err := service.Fill(t.Context(), whole, compose.FillRequest{Width: 412, Height: 20, Policy: compose.MostProgress})
		if err != nil || !partial.Progress() || partial.Rest().Empty() {
			t.Fatalf("slot %d: expected continuation after the keep: %v", slot, err)
		}
		items[slot] = partial.Rest()
		if plan, err := stageBindings(t.Context(), hosts); plan.interiors != nil || !errors.Is(err, compose.ErrUnadmittedContent) {
			t.Fatalf("slot %d: accepted a remainder: %v", slot, err)
		}
		items[slot] = raw[0].inputs[slot]
		var at *CallError
		var child *content.InteriorChildError
		if plan, err := stageBindings(t.Context(), hosts); plan.interiors != nil || !errors.Is(err, content.ErrInvalidPreparation) ||
			!errors.As(err, &child) || child.Ordinal != slot || !errors.As(err, &at) || at.Slot != slot || at.Source != j.calls[0].host {
			t.Fatalf("slot %d: expected a located raw child error: %v", slot, err)
		}
		items[slot] = whole
	}
	slices.Reverse(items)
	if plan, err := stageBindings(t.Context(), hosts); plan.interiors != nil || !errors.Is(err, compose.ErrUnadmittedContent) || len(j.log.built) != 0 {
		t.Fatalf("accepted swapped children: %v", err)
	}
}
