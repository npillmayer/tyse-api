package compose_test

import (
	"context"
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func TestSequenceChildAdmission(t *testing.T) {
	x := newSequenceChildTrial(t)
	info, _ := x.child.Info()
	fresh, err := compose.NewContent(x.prepared, info.Root)
	if err != nil {
		t.Fatal(err)
	}
	e, p := x.execution(t, 4, childOpening)
	checked, err := e.ProduceSequenceChild(t.Context(), x.child, p)
	if err != nil {
		t.Fatal(err)
	}
	rest := fill(t, x.service, checked, 10, 80).Rest()
	for _, tc := range []struct {
		name string
		host compose.Content
		args []compose.Content
		want error
	}{
		{"rebuilt root", fresh, sequenceInputs(t, fresh), compose.ErrUnadmittedContent},
		{"different extraction", childContent(t, x.panel, 1), x.args, compose.ErrUnadmittedContent},
		{"out of order", x.child, []compose.Content{x.args[1], x.args[0], x.args[2]}, compose.ErrUnadmittedContent},
		{"already checked", checked, x.args, compose.ErrInvalidContent},
		{"continued", rest, sequenceInputs(t, rest), compose.ErrInvalidContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{x.service}}
			e, p := sequenceExecution(t, cfg, tc.args, func(compose.ProduceRequest) (compose.Content, error) {
				t.Fatal("invalid host reached the callback")
				return compose.Content{}, nil
			})
			out, err := e.ProduceSequenceChild(t.Context(), tc.host, p)
			checkSequenceError(t, tc.host, p, out, err, tc.want)
		})
	}

	// Same panel source and ordinal, different extraction of the parent.
	other := childContent(t, x.whole, 0)
	row, err := compose.NewContainer("columns", childContent(t, other, 0), checked)
	if err != nil {
		t.Fatal(err)
	}
	if in, err := row.BindInterior(other); in.Valid() || !errors.Is(err, compose.ErrUnadmittedContent) {
		t.Fatal("checked child moved to another parent", err)
	}
}

func TestSequenceChildResult(t *testing.T) {
	x := newSequenceChildTrial(t)
	var saved sequenceBuilder
	var group compose.Content
	e, p := x.execution(t, 4, func(r compose.ProduceRequest) (compose.Content, error) {
		saved = r.Services.(sequenceBuilder)
		var err error
		group, err = childOpening(r)
		return group, err
	})
	w, err := e.ProduceSequenceChild(t.Context(), x.child, p)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := saved.Prefix(); c.Valid() || !errors.Is(err, compose.ErrExpiredInvocation) {
		t.Fatal("retained prefix service remained live", err)
	}
	prefix := childContent(t, w, 0)
	for _, tc := range []struct {
		name     string
		callback compose.ProducerFunc
		want     error
	}{
		{"saved group", func(compose.ProduceRequest) (compose.Content, error) { return group, nil }, compose.ErrUnadmittedContent},
		{"saved prefix", func(compose.ProduceRequest) (compose.Content, error) { return prefix, nil }, compose.ErrUnadmittedContent},
		{"saved child", func(compose.ProduceRequest) (compose.Content, error) { return w, nil }, compose.ErrUnadmittedContent},
		{"prefix", func(r compose.ProduceRequest) (compose.Content, error) { return r.Services.(sequenceBuilder).Prefix() }, compose.ErrInvalidExtensionOutput},
		{"partial group", func(r compose.ProduceRequest) (compose.Content, error) {
			s := r.Services.(sequenceBuilder)
			h, err := s.Prefix()
			if err != nil {
				return compose.Content{}, err
			}
			return s.Keep(h, r.Inputs[0])
		}, compose.ErrInvalidExtensionOutput},
		{"wrong order", func(r compose.ProduceRequest) (compose.Content, error) {
			r.Inputs[1], r.Inputs[2] = r.Inputs[2], r.Inputs[1]
			return childOpening(r)
		}, compose.ErrInvalidExtensionOutput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, p := x.execution(t, 4, tc.callback)
			out, err := e.ProduceSequenceChild(t.Context(), x.child, p)
			checkSequenceError(t, x.child, p, out, err, tc.want)
		})
	}
	if x.backend.calls != 0 {
		t.Fatal("validation performed layout")
	}
}

func TestSequenceChildLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name  string
		want  error
		calls int
	}{
		{"one unit short", layout.ErrWorkLimit, 1},
		{"cancel after grouping", context.Canceled, 1},
		{"ignored error", layout.ErrUnsupportedCapability, 1},
		{"closed execution", compose.ErrClosedService, 0},
		{"closed service", compose.ErrClosedService, 0},
		{"closed session", content.ErrClosedSession, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newSequenceChildTrial(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			work := uint64(4)
			switch tc.want {
			case layout.ErrWorkLimit:
				work--
			case layout.ErrUnsupportedCapability:
				work++ // Reach the extra, unsupported PrepareText call.
			}
			calls := 0
			e, p := x.execution(t, work, func(r compose.ProduceRequest) (compose.Content, error) {
				calls++
				group, err := childOpening(r)
				if err != nil {
					return compose.Content{}, err
				}
				switch tc.want {
				case context.Canceled:
					cancel()
				case layout.ErrUnsupportedCapability:
					_, _ = r.Services.PrepareText(labelRequest("late"))
				}
				return group, nil
			})
			var err error
			switch tc.name {
			case "closed execution":
				err = e.Close()
			case "closed service":
				err = x.service.Close()
			case "closed session":
				err = x.session.Close()
			}
			if err != nil {
				t.Fatal(err)
			}
			out, err := e.ProduceSequenceChild(ctx, x.child, p)
			checkSequenceError(t, x.child, p, out, err, tc.want)
			if calls != tc.calls || x.backend.calls != 0 {
				t.Fatalf("got %d calls and %d fits", calls, x.backend.calls)
			}
		})
	}
}
