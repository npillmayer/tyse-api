# Declare and bind extension calls

The [example](example_test.go) treats each HTML section as a stack of
one or more blocks. Two sections can have different numbers of children
and share one formatter factory. Run it from the `tyse-api` root.

```sh
GOWORK=off go test -mod=readonly ./extensions -run '^ExampleObservations_Declare$' -count=1 -v
```

For a complete application test, [run the independent Go client](../internal/integration/README.md#run-the-independent-go-client).
Its [book policies](../internal/integration/testdata/book/book.go) use
both a producer and a formatter. Its [page trials](../internal/integration/testdata/book/book_test.go)
show how to prepare, bind and retry at different widths.

[Run the three Go showcases](../internal/integration/README.md#run-the-go-showcases)
to see [named formatter roles and a producer with a prefix](../internal/integration/showcase_declarations_test.go)
in one [document client](../internal/integration/showcase_document_test.go).
It also handles a producer inside either or both columns.

## What the application supplies

1. Record each selected element's `content.SourceRef` in
   `extensions.Observations.Hosts` during loading. Preserve source order
   and leave the ordinary children in the document. Set `Document` to
   the loaded document's `SourceID()`. Two loads of identical HTML can
   have identical local references.
2. Call `seen.Declare(ctx, doc, resolve)` before preparation. The resolver
   gets a copy of the element's `content.SourceInfo`. Interpret the
   application's attributes and return a [`Definition`](declarations.go)
   with one producer or formatter factory. On lookup failure, return
   the name and marker attribute alongside the error. If a known
   extension has a malformed attribute, return an
   [`*extensions.AttributeError`](errors.go) with that attribute and
   the cause. The service can then diagnose illegal nesting first.
3. Pass `calls.Prefixes()...` to `content.PrepareWithPrefixes` once for
   the whole document. Use `calls.PreparationError(err)` to locate a
   prefix failure. [`CallError`](errors.go) preserves the cause and
   identifies the operation, source, name and any known attribute or slot.
4. Call [`calls.Bind`](binding.go) with the resulting snapshot, session
   and fitting backend. Keep the bindings open for all page trials.

## What the service checks

Each host is checked before the resolver sees the next one. A formatter
can allow a named Go producer in a direct child position. The producer's
prefix, if present, belongs to that child. It consumes no additional
slot in either host. An intervening ordinary wrapper makes that nesting
invalid. Ordinary wrappers above a standalone host are allowed.

For each formatter, the service binds its [signature](../signature/example_test.go)
to the number of participating direct elements. Suppressed and routed
elements are excluded. An empty paragraph still counts. Every authored
arrangement needs at least one child. A failed declaration returns no
calls or prefix requests.

For example, the source may have two direct elements with visible text
between them. Declaration assigns two slots. Normalization can introduce
an anonymous item between the blocks. [Extraction](arguments.go) rejects
the mismatch at slot 1 before any producer runs, even if the invalid
host is the last one in the document.

## Bind the prepared document

The application supplies a [pagination configuration](../../pagelayout/state.go)
with the plan, catalog, snapshot, session and fitter already set. In this
example `run` performs all trials before returning. The caller closes the
session after `paginate` returns.

```go
func paginate(ctx context.Context, calls extensions.Declarations,
    cfg pagelayout.PaginationConfig, run func(*pagelayout.Pagination) error) (err error) {
    b, err := calls.Bind(ctx, cfg.Prepared, cfg.Session, cfg.Fitter)
    if err != nil {
        return err
    }
    defer func() { err = errors.Join(err, b.Close()) }()

    cfg.Interiors, cfg.Containers = b.Interiors, b.Containers()
    pages, err := pagelayout.NewPagination(cfg)
    if err != nil {
        return calls.SetupError(cfg.Prepared.Document(), err)
    }
    return b.TrialError(run(pages))
}
```

Each [producer](production.go) runs once per bind. A direct child
producer replaces its own slot with a checked sequence, including any
heading and keeps. Only document hosts get separate interiors. After
all interiors pass the native checks, each factory receives the
`signature.Slots` saved for its occurrence. The formatter uses those
ranges to read the current request's `Items`. With no formatters,
`Containers()` returns nil.

If your factory also accepts direct Go calls, use
[`slots.Matches(spec)`](../signature/signature.go) to check the ordered
names and cardinalities. Compare `slots.Count()` with `len(r.Items)` on
each callback. The service separately checks the identity and order
of the prepared children.

A failed bind returns no partial results. A fresh bind repeats production.
Retrying a trial on a live binding reuses the same inputs and formatters.
Serialize trials and use the borrowed services only during their callback.
[Setup and trial errors](errors.go) retain their original causes. Setup
can identify a forced break by its ancestry. Trial errors identify the
exact formatter even when several occurrences share a name.

Pass a measurement or composition error to `b.TrialError(err)` and use
`errors.As` to recover `*extensions.CallError`. If the first failure came
from measuring or laying out an admitted child, `Slot` is its zero-based
position in the host's original inputs. A failure inside a child producer's
prepared sequence still points to that one slot. `Slot` stays `-1` when
no child can be identified, including a formatter returning invalid output
after successful child layouts. [The trial tests](binding_test.go) cover
both cases and retry on the same bindings.

[`Paginate`](../../pagelayout/document.go) retains completed spans if a
later span fails. For whole-document output, wait for a successful return,
`result.Complete()` and successful cleanup of the bindings and session
before delivering any pages.
