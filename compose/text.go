package compose

import (
	"context"
	"errors"

	"github.com/npillmayer/pagelayout/content"
)

// TextRequest supplies literal UTF-8 and one resolved style for a paragraph.
// Set Origin.Name even for empty text. See [content.TextRequest] for style
// and whitespace rules.
type TextRequest = content.TextRequest

// GeneratedOrigin describes supplied content without claiming HTML source
// bytes. Name must be nonblank UTF-8. Template may link to an existing source.
type GeneratedOrigin = content.GeneratedOrigin

type textPreparation struct {
	prepared content.PreparedSnapshot
	session  content.PreparationSession
}

// NewTextService creates a LayoutService that prepares supplied paragraphs and
// owns their preparation sessions. The injected preparer/fitter and configured
// fonts remain borrowed. Supply compatible backends and serialize shared use.
// Resume each paragraph and its remainders with this same service. Call
// [LayoutService.Close] to release the sessions in reverse creation order.
func NewTextService(preparer content.Preparer, fitter content.GroupFitter) (*LayoutService, error) {
	if nilBackend(preparer) || nilBackend(fitter) {
		return nil, failure("new text service", content.Box{}, content.ErrInvalidPreparation)
	}
	return &LayoutService{state: &layoutServiceState{
		id: &serviceIdentity{}, backend: fitter, textPreparer: preparer,
		fitters: make(map[fitterKey]*content.Fitter),
		texts:   make(map[content.PreparationID]*textPreparation),
	}}, nil
}

// PrepareText prepares a concrete string and one resolved style as reusable leaf
// Content. It is available on NewTextService services. It never interprets markup
// or placeholders. Context is checked around the synchronous preparation call;
// the existing Preparer protocol itself has no cancellation parameter.
// Failure publishes no Content and releases that request's preparation. Earlier
// values remain usable. Close releases all successful text preparations.
func (s *LayoutService) PrepareText(ctx context.Context, request TextRequest) (Content, error) {
	return s.prepareParagraph(ctx, paragraphRequest{text: request}, nil)
}

// PrepareGroup prepares one reusable paragraph on a [NewTextService] service.
// Supply an unchanged [content.GroupInput] from [content.NewGeneratedGroup] or
// [content.PreparedSnapshot.Input], including after the original session closes.
// The paragraph must be its normal-flow owner's only child. The receiver supplies
// the line width and the owner's decoration is omitted.
//
// Each call creates an independent preparation. Reusing the same input preserves
// its source identity, so composing duplicate copies fails the coverage check.
// A failure releases the new preparation and leaves earlier paragraphs usable.
func (s *LayoutService) PrepareGroup(ctx context.Context, input content.GroupInput) (Content, error) {
	return s.prepareParagraph(ctx, paragraphRequest{group: &input}, nil)
}

// A supplied group retains its source identity. A text request creates a new one.
type paragraphRequest struct {
	text  TextRequest
	group *content.GroupInput
}

func (q paragraphRequest) prepare(backend content.Preparer) (*content.PreparedSnapshot, *content.PreparationSession, error) {
	if q.group != nil {
		return content.PrepareGroup(*q.group, backend)
	}
	return content.PrepareText(q.text, backend)
}

func (s *LayoutService) prepareParagraph(ctx context.Context, q paragraphRequest, permit *executionIdentity) (Content, error) {
	op, root := "prepare text", content.Box{}
	if q.group != nil {
		op, root = "prepare group", q.group.Group
	}
	fail := func(err error) (Content, error) { return Content{}, failure(op, root, err) }
	st, err := s.begin(permit)
	if err != nil {
		return fail(err)
	}
	defer st.end()
	if ctx == nil || nilBackend(st.textPreparer) {
		return fail(ErrInvalidRequest)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	p, session, err := q.prepare(st.textPreparer)
	if err != nil {
		return fail(err)
	}
	cleanup := func(err error) (Content, error) { return fail(errors.Join(err, session.Close())) }
	if err := ctx.Err(); err != nil {
		return cleanup(err)
	}
	paragraph, err := q.paragraph(p)
	if err != nil {
		return cleanup(err)
	}
	// Publish only after extraction and the final cancellation check. Before
	// this point the request alone owns the session, even on a protocol error.
	if err := ctx.Err(); err != nil {
		return cleanup(err)
	}
	owned := &textPreparation{prepared: *p, session: *session}
	st.texts[p.ID()] = owned
	st.textOrder = append(st.textOrder, owned)
	return paragraph, nil
}

// Extract through the same item path used for document paragraphs. A supplied
// group must keep both of its original identities through preparation.
func (q paragraphRequest) paragraph(p *content.PreparedSnapshot) (Content, error) {
	groups := p.Groups()
	if len(groups) != 1 || q.group != nil && (groups[0].Group != q.group.Group || groups[0].Owner != q.group.Owner) {
		return Content{}, content.ErrPreparationProtocol
	}
	whole, err := NewContent(p, groups[0].Owner)
	if err != nil {
		return Content{}, err
	}
	items, err := whole.Items()
	if err != nil {
		return Content{}, err
	}
	if len(items) != 1 || items[0].info.Kind != ParagraphItem || items[0].info.Box != groups[0].Group {
		return Content{}, content.ErrPreparationProtocol
	}
	return items[0].Content()
}
