# Extension integration

A Go client can turn a marked HTML element into one call with styled
arguments. A producer groups prepared content in reading order. A
formatter decides how whole children occupy a given width. Page search
chooses where they fit.

[Run the three showcases](../internal/integration/README.md#run-the-go-showcases)
to follow these decisions from [HTML](../internal/integration/testdata/showcases/README.md)
to selected pages. All three live in `tyse-api/internal/integration`
tests. The [TySE command](../../tyse/README.md#content-extensions)
ships no content extensions and treats these attributes as ordinary HTML.

## Application policy

An application chooses how to discover calls, validate inputs and
associate each occurrence with a callback. The [independent Go client](../internal/integration/README.md#run-the-independent-go-client)
builds a typesetter using a different attribute, a three-block layout and
a keep without a heading. The public API requires no marker vocabulary.

The [showcase declarations](../internal/integration/showcase_declarations_test.go)
use `data-tyse` on participating main-flow elements. Each occurrence has
its own source identity, prepared arguments and capability.

| Marker | Required host and arguments | Application decision |
| --- | --- | --- |
| `admonition` | A `section` with a nonblank `data-title` and one or more participating direct `p` blocks | Generate a bold heading and keep it with all of the first paragraph. |
| `columns` | A `div` with `data-gap`. The required `left` and `right` slots each accept an ordinary `div` or a marked admonition. | Use two equal tracks in a single row. |
| `labelled` | A `div` with `data-gap`. The required `label` and `description` slots each take an ordinary direct `div`. | Choose a row or stack by measuring the label and description. |

The gap is unsigned decimal digits in whole CSS pixels, including zero,
exactly representable as a `float32`. Each occurrence has its own gap.
The [prefix checks](../internal/integration/admonition_prefix_test.go)
also require a resolved style with normal white space for the heading.

## From marker to prepared arguments

The [observer](../internal/integration/authored_arguments_test.go)
records markers during `ResolveBox` and declines replacement so the loader
retains the original children. Routing, suppression and the repaired HTML
tree determine which elements participate. An unknown marker or unsupported
nesting fails [declaration](../internal/integration/showcase_declarations_test.go).

The [document client](../internal/integration/showcase_document_test.go)
follows the [How-to](EXT-CALL-HOWTO.md#4-connect-the-host-application).

1. Plan the document. Pass the observed references and the document's
   `SourceID` to `extensions.Observations.Declare`. The resolver returns
   one `extensions.Definition` per host. The service checks nesting and
   binds each formatter's `signature.Spec` **before** shaping.
2. Pass `calls.Prefixes()...` to `content.PrepareWithPrefixes`. The session
   owns the prepared headings and body paragraphs together.
3. Call `calls.Bind` once with the snapshot, session and fitting backend.
   The service extracts the arguments, runs each producer once and
   constructs one formatter per occurrence. Each factory checks the
   ordered roles and cardinalities with `slots.Matches`. Both roles
   are required singletons, so the callbacks use `r.Items[0]` and
   `r.Items[1]` on every offer.
4. Pass `bindings.Interiors` and `bindings.Containers()` to pagination.
   Close the bindings before closing the session after the last trial.

[Argument extraction](../extensions/arguments.go)
follows the prepared residual root through ordinary static blocks.
Every step must correspond to one direct normalised block. A host may
sit under `main` and `article`. Their CSS edges reduce its offer. The
root itself cannot be the host. Indentation may collapse while visible
text between required blocks can introduce an unexpected argument.
Inline splits, anonymous wrappers on the path, atomics, tables and
positioned blocks are outside this profile.

For each host, the service extracts every participating direct
block from the same whole parent, once, in source order. The producer
gets those `Content` handles as arguments. Inline styling such as
`strong` remains inside its paragraph. An occurrence with identical
text elsewhere has its own handles. Compare the direct
[wrapped article control](../internal/integration/wrapped_article_test.go)
and [the supported host path](../../pagelayout/content/README.md#bind-an-authored-interior).

## The admonition

This section comes from [the catalogue example](../internal/integration/testdata/showcases/admonition.html).

```html
<section class="warning" data-tyse="admonition" data-title="Before you begin">
  <p>Save a copy of <strong>catalogue.db</strong> before replacing it.</p>
  <p>Keep this copy on a separate device until you have checked the new catalogue.</p>
</section>
```

The resolver supplies a `content.TextRequest` with decoded text and the
resolved section style at weight 700. The font mapping determines the
face used. The service sets `ParagraphPrefix.Host` to the section and
leaves `Parent` zero for a standalone warning, even inside an article.
The two original paragraphs become the producer's `r.Inputs`. The
prepared heading is available separately through the request services.

During `Execution.ProduceInterior`, the [example producer](../internal/integration/admonition_sequence_test.go)
groups a prepared heading with the first paragraph. The following
version uses `fmt`, `slices` and
`github.com/npillmayer/tyse-api/compose`.

```go
func composeAdmonition(r compose.ProduceRequest) (compose.Content, error) {
	s, ok := r.Services.(interface {
		Prefix() (compose.Content, error)
		Keep(...compose.Content) (compose.Content, error)
		Sequence(...compose.Content) (compose.Content, error)
	})
	if !ok || len(r.Inputs) == 0 {
		return compose.Content{}, fmt.Errorf("admonition requires sequence services and at least one paragraph")
	}
	heading, err := s.Prefix()
	if err != nil {
		return compose.Content{}, err
	}
	opening, err := s.Keep(heading, r.Inputs[0])
	if err != nil {
		return compose.Content{}, err
	}
	parts := slices.Clone(r.Inputs)
	parts[0] = opening
	return s.Sequence(parts...)
}
```

The callback edits its own copy of the input slice. Replacing the first
slot with the kept pair puts the heading first while retaining all
original blocks exactly once. `Prefix` retrieves a prepared block. It
does no new shaping. `Keep` protects both leaves and `Sequence` preserves
that keep while permitting later breaks.

The returned group is checked against the section. A standalone
`ProduceInterior` result becomes a document binding. No producer callback
is needed during page search. In [the three-paragraph comparison](FRAGMENTATION.md#a-generated-heading),
the same binding continues inside P2 at two different frame widths.

## Columns

The [equal-track formatter](../internal/integration/columns_formatter_test.go)
subtracts the gap G from the content width W, then offers each child
`(W − G) / 2` CSS pixels. Both tracks must be positive.
The children align at the top. The taller child determines the row
height. Text stays in its own child.
The row can move intact and be formatted at another width.

In [the two-occurrence example](../internal/integration/columns_document_example_test.go),
the first panel has 412 px available and a 12 px gap. Its tracks start
at page x positions 13 and 225. The second panel has 272 px and a 20 px
gap. Its tracks start at 13 and 159. The different gaps belong to the
declarations, independently of callback registration order.

The Go [adaptive formatter](../internal/integration/columns_formatter_test.go)
can switch to a stack below 320 px. This is a separate client policy.
[The narrower retry](FRAGMENTATION.md#retrying-an-indivisible-panel)
shows the consequences of supplying either formatter.

## A warning in a column

The [combined HTML example](../internal/integration/testdata/showcases/combined.html)
puts the marked section directly inside the columns host. An unmarked
`div` between the panel and the warning would make the warning a
grandchild. It could no longer occupy the required slot.

1. Set `DirectChild: "admonition"` on the columns definition. Observe
   both markers. `Declare` checks the relationship and `Prefixes` sets
   `Host` to the section source and `Parent` to the panel source.
2. During `Bind`, [production](../extensions/production.go) uses the
   section from that exact panel slot. It calls `ProduceSequenceChild`
   with the same admonition callback used for a standalone warning.
3. The service puts the **whole checked child** back in its original
   slot. The [document example](../internal/integration/columns_warning_example_test.go)
   receives just one entry in `Interiors` for the panel. The same rule
   covers [warnings in both slots](../internal/integration/showcase_document_test.go).

![The producer groups the heading and authored paragraphs. Its whole result and the sibling become two inputs to a single panel binding.](diagrams/warning-in-columns.svg)

[Graphviz source](diagrams/warning-in-columns.dot)

### Why the row moves

The [real-font fixture](../internal/integration/columns_warning_reference_test.go)
uses the three-paragraph “Warning” example, Gentium Plus at 20 px and
a 12 px gap. The following trials distinguish a usable break inside a
standalone warning from a legal break in the containing document.

| Offer, CSS px | Result |
| --- | --- |
| Warning alone, 412 × 170 | The heading, P1 and two lines of P2 fit. P2 can resume at byte 88. |
| Panel, 836 × 170 | Each track is still 412 px wide. The whole row needs 268.375 px of height. The panel stays pending. |
| Panel, 556 × 357 | Each track is 272 px wide. The complete row fits in 356.265625 px. P2 starts from byte zero. |

[Independent fitting](../internal/integration/columns_warning_standalone_test.go)
does not consume the whole child. In [page search](../internal/integration/columns_warning_pages_test.go)
the 836 × 268 px receiver also falls short. A second receiver can take
the row, including when both receivers are chained on one page.

With A before and B after the panel, [the executable scenario](../internal/integration/columns_warning_example_test.go)
uses an 836 × 297 px frame and a 556 × 386 px frame. Page one places A
in 29.296875 px. The remaining height is just short of the wide row.
Page two places the narrow row and B in 385.5625 px. The checkpoint after
A precedes the entire panel. No document checkpoint falls between the
heading and P1, inside P2 or between the two columns.

## Labelled blocks

The [labelled formatter](../internal/integration/labelled_formatter_test.go)
measures both children at the resolved content width on every offer.
It chooses a row if both conditions hold.

1. The label's `MaxContent` is positive and at most one third of the width.
2. Subtracting the label's natural width and the gap leaves positive
   space at least as wide as the description's `MinContent`.

The row reserves the label's whole natural width. Otherwise both children
get the full width and the gap runs vertically. Both arrangements are
indivisible. The threshold is a policy choice. It does not add padding
to the reported intrinsic width.

In [TestLabelledDocumentExample](../internal/integration/labelled_example_test.go)
two identical entries have different gaps. At 330 px a 12 px gap permits
a row while a 20 px gap forces a stack. At 360 px both fit as rows.
The same bindings reproduce the first result on returning to 330 px.

The direct `TestLabelledExample` control uses
Gentium Plus at 20 px, a 12 px gap and the same description with a
minimum width of 112.12890625 px. Widths below are CSS pixels.

| Offer | Label | Weight | Natural width | Result |
| ---: | --- | ---: | ---: | --- |
| 360 | Requires | 700 | 76.640625 | Row |
| 360 | Operating system | 700 | 152.6171875 | Stack |
| 220 | Requires | 400 | 71.357421875 | Row |
| 220 | Requires | 700 | 76.640625 | Stack |

At 220 px, changing weight alone moves the label across the one-third
threshold. At 540 × 58 px the long-label row needs 58.59375 px and
defers. A 360 × 100 px retry fits the 99.890625 px stack. Compare
[the independent policy tests](../internal/integration/labelled_policy_test.go),
[width trials](../internal/integration/labelled_trials_test.go)
and [document tests](../internal/integration/labelled_document_test.go).
Different fonts or CSS edges can change the decision.

## Binding, page search and delivery

![The document session spans preparation, production and search. Producer services close before search, formatters and the session close before delivery.](diagrams/binding-lifetime.svg)

[Graphviz source](diagrams/binding-lifetime.dot)

In the [article fixture](../internal/integration/testdata/showcases/article.html),
the client binds a standalone warning alongside a panel with its own
warning child. Ordinary ancestors can be shared. The bound subtrees
must be disjoint. The [walkthrough test](../internal/integration/showcase_inputs_test.go)
checks both pages, all 387 glyphs and the panel's 288 px first track.
The [wrapped article control](../internal/integration/wrapped_article_layout_test.go)
also exercises direct bindings under shared ancestors.

The renderer installs the complete set of `PaginationConfig.Interiors`
and supplies the formatter execution through `Containers`. The document
fitter lends each callback its exact child view. It can try several
widths, discard rows and retry. A forced stop that remains inside an
indivisible row is invalid even at a legal standalone paragraph break.
Only selected placements activate owning source events. See the
[stop checks](../../pagelayout/page_arrangement_stops_test.go) and
[anchor checks](../../pagelayout/page_arrangement_anchors_test.go).

The [delivery tests](../internal/integration/columns_warning_delivery_test.go)
close the bindings and session and inspect the frozen pages. Replay
retains the selected occurrences and source coverage without further
preparation, production or formatting.

TySE separately checks [error locations](../../tyse/internal/typeset/extension_failure_test.go),
[job isolation](../../tyse/internal/typeset/probe_isolation_test.go)
and [PDF publication](../../tyse/internal/typeset/probe_pdf_test.go)
with private test callbacks. Its [renderer](../../tyse/internal/typeset/render.go)
requires complete pagination and successful cleanup before delivery.

[Design index](README.md) · [Execution](EXECUTION.md) · [PDF delivery](ARCHITECTURE.md#pdf-adapter-boundary)
