package compose_test

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// This ASCII-only backend fits ten-pixel cells in ten-pixel lines. Equal-end
// alternatives carry different opaque evidence. It deliberately overwrites
// yielded payloads and borrowed checkpoints to exercise immutable ownership.
type cellBackend struct {
	calls, releases, serial int
	ties                    bool
	before                  func(content.GroupFitRequest) error
	after                   func() (layout.FitEnumeration, error)
	seen                    []cellPayload
}

type cellHandle struct {
	input   content.GroupInput
	backend *cellBackend
}

func (h *cellHandle) Release() error                      { h.backend.releases++; return nil }
func (*cellBackend) Preflight([]content.GroupInput) error { return nil }
func (b *cellBackend) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
	return content.GroupPreparation{Group: g.Group, Owner: g.Owner, Handle: &cellHandle{g, b}}, nil
}
func (*cellBackend) MeasureGroup(context.Context, content.GroupHandle, content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	return layout.IntrinsicWidths{MinContent: 10, MaxContent: 100}, nil
}

type cellPayload struct {
	text    []byte
	end     uint64
	serial  int
	variant int
	width   float32
}

func (p *cellPayload) Clone() layout.FitPayload {
	c := *p
	c.text = slices.Clone(p.text)
	return &c
}

func (b *cellBackend) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	b.calls++
	if b.before != nil {
		if err := b.before(r); err != nil {
			return layout.FitFailed, err
		}
	}
	g := h.(*cellHandle).input
	if g.Group != r.Group || g.Owner != r.Owner {
		return layout.FitFailed, content.ErrPreparationProtocol
	}
	if r.From.Offset > 0 {
		p, ok := r.Checkpoint.(*cellPayload)
		if !ok || p.end != r.From.Offset || p.serial <= 0 || p.width <= 0 {
			return layout.FitFailed, content.ErrPreparationProtocol
		}
		b.seen = append(b.seen, *p)
		p.end, p.serial = 9999, -1
	} else if r.Checkpoint != nil {
		return layout.FitFailed, content.ErrPreparationProtocol
	}
	columns := int(r.Width / 10)
	start := int(r.From.Offset)
	if columns == 0 && start < len(g.Text) {
		return layout.FitExhausted, nil
	}
	for end := min(start+columns, len(g.Text)); ; end = min(end+columns, len(g.Text)) {
		if err := ctx.Err(); err != nil {
			return layout.FitFailed, err
		}
		complete := end == len(g.Text)
		repeats := 1
		if b.ties && !complete {
			repeats = 2
		}
		for variant := 1; variant <= repeats; variant++ {
			b.serial++
			payload := &cellPayload{[]byte(g.Text[start:end]), uint64(end), b.serial, variant, r.Width}
			height, width := float32(0), float32(0)
			if end > start {
				height = float32((end-start+columns-1)/columns) * 10
				width = float32(min(end-start, columns)) * 10
			}
			a := layout.ParagraphAlternative{
				End: layout.ParagraphPosition{Offset: uint64(end)}, Complete: complete,
				Extent: layout.InlineExtent{W: width, H: height}, Output: payload,
			}
			var checkpoint *cellPayload
			if !complete {
				checkpoint = payload.Clone().(*cellPayload)
				a.Checkpoint = checkpoint
			}
			ok := yield(a)
			for i := range payload.text {
				payload.text[i] = '!'
			}
			if checkpoint != nil {
				checkpoint.end, checkpoint.serial = 9999, -1
			}
			if !ok {
				return layout.FitStopped, nil
			}
		}
		if complete {
			break
		}
	}
	if b.after != nil {
		return b.after()
	}
	return layout.FitExhausted, nil
}

type fixture struct {
	doc      *content.Document
	prepared *content.PreparedSnapshot
	session  *content.PreparationSession
	backend  *cellBackend
	service  *compose.LayoutService
	whole    compose.Content
}

func newFixture(t testing.TB, html string) fixture {
	t.Helper()
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none">`+html+`</body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b := &cellBackend{}
	p, session, err := content.Prepare(doc, b)
	if err != nil {
		t.Fatal(err)
	}
	return preparedFixture(t, p, session, b)
}

func preparedFixture(t testing.TB, p *content.PreparedSnapshot, session *content.PreparationSession, b *cellBackend) fixture {
	t.Helper()
	doc := p.Document()
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	s, err := compose.NewLayoutService(p, session, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	c, err := compose.NewContent(p, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{doc, p, session, b, s, c}
}

func fill(t testing.TB, s *compose.LayoutService, c compose.Content, w, h float32) compose.Selection {
	t.Helper()
	got, err := s.Fill(context.Background(), c, compose.FillRequest{Width: w, Height: h, Policy: compose.MostProgress})
	if err != nil || !got.Valid() || !got.Rest().Valid() {
		t.Fatalf("Fill(%v, %v): valid=%v, error=%v", w, h, got.Valid(), err)
	}
	return got
}

func fragmentText(s compose.Selection) string {
	var text strings.Builder
	for _, p := range selectedFragment(s).Paragraphs() {
		text.Write(p.Output.(*cellPayload).text)
	}
	return text.String()
}

func TestExactRemaindersAcrossWidthsAndReuse(t *testing.T) {
	f := newFixture(t, "ABCDEFGHI")
	f.backend.ties = true
	first := fill(t, f.service, f.whole, 30, 10)
	if !first.Progress() || first.Rest().Empty() || fragmentText(first) != "ABC" {
		t.Fatal("first prefix", fragmentText(first))
	}
	proof := selectedFragment(first).Paragraphs()[0].Output.(*cellPayload)
	if proof.variant != 1 {
		t.Fatal("equal endpoints did not retain stable enumeration order")
	}
	second := fill(t, f.service, first.Rest(), 20, 10)
	if !second.Progress() || second.Rest().Empty() || fragmentText(second) != "DE" {
		t.Fatal("second prefix", fragmentText(second))
	}
	seen := f.backend.seen[len(f.backend.seen)-1]
	if seen.serial != proof.serial || seen.variant != proof.variant || seen.width != 30 || seen.end != 3 {
		t.Fatal("resumption lost exact evidence", seen, proof)
	}
	// An unrelated whole-content trial must not replace the fitter needed by an
	// earlier remainder. The caller can keep branching from that exact value.
	wholeTrial := fill(t, f.service, f.whole, 90, 10)
	if !wholeTrial.Rest().Empty() || fragmentText(wholeTrial) != "ABCDEFGHI" {
		t.Fatal("whole material changed")
	}
	retry := fill(t, f.service, first.Rest(), 40, 10)
	if fragmentText(retry) != "DEFG" || retry.Rest().Empty() {
		t.Fatal("earlier remainder changed", fragmentText(retry))
	}
	seen = f.backend.seen[len(f.backend.seen)-1]
	if seen.serial != proof.serial || seen.end != 3 {
		t.Fatal("borrowed checkpoint mutation escaped", seen)
	}
	last := fill(t, f.service, second.Rest(), 20, 20)
	if !last.Progress() || !last.Rest().Empty() || fragmentText(last) != "FGHI" {
		t.Fatal("completion", fragmentText(last))
	}
	for _, c := range []compose.Content{first.Rest(), second.Rest(), last.Rest()} {
		info, ok := c.Info()
		original, _ := f.whole.Info()
		if !ok || info != original {
			t.Fatal("remainder lost source identity")
		}
	}
	if f.whole.Empty() || fragmentText(first) != "ABC" {
		t.Fatal("prior values mutated")
	}
	before := f.backend.calls
	done := fill(t, f.service, last.Rest(), 0, 0)
	if done.Progress() || selectedFragment(done) != nil || done.Rest() != last.Rest() || f.backend.calls != before {
		t.Fatal("exhausted input performed work")
	}
}

func TestStructuralSuffixAndFrozenInspection(t *testing.T) {
	f := newFixture(t, `<p style="margin:0">AB</p><p style="margin:0">CDEF</p>`)
	first := fill(t, f.service, f.whole, 20, 10)
	second := fill(t, f.service, first.Rest(), 30, 10)
	last := fill(t, f.service, second.Rest(), 10, 10)
	if fragmentText(first) != "AB" || fragmentText(second) != "CDE" || fragmentText(last) != "F" || !last.Rest().Empty() {
		t.Fatal("structural suffix duplicated or skipped a child")
	}
	fragment := selectedFragment(first)
	paragraphs := fragment.Paragraphs()
	paragraphs[0].Output.(*cellPayload).text[0] = '?'
	clear(fragment.Geometry())
	clear(fragment.UsedValues())
	*fragment = content.FitFragment{}
	if fragmentText(first) != "AB" || len(sourceGeometry(selectedFragment(first))) == 0 {
		t.Fatal("inspection mutated selection")
	}
	if err := f.session.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.service.Close(); err != nil {
		t.Fatal(err)
	}
	if f.backend.releases != len(f.prepared.Groups()) || fragmentText(first) != "AB" || fragmentText(last) != "F" {
		t.Fatal("frozen output depends on execution lifetime")
	}
	if info, ok := second.Rest().Info(); !ok || !info.Root.Valid() || !info.Preparation.Valid() {
		t.Fatal("closure invalidated source inspection")
	}
}

func TestNoFitAndZeroHeightProgress(t *testing.T) {
	f := newFixture(t, "ABC")
	for _, input := range []compose.Content{f.whole, fill(t, f.service, f.whole, 10, 10).Rest()} {
		noFit := fill(t, f.service, input, 10, 0)
		if noFit.Progress() || selectedFragment(noFit) != nil || noFit.Rest() != input || noFit.Rest().Empty() {
			t.Fatal("no fit advanced content")
		}
		if !fill(t, f.service, noFit.Rest(), 30, 10).Rest().Empty() {
			t.Fatal("no-fit input not reusable")
		}
	}
	empty := newFixture(t, "<p></p>")
	if empty.whole.Empty() {
		t.Fatal("construction inferred exhaustion from empty text")
	}
	choice := fill(t, empty.service, empty.whole, 0, 0)
	if !choice.Progress() || !choice.Rest().Empty() || selectedFragment(choice) == nil || selectedFragment(choice).Extent().H != 0 {
		t.Fatal("zero-height completion is logical progress")
	}
}

func TestInvalidContentAndHostConfiguration(t *testing.T) {
	f := newFixture(t, "ABC")
	other := newFixture(t, "ABC")
	var zero compose.Content
	if _, ok := zero.Info(); ok || zero.Valid() || zero.Empty() {
		t.Fatal("invalid content is not exhausted content")
	}
	var selection compose.Selection
	if selection.Valid() || selection.Rest().Valid() || selectedFragment(selection) != nil || selection.Progress() {
		t.Fatal("invalid selection accessors")
	}
	for _, tc := range []struct {
		p *content.PreparedSnapshot
		b content.Box
	}{
		{nil, f.doc.Residual().Root}, {&content.PreparedSnapshot{}, f.doc.Residual().Root},
		{f.prepared, content.Box{}}, {f.prepared, other.doc.Residual().Root},
		{f.prepared, f.prepared.Groups()[0].Group},
	} {
		c, err := compose.NewContent(tc.p, tc.b)
		var detail *compose.Error
		if c.Valid() || !errors.Is(err, compose.ErrInvalidContent) || !errors.As(err, &detail) || detail.Root != tc.b {
			t.Fatal("bad construction", c, err)
		}
	}
	var typedNil *cellBackend
	for _, backend := range []content.GroupFitter{nil, typedNil} {
		if s, err := compose.NewLayoutService(f.prepared, f.session, backend); s != nil || !errors.Is(err, content.ErrInvalidPreparation) {
			t.Fatal("missing backend", s, err)
		}
	}
	if s, err := compose.NewLayoutService(f.prepared, other.session, f.backend); s != nil || !errors.Is(err, content.ErrInvalidPreparation) {
		t.Fatal("mismatched pair", s, err)
	}
	if s, err := compose.NewLayoutService(f.prepared, nil, f.backend); s != nil || !errors.Is(err, content.ErrClosedSession) {
		t.Fatal("missing session", s, err)
	}
	if f.backend.calls != 0 || other.backend.calls != 0 {
		t.Fatal("construction executed backend")
	}
}

func TestValidationBeforeExecutionIncludingExhaustedInput(t *testing.T) {
	f := newFixture(t, "ABC")
	other := newFixture(t, "ABC")
	done := fill(t, f.service, f.whole, 30, 10).Rest()
	request := compose.FillRequest{Width: 10, Height: 10, Policy: compose.MostProgress}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, input := range []compose.Content{f.whole, done} {
		for _, tc := range []struct {
			ctx context.Context
			req compose.FillRequest
		}{
			{nil, request}, {t.Context(), compose.FillRequest{Width: 10, Height: 10}},
			{t.Context(), compose.FillRequest{Width: 10, Height: 10, Policy: 99}},
			{t.Context(), compose.FillRequest{Width: -1, Policy: compose.MostProgress}},
			{t.Context(), compose.FillRequest{Height: -1, Policy: compose.MostProgress}},
			{t.Context(), compose.FillRequest{Width: float32(math.NaN()), Policy: compose.MostProgress}},
			{t.Context(), compose.FillRequest{Height: float32(math.Inf(1)), Policy: compose.MostProgress}},
			{t.Context(), compose.FillRequest{Width: float32(math.Inf(-1)), Policy: compose.MostProgress}},
		} {
			assertFillError(t, f.service, tc.ctx, input, tc.req, compose.ErrInvalidRequest)
		}
		assertFillError(t, f.service, ctx, input, request, context.Canceled)
	}
	for _, input := range []compose.Content{{}, other.whole} {
		assertFillError(t, f.service, t.Context(), input, request, compose.ErrInvalidContent)
	}
	// A second preparation of the same source is also foreign.
	p, s, err := content.Prepare(f.doc, f.backend)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	foreign, err := compose.NewContent(p, f.doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	assertFillError(t, f.service, t.Context(), foreign, request, compose.ErrInvalidContent)
	if f.backend.calls != 1 {
		t.Fatal("invalid requests reached backend", f.backend.calls)
	}
	if err := f.session.Close(); err != nil {
		t.Fatal(err)
	}
	for _, input := range []compose.Content{f.whole, done} {
		assertFillError(t, f.service, t.Context(), input, request, content.ErrClosedSession)
	}
	if _, err := compose.NewContent(f.prepared, f.doc.Residual().Root); err != nil {
		t.Fatal("whole content construction requires no live session", err)
	}
}

func TestServiceValidationOrder(t *testing.T) {
	f := newFixture(t, "ABC")
	done := completeLayout(t, f.service, f.whole, 30).Rest()
	fixed, _, _ := fixedHookInput(t)
	selected, err := f.service.Layout(t.Context(), fixed, compose.LayoutRequest{Width: 30})
	if err != nil || !selected.Progress() || !selected.Rest().Empty() {
		t.Fatal("expected a complete fixed block", selected, err)
	}
	before := f.backend.calls
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	// With live sessions, block selection returns its request errors
	// directly. Measurement wraps them with the operation name.
	blocks := []compose.Content{fixed, selected.Rest()}
	for _, input := range blocks {
		part, err := f.service.Fill(canceled, input, compose.FillRequest{Width: 30, Height: 10})
		if part.Valid() || err != compose.ErrInvalidRequest {
			t.Fatal("missing fill policy", part, err)
		}
		all, err := f.service.Layout(canceled, input, compose.LayoutRequest{Width: 30})
		if all.Valid() || err != context.Canceled {
			t.Fatal("canceled block layout", all, err)
		}
		widths, err := f.service.Intrinsic(canceled, input, compose.IntrinsicRequest{Width: -1})
		var detail *compose.Error
		if widths != (layout.IntrinsicWidths{}) || !errors.Is(err, compose.ErrInvalidRequest) || !errors.As(err, &detail) || detail.Op != "intrinsic" {
			t.Fatal("invalid block measure", widths, err)
		}
	}

	if err := f.session.Close(); err != nil {
		t.Fatal(err)
	}

	check := func(ctx context.Context, input compose.Content, width float32, want error) {
		t.Helper()
		info, _ := input.Info()
		checkError := func(op string, published bool, err error) {
			t.Helper()
			var detail *compose.Error
			if published || !errors.Is(err, want) || !errors.As(err, &detail) || detail.Op != op || detail.Root != info.Root {
				t.Fatalf("%s published=%v error=%v, want no output and %v for root %v", op, published, err, want, info.Root)
			}
		}
		part, err := f.service.Fill(ctx, input, compose.FillRequest{Width: width, Height: 10, Policy: compose.MostProgress})
		checkError("fill", part.Valid(), err)
		all, err := f.service.Layout(ctx, input, compose.LayoutRequest{Width: width})
		checkError("layout", all.Valid(), err)
		widths, err := f.service.Intrinsic(ctx, input, compose.IntrinsicRequest{Width: width})
		checkError("intrinsic", widths != (layout.IntrinsicWidths{}), err)
	}

	// Prepared input must belong to this service before request checks.
	// Cancellation in turn takes precedence over a stale session.
	check(canceled, compose.Content{}, -1, compose.ErrInvalidContent)
	for _, input := range []compose.Content{f.whole, done} {
		check(canceled, input, -1, compose.ErrInvalidRequest)
		check(canceled, input, 30, context.Canceled)
		check(t.Context(), input, 30, content.ErrClosedSession)
	}
	// A custom block checks the service's sessions before its own request.
	for _, input := range blocks {
		check(canceled, input, -1, content.ErrClosedSession)
	}
	if f.backend.calls != before {
		t.Fatal("failed validation reached the backend")
	}
}

func assertFillError(t *testing.T, s *compose.LayoutService, ctx context.Context, input compose.Content, req compose.FillRequest, want error) {
	t.Helper()
	got, err := s.Fill(ctx, input, req)
	var detail *compose.Error
	info, _ := input.Info()
	if got.Valid() || got.Rest().Valid() || selectedFragment(got) != nil || got.Progress() || !errors.Is(err, want) || !errors.As(err, &detail) || detail.Root != info.Root {
		t.Fatalf("expected invalid selection and %v, got %+v, %v", want, got, err)
	}
}

func TestFailuresPublishNothingAndPreserveRemainders(t *testing.T) {
	f := newFixture(t, "ABCDEF")
	first := fill(t, f.service, f.whole, 20, 10)
	request := compose.FillRequest{Width: 20, Height: 20, Policy: compose.MostProgress}
	boom := errors.New("late backend failure")
	for _, tc := range []struct {
		name   string
		status layout.FitEnumeration
		err    error
		want   error
	}{
		{"failure", layout.FitFailed, boom, boom},
		{"interruption", layout.FitStopped, nil, content.ErrFitInterrupted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.backend.after = func() (layout.FitEnumeration, error) { return tc.status, tc.err }
			assertFillError(t, f.service, t.Context(), first.Rest(), request, tc.want)
			f.backend.after = nil
			retry := fill(t, f.service, first.Rest(), 20, 20)
			if !retry.Rest().Empty() || fragmentText(retry) != "CDEF" || fragmentText(first) != "AB" {
				t.Fatal("failure invalidated prior material")
			}
		})
	}
	limited := request
	limited.MaxSteps = 1
	assertFillError(t, f.service, t.Context(), first.Rest(), limited, layout.ErrFitLimit)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.backend.after = func() (layout.FitEnumeration, error) { cancel(); return layout.FitExhausted, nil }
	assertFillError(t, f.service, ctx, first.Rest(), request, context.Canceled)
	f.backend.after = nil
	if got := fill(t, f.service, first.Rest(), 40, 10); fragmentText(got) != "CDEF" || !got.Rest().Empty() {
		t.Fatal("retry after limit/cancellation")
	}
}

func TestServiceQualificationClosureAndReentry(t *testing.T) {
	f := newFixture(t, "ABC")
	first := fill(t, f.service, f.whole, 10, 10)
	done := fill(t, f.service, first.Rest(), 20, 10).Rest()
	other, err := compose.NewLayoutService(f.prepared, f.session, f.backend)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	request := compose.FillRequest{Width: 30, Height: 10, Policy: compose.MostProgress}
	for _, c := range []compose.Content{first.Rest(), done} {
		assertFillError(t, other, t.Context(), c, request, compose.ErrInvalidContent)
	}
	alias := *f.service
	f.backend.before = func(content.GroupFitRequest) error {
		assertFillError(t, &alias, t.Context(), f.whole, request, compose.ErrServiceBusy)
		assertFillError(t, other, t.Context(), f.whole, request, content.ErrSessionBusy)
		if err := alias.Close(); !errors.Is(err, compose.ErrServiceBusy) {
			t.Fatal("close during execution", err)
		}
		return nil
	}
	if !fill(t, f.service, first.Rest(), 20, 10).Rest().Empty() {
		t.Fatal("reentrant rejection disturbed outer call")
	}
	f.backend.before = nil
	if err := alias.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.service.Close(); err != nil || f.backend.releases != 0 {
		t.Fatal("service closed borrowed preparation", err)
	}
	for _, c := range []compose.Content{f.whole, first.Rest(), done} {
		assertFillError(t, f.service, t.Context(), c, request, compose.ErrClosedService)
	}
	if got := fill(t, other, f.whole, 30, 10); !got.Rest().Empty() || fragmentText(got) != "ABC" {
		t.Fatal("closing a service invalidated shared preparation")
	}
	var zero compose.LayoutService
	assertFillError(t, &zero, t.Context(), f.whole, request, compose.ErrClosedService)
	assertFillError(t, nil, t.Context(), f.whole, request, compose.ErrClosedService)
	if err := zero.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestHostWrapperReplacementDoesNotMutateValues(t *testing.T) {
	f := newFixture(t, "ABC")
	p, session := *f.prepared, *f.session
	service, err := compose.NewLayoutService(&p, &session, f.backend)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	c, err := compose.NewContent(&p, f.doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	p, session = content.PreparedSnapshot{}, content.PreparationSession{}
	if got := fill(t, service, c, 30, 10); !got.Rest().Empty() || fragmentText(got) != "ABC" {
		t.Fatal("host wrapper replacement mutated retained values")
	}
}
