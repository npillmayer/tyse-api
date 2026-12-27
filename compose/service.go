package compose

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/npillmayer/pagelayout/content"
)

// LayoutService measures, lays out and fills Content using explicit preparation and fitting
// services. Copies share a lifecycle and fitter cache. All use, including Close,
// must be serialized with other uses of the borrowed session and backend.
type LayoutService struct{ state *layoutServiceState }

type serviceIdentity struct{ marker byte }

type layoutServiceState struct {
	reserved     *executionIdentity
	textPreparer content.Preparer
	texts        map[content.PreparationID]*textPreparation
	textOrder    []*textPreparation
	closeErr     error
	id           *serviceIdentity
	prepared     content.PreparedSnapshot
	session      content.PreparationSession
	backend      content.GroupFitter
	fitters      map[fitterKey]*content.Fitter
	busy         bool
	closed       bool
}

type fitterKey struct {
	preparation content.PreparationID
	root        content.Box
	scope       *contentScope
}

// NewLayoutService checks and borrows an open, matching preparation/session pair
// and a nonnil backend. It executes no backend work. The host supplies a backend
// compatible with its preparation handles and keeps borrowed resources valid.
// Close drops this service's cache and references without closing the session or
// backend. Public preparation/session wrapper values are copied at construction.
func NewLayoutService(prepared *content.PreparedSnapshot, session *content.PreparationSession, backend content.GroupFitter) (*LayoutService, error) {
	if err := session.Check(prepared); err != nil {
		return nil, failure("new layout service", content.Box{}, err)
	}
	if nilBackend(backend) {
		return nil, failure("new layout service", content.Box{}, fmt.Errorf("%w: fitting backend required", content.ErrInvalidPreparation))
	}
	return &LayoutService{&layoutServiceState{
		id: &serviceIdentity{}, prepared: *prepared, session: *session,
		backend: backend, fitters: make(map[fitterKey]*content.Fitter),
	}}, nil
}

func nilBackend(backend any) bool {
	if backend == nil {
		return true
	}
	v := reflect.ValueOf(backend)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

// begin guards a single synchronous operation. A hook may use a reserved
// service only through the execution that reserved it. Even that execution
// cannot reenter an active operation. Callers still serialize access.
func (s *LayoutService) begin(permit *executionIdentity) (*layoutServiceState, error) {
	if s == nil || s.state == nil || s.state.closed {
		return nil, ErrClosedService
	}
	st := s.state
	if st.busy || st.reserved != nil && st.reserved != permit {
		return nil, ErrServiceBusy
	}
	st.busy = true
	return st, nil
}

func (st *layoutServiceState) end() { st.busy = false }

// preparation distinguishes independent preparations of the same source.
// Only the service that selected a remainder may resolve its checkpoint.
func (st *layoutServiceState) preparation(input Content) (*content.PreparedSnapshot, *content.PreparationSession) {
	if !input.Valid() || input.data.sequence != nil || input.data.service != nil && input.data.service != st.id {
		return nil, nil
	}
	id := input.data.prepared.ID()
	if id == st.prepared.ID() {
		return &st.prepared, &st.session
	}
	if pair := st.texts[id]; pair != nil {
		return &pair.prepared, &pair.session
	}
	return nil, nil
}

// Fixed content needs no paragraph work, but use through a LayoutService still
// observes that service's borrowed/owned preparation lifecycle.
func (st *layoutServiceState) checkPreparations() error {
	if st.prepared.ID().Valid() {
		if err := st.session.Check(&st.prepared); err != nil {
			return err
		}
	}
	for _, pair := range st.textOrder {
		if err := pair.session.Check(&pair.prepared); err != nil {
			return err
		}
	}
	return nil
}

// Each extraction or child production has its own scope. Only copies
// and remainders of that occurrence share its continuation program.
func (st *layoutServiceState) fitter(input Content, prepared *content.PreparedSnapshot, session *content.PreparationSession) (*content.Fitter, error) {
	d := input.data
	key := fitterKey{preparation: prepared.ID(), root: d.root, scope: d.scope}
	fitter := st.fitters[key]
	if fitter == nil {
		var err error
		switch {
		case d.continuation.Valid():
			fitter, err = content.NewFitterFrom(prepared, session, d.continuation)
		case d.checked != nil:
			fitter, err = content.NewFitterForInput(*d.checked, session)
		default:
			// Ordinary roots include tables, whose rows are outside
			// the prepared block-item inspection profile.
			fitter, err = content.NewFitter(prepared, session, d.root)
		}
		if err != nil {
			return nil, err
		}
		st.fitters[key] = fitter
	}
	if d.service != nil && !fitter.Owns(d.continuation) {
		return nil, ErrInvalidContent
	}
	return fitter, nil
}

// Close drops cached fitters and borrowed references. A [NewTextService]
// service also closes its sessions in reverse creation order, continuing after
// errors. The caller closes any session borrowed through [NewLayoutService].
//
// Close is idempotent and returns the same cleanup errors on later calls.
// A nil or zero service is already closed. Reentrant calls return [ErrServiceBusy].
// Copies share closure. Frozen boxes and metadata remain usable, but the
// service can no longer resume a remainder.
func (s *LayoutService) Close() error {
	if s == nil || s.state == nil {
		return nil
	}
	st := s.state
	if st.closed {
		return st.closeErr
	}
	if st.busy || st.reserved != nil {
		return failure("close", content.Box{}, ErrServiceBusy)
	}
	st.closed = true
	for i := len(st.textOrder) - 1; i >= 0; i-- {
		st.closeErr = errors.Join(st.closeErr, st.textOrder[i].session.Close())
	}
	st.textOrder, st.texts, st.textPreparer = nil, nil, nil
	st.fitters, st.backend = nil, nil
	st.prepared, st.session = content.PreparedSnapshot{}, content.PreparationSession{}
	return st.closeErr
}
