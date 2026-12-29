# Extension integration

TySE turns a marked HTML element into one call with styled arguments.
A producer groups prepared content in reading order. A formatter decides
how whole children occupy a given width. Neither chooses a page. A
warning can use both operations when it is a direct child of a panel.

The [application examples](../../tyse/examples/extensions/README.md)
show how to render the same input with different selections. The
[Go examples](../compose/README.md#run-a-go-example) exercise the API
independently of TySE's marker vocabulary.

## Selection and application policy

[Compiled definitions](../../tyse/internal/extensions/definitions.go)
associate each name with its kind, argument rule, permitted direct
producer child and implementation. A job selects exact names with
repeatable `--extension` options or the Go application's
[`typeset.Options.Extensions`](../../tyse/internal/typeset/README.md#select-inputs).
The definition determines how to interpret an occurrence. Its parameters,
prepared arguments and capability belong to that occurrence.

| Selected name | Required host and arguments | Application decision |
| --- | --- | --- |
| `admonition` | A `section` with a nonblank `data-title` and one or more participating direct `p` blocks | Generate a bold heading and keep it with all of the first paragraph. |
| `columns` | A `div` with two direct blocks and `data-gap`. Each slot accepts an ordinary `div` or a marked admonition. | Use two equal tracks in a single row. |
| `labelled` | A `div` with two ordinary direct `div` blocks and `data-gap` | Choose a row or stack by measuring the label and description. |

The gap is unsigned decimal digits in whole CSS pixels, including zero,
exactly representable as a `float32`. Each occurrence has its own gap.
The [declaration checks](../../tyse/internal/extensions/declarations.go)
also require a resolved style with normal white space for the heading.

With no selection, markers are inert. Once any name is selected, every
observed `data-tyse` marker must name an enabled definition. Order is
immaterial. A selected definition may be unused. Blank, padded, repeated,
unknown or comma-separated options fail before file access (CLI exit 2).
A disabled marker, bad arguments or unsupported placement is a document
error (exit 1). A warning in a column needs both names enabled.

### Go API and TySE combinations

| Question | Go client | TySE |
| --- | --- | --- |
| How are calls discovered? | The host supplies declarations and callbacks. No particular HTML attribute is required. | The job observes `data-tyse` and resolves it against the compiled selection. |
| Which groups can a producer keep? | A checked ordered sequence can group consecutive supplied blocks and include a prepared prefix. | The admonition keeps its prepared heading with P1. |
| Which arrangements are available? | A formatter can choose its own arrangement within the [complete-child contract](EXECUTION.md#formatter-trials). | Equal columns and measured labelled blocks. |
| Can a sequence be an arrangement child? | A whole checked sequence can occupy its original direct slot. Authored arrangements cannot contain another arrangement. | Only an admonition directly inside columns. Labelled blocks cannot contain or be inside another call. |
| Who supplies empty-host material or custom queues? | The host can bind fixed, responsive or structured content, or run `BlockFlow` independently. | The three compiled definitions use authored children in the document. |

## From marker to prepared arguments

The [loader](../../tyse/internal/extensions/markers.go) observes markers
during `ResolveBox` without claiming a replacement. It preserves any
existing resolver. Routing, suppression and the repaired HTML tree
determine which source elements participate. Templates, inert content
and material routed out of the main flow supply no calls.

The application plans the document, validates occurrences and declares
any headings **before** shaping. The [renderer](../../tyse/internal/typeset/pagination.go)
calls `content.PrepareWithPrefixes` with the document, backend and the
complete set of prefixes. The document session now owns the prepared
headings and body paragraphs together.

[Argument extraction](../../tyse/internal/extensions/arguments.go)
follows the prepared residual root through ordinary static blocks.
Every step must correspond to one direct normalised block. A host may
sit under `main` and `article`. Their CSS edges reduce its offer. The
root itself cannot be the host. Indentation may collapse while visible
text between required blocks can introduce an unexpected argument.
Inline splits, anonymous wrappers on the path, atomics, tables and
positioned blocks are outside this profile.

For each host, the application extracts every participating direct
block from the same whole parent, once, in source order. The producer
gets those `Content` handles as arguments. Inline styling such as
`strong` remains inside its paragraph. An occurrence with identical
text elsewhere has its own handles. See [the wrapped article](../internal/integration/wrapped_article_test.go)
and [the supported host path](../../pagelayout/content/README.md#bind-an-authored-interior).

## The admonition

This section comes from [TySE's catalogue example](../../tyse/examples/extensions/admonition.html).

```html
<section class="warning" data-tyse="admonition" data-title="Before you begin">
  <p>Save a copy of <strong>catalogue.db</strong> before replacing it.</p>
  <p>Keep this copy on a separate device until you have checked the new catalogue.</p>
</section>
```

The title is decoded text. Its `ParagraphPrefix.Host` identifies the
section. The heading copies the resolved section text style with weight
700. The font mapping determines the face used. A standalone warning
leaves `Parent` zero, even inside an article. The application passes the
two original paragraphs to the producer. The prepared heading is
available separately through the request services.

During `Execution.ProduceInterior`, the [compiled producer](../../tyse/internal/extensions/admonition.go)
uses the following callback. The imports are `fmt` and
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
	// The request owns its slice. Replace just the first handle with the
	// kept pair, leaving the authored blocks and their styles untouched.
	r.Inputs[0] = opening
	return s.Sequence(r.Inputs...)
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

The [compiled formatter](../../tyse/internal/extensions/columns.go)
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

The [combined HTML example](../../tyse/examples/extensions/combined.html)
puts the marked section directly inside the columns host. An unmarked
`div` between the panel and the warning would make the warning a
grandchild. It could no longer occupy the required slot.

1. Set the prefix's `Host` to the section source and its `Parent` to the
   panel source. This field records the panel's claim to the child.
   The ordinary HTML parent remains a separate source fact.
2. Extract the section from the whole panel and the paragraphs from
   that exact section. [Production](../../tyse/internal/extensions/production.go)
   calls `ProduceSequenceChild` with the same admonition callback.
3. Put the **whole checked child** back in its original argument slot.
   Pass both arguments to `NewContainer` and call `BindInterior` with
   the panel. Only the panel gets an entry in `Interiors`.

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

The [labelled formatter](../../tyse/internal/extensions/labelled.go)
measures both children at the resolved content width on every offer.
It chooses a row if both conditions hold.

1. The label's `MaxContent` is positive and at most one third of the width.
2. Subtracting the label's natural width and the gap leaves positive
   space at least as wide as the description's `MinContent`.

The row reserves the label's whole natural width. Otherwise both children
get the full width and the gap runs vertically. Both arrangements are
indivisible. The threshold is a policy choice. It does not add padding
to the reported intrinsic width.

[The Go example](../internal/integration/labelled_example_test.go) uses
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
[TySE controls](../../tyse/internal/typeset/extension_labelled_controls_test.go)
and the [rendered example instructions](../../tyse/examples/extensions/README.md#compare-two-labels).
Different fonts or CSS edges can change the decision.

## Binding, page search and delivery

![The document session spans preparation, production and search. Producer services close before search, formatters and the session close before delivery.](diagrams/binding-lifetime.svg)

[Graphviz source](diagrams/binding-lifetime.dot)

TySE stages every producer result before constructing the formatters.
[Binding](../../tyse/internal/extensions/binding.go) creates a distinct
container and callback per occurrence. A failure discards the batch.
Ordinary ancestors can be shared, but bound subtrees must be disjoint.
A [mixed article](../internal/integration/wrapped_article_layout_test.go)
can therefore contain standalone warnings and panels with their own
warning children.

The renderer installs the complete set of `PaginationConfig.Interiors`
and supplies the formatter execution through `Containers`. The document
fitter lends each callback its exact child view. It can try several
widths, discard rows and retry. A forced stop that remains inside an
indivisible row is invalid even at a legal standalone paragraph break.
Only selected placements activate owning source events. See the
[stop checks](../../pagelayout/page_arrangement_stops_test.go) and
[anchor checks](../../pagelayout/page_arrangement_anchors_test.go).

The renderer requires complete pagination and successful closure of
the bindings and session before delivery. It sends selected span
sequences to `Shipout` and [paints the frozen pages](../../tyse/internal/typeset/render.go)
with the borrowed fonts still available. Replay performs no preparation,
production or formatting. [Delivery tests](../internal/integration/columns_warning_delivery_test.go)
check the retained occurrences and source coverage.

A trial failure can be traced through the capability to its marker's
source path. [TySE diagnostics](../../tyse/internal/extensions/README.md#find-a-failing-call)
retain the underlying cause. [Job isolation tests](../../tyse/internal/typeset/extension_isolation_test.go)
check that a failed or concurrent job cannot alter another job's selection.

[Design index](README.md) · [Execution](EXECUTION.md) · [PDF delivery](ARCHITECTURE.md#pdf-adapter-boundary)
