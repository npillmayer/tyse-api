# Extension calls with named content slots

**The Go service and Starlark formatter bridge are implemented.** A typesetter
chooses which elements invoke which extensions. The shared
[Go service](../extensions/README.md) binds those occurrences to prepared
content. TySE and the independent book client use it. The
[Starlark bridge](../../tyse-starlark/blocks.go) uses `Module.BlockFormatter`,
`blocks` and `r.args` to serve different signatures through one adapter.
The [authored page tests](../../tyse-starlark/authored_test.go) exercise
the bridge through the service on styled HTML. See the
[results for all five proofs](EXT-CALL-PLAN.md#stage-7-results) and the
[consolidation checks](EXT-CALL-PLAN.md#8-consolidate-the-design-proofs).
The [discussion snapshot](EXT-CALL-INTERF.md) records the broader alternatives.

## Which decisions belong to an extension?

Consider a glossary entry. A Hugo shortcode can expand Markdown into the
following HTML. A host has already associated this example element with an
entry formatter. The marker is illustrative.

```html
<div data-tyse="entry">
  <p><strong>Leading</strong></p>
  <p>The distance between successive <em>baselines</em>.</p>
</div>
```

Hugo or another preprocessor supplies the wording, structure and classes.
HTML and CSS carry emphasis, language, fonts, colour and spacing through
the ordinary cascade and preparation pass. The formatter can answer a
question that depends on typesetting. **Does the term at its natural width
leave enough room for the definition in this particular frame?** A narrow
frame may require stacking the same two blocks.

Use that division of labour as a test for a new hook. When the result can
be decided while producing HTML or applying supported CSS, keep it there.
Use an extension when the decision needs prepared material, measured
geometry or control over legal groupings and breaks. The same boundary
works for hand-authored HTML and for [prepared publications](../../tyse/doc/DESIGN.md).

### Start with content alone

The signature describes only the prepared content that the callback
receives. **There is no general value parameter system.** A title is
authored content. Its emphasis and language changes stay inside its styled
block. Flattening it to a string would lose information already available
to the typesetter.

- A role name such as `term` is part of the interface. An element name,
  marker, class or source path belongs to the host binding or its diagnostics.
  The formatter receives the prepared blocks without these source strings.
- A policy such as “give the term at most one third of the width” can live
  in the implementation. A script can already calculate with numbers and
  lengths. This requires no document parameter language.
- The width offer and available services come from the engine on each call.
  A finished box is a result of layout. The [standalone fixed-box API](../compose/block.go)
  remains available to Go clients.

The [compatibility entry point](../../tyse-starlark/formatter.go)
`TwoBlockFormatter()` takes a gap in CSS pixels and exposes
`r.params.gap` as a length. Its validation and existing scripts are
unchanged. `BlockFormatter()` has no `params` field. A constant spacer can
use a script length. For a varying gap, first establish what the supported CSS can
express and whether the formatter needs a resolved distance from the host.
If it does, specify that particular measurement, its owner, units and point
of resolution against a real layout case. This proposal assumes no new CSS
property or style lookup service.

## The signature

A **kind** determines when a callback runs, the services it receives and
the result the engine accepts. A **signature** describes the ordered
content expected by one implementation. The same signature can serve
different policies. The engine defines each kind through a Go contract.
Extension authors choose a supported kind and declare their own roles.
Adding a kind requires the engine to define its execution rules and the
bridge to implement them.

The first bridge targets `compose.ContainerFormatter`
with `compose.IntrinsicFormatter`. Existing Go callbacks can continue to
use the [native requests](../compose/hooks.go) directly.

An **occurrence** is one use of a definition at a particular source
element, called its **host**. A **slot** is a position in the host's
ordered list of participating direct blocks. A **role** names a
contiguous range of slots. **The document supplies
blocks by position. The callback accesses them by name.** In the glossary
example the first paragraph is always the term. The host needs no role
attributes or selectors. Swapping the paragraphs changes their meaning
and cannot be detected by checking the count.

| Go declaration | Starlark declaration | Slots consumed | Starlark view |
| --- | --- | --- | --- |
| `signature.One` | `blocks.one` | Exactly one | One opaque `Content` handle |
| `signature.Optional` | `blocks.optional` | Zero or one | `None` or one handle |
| `signature.OneOrMore` | `blocks.one_or_more` | All remaining slots, at least one | Tuple of handles |
| `signature.ZeroOrMore` | `blocks.zero_or_more` | All remaining slots, possibly none | Tuple of handles |

Use unique role names matching `[a-z][a-z0-9_]*`. The bridge also rejects
Starlark keywords so every name can be accessed as an attribute.
Allow any number of required single roles followed by **at most one**
optional or repeated role. Require at least one block in total for an
authored arrangement, as [the native binding](../compose/interior.go)
does. Reject an empty signature. Reject an optional title followed by a
variable body at definition time. A preprocessor can emit an unambiguous
wrapper or choose a different structure.

Binding takes a count and produces an immutable mapping from names to
zero-based half-open ranges. Each required role advances by one. The final
role, if present, takes the remainder subject to its cardinality. Reject
missing or surplus blocks. The ranges must cover the input exactly once
in source order. An absent optional role consumes no slot. An authored
empty paragraph still consumes one and must survive composition.

| Signature | Input count | Binding |
| --- | ---: | --- |
| `one(term), one(definition)` | 2 | `term [0,1)`, `definition [1,2)` |
| `one(body), optional(note)` | 1 | `body [0,1)`, `note [1,1)` |
| `one(heading), one_or_more(entries)` | 4 | `heading [0,1)`, `entries [1,4)` |
| `one(term), one(definition)` | 3 | Error at the first surplus child |

### Go boundary

Consider a formatter for a heading followed by a list of entries. One
host has a heading and three paragraphs. **The signature says what to
expect. The slot mapping says where to find it. The arguments are the
prepared blocks in the current request.**

**1. The author declares the signature once.** The
`tyse-api/signature` package validates and copies the role declarations.
This step needs no document.

```go
spec, err := signature.New(
    signature.One("heading"),
    signature.OneOrMore("entries"),
)
if err != nil {
    return err
}
```

**2. The extension service assigns positions once per occurrence.**
The `tyse-api/extensions` package collects the participating
children in source order. It retains their source identities and passes
only the count to the signature.

```go
slots, err := spec.Bind(len(children)) // 4 for this occurrence
if err != nil {
    return fmt.Errorf("host %s: %w", host.Path, err)
}
```

The result, `signature.Slots`, holds the count and an immutable range for
each role. The end index is excluded, just as in a Go slice.

| Role | Positions in this occurrence | Go argument | Starlark argument |
| --- | --- | --- | --- |
| `heading` | 0 | `r.Items[0]` | `r.args.heading` |
| `entries` | 1, 2, 3 | `r.Items[1:4]` | `r.args.entries` (three handles) |

Another occurrence with two children uses the **same signature** and
gets its **own slots**, with `entries` spanning `[1,2)`. A lone heading
fails here because `entries` requires at least one child.

**3. The service binds prepared blocks to those positions.** At this
point a count alone is insufficient. The service checks each prepared
block against the recorded source child, applies any permitted producer
substitution and gives the ordered blocks to `compose.NewContainer`.
It passes the slot mapping to the formatter constructor. The container
holds the actual blocks. The formatter only needs to remember the ranges.

**4. The callback reads its arguments on every trial.** Both
`MeasureRequest` and `ComposeRequest` carry `r.Items`. A formatter that
keeps the mapping in `f.slots` can call `f.entries(r.Items)` in either
method. For this occurrence the helper returns `r.Items[1:4]`.

```go
func (f listFormatter) entries(items []compose.Content) ([]compose.Content, error) {
    start, end, ok := f.slots.Range("entries") // 1, 4, true
    if !ok || len(items) != f.slots.Count() {
        return nil, compose.ErrInvalidContent
    }
    return items[start:end], nil
}
```

An unknown role yields `ok == false`. A declared optional role with no
child yields `ok == true` and `start == end`. The Starlark adapter uses
the same ranges to select handles from `r.items`. Neither callback needs
to find the children in the document again.

### The service and the formatter factory

The `tyse-api/extensions` package needs only two operations from
a formatter implementation. A Go author can supply them directly.
`Module.BlockFormatter()` supplies them for a script.

```go
type FormatterFactory interface {
    Signature() signature.Spec
    NewFormatter(signature.Slots) compose.ContainerFormatter
}
```

The service reads the factory's signature and calls `spec.Bind` once for
each occurrence. It calls `factory.NewFormatter(slots)` only after all
producers have succeeded. The same service handles both languages.
Go clients that already supply their own containers and callbacks can
continue using `compose` directly.

For direct calls to `NewFormatter`, use slots bound to the factory's
signature. [`slots.Matches(spec)`](../signature/signature.go) compares
the ordered role names and cardinalities. Independently constructed
equivalent signatures match. A range alone cannot tell a required block
from an optional one that happens to be present. The Starlark factory
checks the mapping once. If it is incompatible, either callback returns
`compose.ErrInvalidContent` before running the script. The callback also
checks the actual item count against the bound occurrence.

## Binding an authored occurrence

The application passes the service the document and its observations in
source order. Each observation identifies a host and the definition the
application selected for it. Ordinary children remain in the document.
A different application can recognise a different HTML convention and
use exactly the same service.

1. **Declare before preparation.** The service checks that the observations
   belong to this document, validates ancestry and permitted nesting,
   and collects each host's participating direct children. It excludes
   suppressed and routed elements, binds the signature to the remaining
   count and reports any mismatch at the host. The service returns
   declarations for the whole document, including any producer prefixes
   needed for preparation.
2. **Prepare once.** The application supplies the declarations' prefixes
   to `content.PrepareWithPrefixes`. It passes the resulting snapshot,
   session and fitter to the service's `Declarations.Bind`. This is the
   document-wide operation. The earlier `spec.Bind` assigned positions
   for just one occurrence.
3. **Check the prepared arguments.** The service extracts each direct
   block from its exact whole parent. It verifies preparation, source
   identity, order and count across the entire batch before running any
   producer. Visible text between blocks may introduce an anonymous item.
   Reject that mismatch even if the source count passed. Inline styling
   inside a participating paragraph is preserved.
4. **Run producers and bind formatters.** The service substitutes each
   permitted child producer's checked sequence into its original slot,
   preserving its prefix and keeps. Only document hosts get separate
   interiors. For each formatter, the service creates a container with
   the final inputs, calls `container.BindInterior(host)` and registers
   the callback under the same container capability. The returned
   `Bindings` exposes the interiors, the formatter executor and a
   `Close` method. A failure discards the batch.
5. **Try layouts.** The application passes the interiors and executor to
   the paginator. Each formatter trial returns a complete, indivisible
   arrangement. A failed page attempt supplies no candidate. The
   [paginator](../../pagelayout/document.go) selects one complete span
   at a time. If a later span fails, the result is incomplete and retains
   earlier selections and the state for a retry while the session is live.
6. **Publish the document.** Pagination delivers no pages itself. For
   whole-document output, the application checks that pagination returned
   no error and `result.Complete()` is true. It closes the bindings before
   the preparation session on every exit. [TySE](../../tyse/internal/typeset/pagination.go)
   passes the selected spans to shipout only after both closes succeed.

The [authored arrangement restrictions](../../pagelayout/content/arrangement.go)
still apply. Naming slots introduces no general DOM traversal, nested
formatter dispatch, inline argument extraction or permission to skip
children. A repeated role groups handles for access. It does not keep
blocks together or make a formatter fragmentable.

## The Starlark bridge

A trusted, already evaluated module supplies a frozen declaration and two
callable exports. The declaration describes the input roles once. This
example runs [unchanged in the integration test](../../tyse-starlark/testdata/glossary.star).
It gives the glossary formatter a measured choice between row and
stack. It reserves a 3 mm gutter in a row. The formatter owns that
spacing rule, so the document supplies only the two styled paragraphs.

```python
inputs = (blocks.one("term"), blocks.one("definition"))
gutter = mm(3)

def plan(r):
    a = r.intrinsic(r.args.term)
    b = r.intrinsic(r.args.definition)
    left = a.max_content
    if left > px(0) and 3 * left <= r.width:
        # Use the same rounded origin as hbox for the definition.
        advance = compose.extent(left, gutter, px(0))
        right = compose.remaining(r.width, advance, px(0))
        if right > px(0) and right >= b.min_content:
            bounds = compose.widths(compose.extent(advance, px(0), b.min_content),
                                    compose.extent(advance, px(0), b.max_content))
            return bounds, left, right
    bounds = compose.widths(max(a.min_content, b.min_content),
                            max(a.max_content, b.max_content))
    return bounds, r.width, None

def intrinsic(r):
    bounds, _, _ = plan(r)
    return bounds

def compose_box(r):
    _, left, right = plan(r)
    term = r.layout_at(r.args.term, left)
    if right == None:
        return compose.vbox(term, r.layout_at(r.args.definition, r.width))
    return compose.hbox(term, compose.hspace(gutter),
                        r.layout_at(r.args.definition, right))
```

The two cutoffs are inclusive. The term may take up to a third of the
offer, and the remaining track must fit the definition's minimum width.
`hbox` rounds the origin after each advance to layout precision. Using
that same origin for both the remaining track and the intrinsic bounds
keeps measurement and packing consistent even with a fractional gutter.

A [different module](../../tyse-starlark/testdata/entries.star) declares
`inputs = (blocks.one_or_more("entries"),)`.
Both exports can iterate over `r.args.entries`, even when it contains just
one block. The [executable Go example](../../tyse-starlark/example_blocks_test.go)
binds that script to two sections of different lengths. The same adapter
handles the glossary and [a body with an optional note](../../tyse-starlark/testdata/note.star).

### From declaration to callback

1. **Once per module**, set a positive `Config.MaxSteps` before calling
   `Runtime.Eval`. Call [`Module.BlockFormatter()`](../../tyse-starlark/blocks.go)
   on the frozen module. It reads the `inputs` tuple of `blocks`
   declarations, builds the shared signature and checks that `intrinsic`
   and `compose_box` are callable. It returns an `extensions.FormatterFactory`.
   A module evaluated with the unlimited default cannot supply this factory.
   A Go formatter can construct its signature directly.
2. **Once per occurrence**, the extension service binds the factory's
   signature. After production, `factory.NewFormatter(slots)` pairs the
   frozen module with that occurrence's slot mapping. The bridge never
   parses HTML or counts source children.
3. **Once per callback**, verify the count and create a fresh
   [formatter scope](../../tyse-starlark/internal/formatter/scope.go)
   from the exact `r.Items`. Expose the ordered tuple as `r.items` and
   the role mapping as a read-only `r.args` view over those same handles.
   In the example, `r.args.term == r.items[0]`. Unknown attributes fail.
   Scope closure invalidates both access paths and any saved service
   methods. A retained tuple cannot prolong the right to use a handle.
   The next callback, even for the same host and width, gets fresh handles.

| Export | Meaning of `r.width` | Services | Required result |
| --- | --- | --- | --- |
| `intrinsic(r)` | Containing width, possibly zero | `r.intrinsic(item)` | Finite widths with `0 <= min_content <= max_content` |
| `compose_box(r)` | Positive content width after resolving host edges | Measurement and `r.layout_at(item, width)` | One native box exactly as wide as the offer |

Native measurement remains an optional Go capability. Both Starlark
entry points require both exports. Only [`TwoBlockFormatter()`](../../tyse-starlark/formatter.go)
exposes `r.params.gap`. Only `BlockFormatter()` exposes `r.args`.
Either callback may run first or repeatedly. Recompute the decision for each
offer. Use the existing length and [packing helpers](../../tyse-starlark/internal/formatter/geometry.go)
for layout precision. Native execution verifies one intact result from
this trial for every input, including empty blocks. Identical geometry
cannot substitute for a missing child.

### Lifetimes and failures

| Lifetime | State that may be kept | Boundary |
| --- | --- | --- |
| Definition | Checked signature, frozen module and callable names | Shared across occurrences without document state |
| Occurrence | Source identity, slot ranges and formatter instance | One host in one document. Prepared inputs and capability belong to its native binding. |
| Invocation | Opaque handles, named view, width and borrowed services | One synchronous measurement or composition. Close the scope on every exit. |
| Selected output | Frozen native pages and retained paint resources | Close formatter execution before the preparation session. Shipout can proceed after both close. |

Preserve the [execution rules](EXECUTION.md) and [runtime checks](../../tyse-starlark/runtime.go).
Use the caller's context, a fresh thread and a finite interpreter step
budget for each script call. Native work limits still apply. Keep the
first failed service call even if the script ignores it. Preserve its Go
cause alongside the script traceback. Report a bad signature at the module,
a bad count at the source occurrence, and a bad prepared child at its slot.
Declaration and binding each return a complete batch or none.
A failed layout trial leaves the live bindings available for another offer.

[`Bindings.TrialError`](../extensions/errors.go) uses the formatter's
capability to identify the host. If the first failure occurred while
measuring or laying out an admitted child, [`compose.TrialSlot`](../compose/errors.go)
supplies its original input position. Script errors before child access
and invalid output after successful child layouts leave `CallError.Slot`
at `-1`.

## Module boundaries

**The application chooses which extension runs. The API binds and checks
the call. The bridge translates the call for Starlark.**

| Owner | Responsibility |
| --- | --- |
| [`tyse/internal/extensions`](../../tyse/internal/extensions/README.md) | TySE's official Go definitions, job selection, the meaning of `data-tyse` and other application attributes, and user-facing explanations of errors. |
| [`tyse-api/extensions`](../extensions/README.md) | Reusable service for declaring occurrences, binding signatures, staging prepared arguments, managing callback execution and locating failures in the source. |
| [`tyse-api/signature`](../signature/signature.go) | Immutable role declarations, count validation, slot compatibility and range lookup shared by Go clients and the Starlark bridge. |
| [`tyse-api/compose`](../compose/hooks.go) | Native contracts, admission, capabilities, services and result validation. Existing request types stay unchanged. |
| [`tyse-starlark`](../../tyse-starlark/README.md) | Script declaration syntax, module checks, factories, scoped views and conversion of script results to native widths and boxes. |
| [`pagelayout`](../../pagelayout/README.md) and its content layer | Styled source identity, preparation, fitting and page selection. |

The service imports `signature`, `compose` and the layout and content
contracts it needs. It has no dependency on TySE or Starlark.
`signature` needs no engine imports. Neither `compose` nor `flow` needs
to import either new package.

### What moves out of `tyse/internal/extensions`?

The [TySE adapter](../../tyse/internal/extensions/README.md) handles
application policy. The [public service](../extensions/README.md) owns
the reusable checks and binding operations.

| Code | API service | TySE |
| --- | --- | --- |
| [`selection.go`](../../tyse/internal/extensions/selection.go) and [`definitions.go`](../../tyse/internal/extensions/definitions.go) | Check the implementation kind, required callbacks and whether a permitted direct child is a producer. | Choose shipped definitions, enabled names and which child producers a definition permits. Validate job options. |
| [`markers.go`](../../tyse/internal/extensions/markers.go) and [`declarations.go`](../extensions/declarations.go) | Verify document identity, main-flow membership, ancestry and nesting. Collect children, bind roles and gather prefix declarations. | Recognise markers while loading HTML, resolve names, interpret application attributes and pass the selected occurrences to the service. |
| [`arguments.go`](../extensions/arguments.go) | Recover whole prepared children through their parents. Verify each slot and preserve the exact handle for a nested producer. | Supply the prepared document. |
| [`production.go`](../extensions/production.go) and [`binding.go`](../extensions/binding.go) | Run producers, substitute sequences, construct formatters, bind interiors and manage the execution and its cleanup as one batch. | Connect the returned bindings to pagination and close them before the session. |
| [`errors.go`](../extensions/errors.go) and `Bindings.TrialError` | Preserve the cause and identify the operation, occurrence and offending slot or attribute when known. Map trial failures back by capability. | Explain the error in application terms, including any advice about command-line options. |

TySE resolves one marker at a time. An unknown or disabled name fails
immediately. A selected definition can report an
[`AttributeError`](../extensions/errors.go) so the service checks nesting
before reporting an invalid attribute. The service then collects
participating elements, assigns roles and records any prefix. It verifies
the actual blocks after preparation. TySE never counts raw HTML children.

The [renderer](../../tyse/internal/typeset/pagination.go) keeps ownership
of the preparation session, pagination and delivery. The service exposes
the lifetime of its bindings through `Close`. TySE's script discovery
mechanism is outside this proposal. The examples add no shipped definitions.

### Producers and compatibility

An authored producer could use the same role mapping to group a prepared
heading with its first paragraph. Hugo can supply both blocks. The
typesetting decision is where breaks are legal. Existing Go producers
that declare a generated prefix still do so before preparation. The
prefix remains separate from the authored slots. Preserve the existing
`ProduceRequest.Parameters` field for Go clients. It has no role in the
new signature.

A future scripted producer needs its own contract for preparation and
ordered coverage through `Prefix`, `Keep` and `Sequence`. This draft
covers the formatter bridge only. Additional execution kinds and TySE's
script discovery mechanism remain separate decisions.

## What would demonstrate the design?

1. Bind a pair, a body with an optional note and a nonempty sequence in
   Go and Starlark using the same rules. Exercise one and several entries.
   Reject duplicate names, ambiguous roles and count errors before layout.
   Reject incompatible slots passed directly to the script factory.
2. Run two occurrences of the same formatter with different counts in
   one document. Check suppressed children, direct text, an empty child
   and a permitted producer substitution. A later failure must leave no
   partial declarations, bindings or page candidate. At a span boundary,
   verify that earlier selections survive, the failed span can be retried
   and the application withholds delivery until the document succeeds.
3. Use a styled term and definition at wide and narrow offers. Compare
   measured bounds and selected glyph placement with a native reference.
   Check both cutoffs independently and a row with a rounded gutter.
   Alternate offers and exercise composition before measurement. Reject
   foreign or expired handles, omitted children and duplicate results.
4. Keep the existing [two-block scripts](../../tyse-starlark/testdata)
   and their lifetime and integrity tests passing through the compatibility
   entry point. Prove a new signature requires no new Go adapter, HTML
   parser specific to that formatter or changes to the layout engine.
   Use different script factories alongside a Go formatter in one document.
5. Have an [independent Go client](../internal/integration/independent_client_test.go)
   identify occurrences using its own markup and use the public service
   for declaration and binding. Check that it gets the same prepared
   arguments and source locations for failures without importing TySE
   or implementing its own extraction and staging. Keep TySE tests for
   marker selection, diagnostic presentation and renderer integration.
