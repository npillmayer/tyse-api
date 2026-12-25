# Integrating Go extensions into TySE

**Stage B1 · Design and implementation.** An author marks an HTML
element as an extension call. TySE supplies the participating children
as prepared `compose.Content` values. The extension combines them into
**one new `Content` value for the element's interior**. The host retains
its place in the document and its CSS decoration.

**Implemented through [B1.3](#b13--keep-two-authored-paragraphs-together).**
The Go producer can return the original authored paragraphs in order
and keep some or all of them together. Integration tests play the role
of the application. The two examples below show the eventual targets.
The generated heading and the columns arrangement are still proposals.

| Extension | Result constructed once per occurrence | What happens when the frame changes |
| --- | --- | --- |
| [Admonition](#the-admonition) | A sequence with a generated heading kept together with the first authored paragraph | The fitter wraps the text, respects the keep and can continue later paragraphs in another frame. |
| [Columns formatter](#the-columns-formatter) | A responsive container with two authored blocks and a gap | The formatter lays out both children at the offered width and returns one indivisible row for that trial. |

The design combines **declarative composition** for reading order and
page breaks with **user-defined formatters** for spatial arrangements.
The [implementation milestones](#recommended-sequence-for-b1) test each
part separately before placing an admonition inside a column.
[Stage B2](OUTPUT-EXTENSIONS.md) remains deferred.

## Composing prepared content

A [prepared paragraph](../../pagelayout/doc/API.md#content-and-boxes)
already has its styles, fonts and base shaping. Its line breaks are still
undecided. The admonition can keep it with a heading and the columns
formatter can give it a narrower line measure. Both can work with the
same immutable [`Content`](../compose/content.go).

| Operation | Inputs → result | Example |
| --- | --- | --- |
| Logical composition | `Content… → Content` | Describe reading order, a keep or a deferred arrangement. |
| Layout | `Content × constraints → Box` | Lay out a child at the width of one column. A partial fit also needs an exact remainder. |
| Geometric composition | `Box… → Box` | Pack finished children with [`HBox` or `VBox`](../compose/box.go). |

### What must the engine understand?

The fitter needs to know **where it may break**. An extension can decide
**how to arrange the children** of an indivisible interior.

The table uses shorthand. [`Execution.ProduceInterior`](../compose/README.md#return-the-authored-paragraphs)
offers `Sequence` and `Keep` on the callback's services. Both return
`Content` without choosing a width. `Arrange` is proposed.

| Operation | What the result describes | Who acts on it |
| --- | --- | --- |
| `Sequence(a, b, …)` | An ordered group of blocks with their paragraph boundaries, styles and break constraints intact. | The structural fitter considers ordinary legal breaks. |
| `Keep(a, b, …)` | A sequence that must fit wholly in one frame. Lines may wrap. | The fitter excludes every break within and between the members. |
| `Arrange(formatter, a, b, …)` | Ordered children and a reference to a user-defined formatter. | The formatter lays out the interior at the requested width. The paginator can place or defer the whole result. |

`Sequence` and `Keep` are declarative. The fitter can inspect the
constraints, offer alternative breaks and resume inside an unkept paragraph.
Grouping a sequence adds no CSS wrapper or spacing. A finished `VBox`
already fixes the lines inside each child, even if it admits cuts between
children. See the [worked comparison](CONTENT-IN-CONTENT.md).

`Arrange` records which procedure to call later. The engine knows one
formatter protocol. Extensions can implement as many arrangements as
they need without adding an enum case to the engine. B1 keeps each
arranged interior in one frame. Reflow across frames would require a
way to describe legal breaks and resume at a new width. Cuts between
finished child boxes cannot resume a paragraph at a new line measure.

### Lessons from Typst

The [composition examples](Typst-Content-Composition.md) and the
[account of realization and layout](typst-language-and-extensibility.md)
suggest three useful rules for TySE.

1. **Make results usable as arguments.** A helper can return a complete
   warning and another helper can place it in a column. For distinct
   inputs, `Sequence(Sequence(a, b), c)` and `Sequence(a, Sequence(b, c))`
   should have the same reading order and legal breaks. This freedom to
   regroup stops at a keep, a styled host or a formatter boundary.
2. **Carry the arrangement rule with the content.** Typst's `stack` and
   `grid` describe how children belong together. In TySE, “place these
   side by side, equally wide, 12 px apart” fixes the rule while leaving
   the paragraphs fluid. Each trial freezes one possible row into a box.
3. **Favor construction over general tree editing.** A producer can
   surround a paragraph with other content and preserve its style runs
   without reconstructing the paragraph.

Typst can compose text before shaping. B1 can leave that work to the
engine and keep khipu private. Changing fonts or merging paragraphs
would involve editing styled text and preparing it again. Inserting a
page number into a running header raises a separate question about
[placement-dependent text](../../pagelayout/doc/API.md#semantic-content-transformation-and-context).

## The admonition

A maintenance guide contains a warning about a particular file. The
author knows the filename and the instructions. The extension supplies
the presentation shared by all such warnings.

```html
<p>Before updating the catalogue, check the following.</p>
<section data-tyse="admonition" class="warning" data-title="Warning">
    <p>Save a copy of <strong>catalogue.db</strong> before replacing it.</p>
    <p>Verify that the backup can be opened.</p>
    <p>Store the backup on a separate device.</p>
</section>
<p>Continue when the copy is complete.</p>
```

The producer receives three authored paragraphs, `P1`, `P2` and `P3`.
Today it can return `Sequence(Keep(P1, P2), P3)`. The section opens
with all of P1 and P2. The title is an unused parameter. The
[measured example](#b13--keep-two-authored-paragraphs-together) uses
a longer P2 to make the change in page breaks visible.

**Proposed heading.** Only the heading `H` needs new text preparation.
Give it the title from `data-title`, a heavier weight derived from the
section's text style and a fresh generated origin.

```text
H       = PrepareText("Warning", headingStyle, generatedOrigin)
opening = Keep(H, P1)
warning = Sequence(opening, P2, P3)
```

The existing [`ContentProducer`](../compose/hooks.go) receives
`Inputs []Content`, string parameters and scoped services. It returns
`(Content, error)`. [`ProduceInterior`](../compose/execution.go) currently
requires every supplied block exactly once in order and rejects text
preparation and nested producer calls. The heading would need a way
to join the prepared body.

### What the fitter sees

This is a hypothetical layout for the proposed heading. Suppose it
needs 24 px and the first paragraph 48 px at the current width. Lengthen
`P2` to force a continuation. The table measures space inside the host.

| Frame | Fit decision | Material still to place |
| --- | --- | --- |
| 1, with 50 px left | Defer the entire 72 px opening. | The original warning |
| 2 | Place the opening and the first few lines of `P2`. | The exact remainder of `P2`, then `P3` |
| 3, narrower | Reflow the rest of `P2`, place `P3` and close the section. | The following document text |

As with [`Selection.Rest()`](../compose/content.go), the engine remembers
exactly where to resume inside `P2`. It also knows that the section has
already opened and still needs its closing edge. The producer runs once.
Check that the heading appears once, the filename retains its emphasis
and source range, and the following paragraph appears once after the
warning. If no frame can hold the opening, report the failure and
preserve the keep.

### What changes from the earlier example?

The [existing example](../compose/structure_example_test.go) uses an empty
`<section data-tyse-structure="backup"></section>`. Its resolver supplies
**all** the paragraphs. The [three-frame proof](../compose/testdata/proof/structured-document.svg)
demonstrates keeps and continuation for that case.

[`Paragraphs` and `KeepTogether`](../compose/structure.go) group
unprepared declarations for [`content.Structure`](../../pagelayout/content/structure.go).
Copying `P1` into such a declaration would give it a generated identity
and a single text style, losing the association between the filename,
its emphasis and the source bytes. The [authored binding](../../pagelayout/content/README.md#bind-an-authored-interior)
preserves P1 itself. Both paths use the same [structural keep rules](../../css-box-layout/doc/Fitting.md#paragraph-keeps).
Each host currently has one kind of paragraph owner. A generated heading
and an authored body in the same host would mix the two.

## The columns formatter

```html
<div data-tyse="columns" data-gap="12">
    <div><p>Save the original catalogue.</p></div>
    <div><p>Verify the copy before installing the update.</p></div>
</div>
```

The author chooses the contents of each side independently. The closest
Typst analogy is a two-cell `grid`. Typst's `columns` flows a single
stream through successive columns.

The extension implements `TwoColumns`. It chooses two equal widths,
aligns the tops and uses the taller child to determine the row height.
The children remain ordinary blocks. For the first experiment, use
auto widths and zero margins, borders and padding. The gap is in CSS pixels.

```text
columns = Arrange(TwoColumns{Gap: 12}, left, right)    // Content, once

// Inside TwoColumns.Compose for one trial
w = (contentWidth - Gap) / 2
row = HBox(Layout(left, w), HSpace(Gap), Layout(right, w))  // Box
```

| Host content width | Left child | Gap | Right child |
| ---: | ---: | ---: | ---: |
| 412 px | 200 px | 12 px | 200 px |
| 272 px | 130 px | 12 px | 130 px |

The engine may request intrinsic measurements separately. For the first
proof, leave too little height for the indivisible row in the 412 px
frame. In the next frame, lay out the original children again at 130 px
each. Check that the text rewraps, only the selected row appears, and
neither child also appears in ordinary vertical flow.

### Where does the procedure live?

Keep the immutable declaration in `Content` and the executable Go
formatter in the job's [`compose.Execution`](../compose/execution.go).
For example, two occurrences can share the HTML name `columns` and use
different gaps. Each gets its own [capability](../../css-box-layout/layout/extension.go),
an opaque identifier that survives copying.

```text
Content for one occurrence             Bindings for this job
  children = [left, right]
  formatter = K1 ────────────────────► K1 → TwoColumns{Gap: 12}
                                       K2 → TwoColumns{Gap: 20}
```

In caller-managed layout, [`NewContainer` and `FormatterBinding`](../compose/hooks.go)
already separate the declaration from its implementation.
[`NewContainerContent`](../compose/block.go) wraps the declaration and
its children as `Content`. The proposed `Arrange` would let a producer
request both a declaration and a binding. Today `NewExecution` takes
its bindings up front. How to collect new bindings during construction
and make them available before layout is an open implementation decision.

The existing [formatter interfaces](../compose/hooks.go) separate two
requests.

- `IntrinsicFormatter.Intrinsic` supplies intrinsic widths when required.
  Its services allow measurement only.
- `ContainerFormatter.Compose` receives the resolved content width and
  temporary services to lay out complete children. It returns one box
  with that allocation width.

Neither request advances the document. A formatter must tolerate
repeated calls in any trial order. A [real-font test](../internal/integration/hook_test.go)
exercises this protocol with an HTML block and a generated caption.

### What changes in document flow?

The missing step is to do this for **the host's own children during
pagination**. Today's [responsive document binding](../../pagelayout/content/container.go)
accepts whole, independently generated paragraphs. The document fitter
holds its preparation session during callbacks. Re-entering that session
through the public service encounters
[`content.ErrSessionBusy`](../../pagelayout/doc/API.md#responsive-boxes-in-document-flow).
The engine needs to authorize measurement and layout of these specific
children during a trial while retaining control of the parent.

The row tests one idea behind a flex layout extension. Full CSS Flexbox
also needs property validation, flex item generation and sizing rules.
The [current CSS profile](../../pagelayout/doc/CONTENT-LOADING.md#supported-html-and-css)
checks display values before the extension resolvers run. The example
uses ordinary blocks and an explicit marker. See the [flex formatting
discussion](../../pagelayout/doc/API.md#container-formatting-and-page-arrangements).

## How a name reaches a Go implementation

Today [TySE](../../tyse/go.mod) has no dependency on `tyse-api` and
its [CLI](../../tyse/internal/cli/cli.go) has no extension selection.
The proposal combines a naming convention in HTML with explicit
registration in the application.

| Decision | Proposed owner | Example |
| --- | --- | --- |
| Register an available implementation | The Go application | Associate `columns` with a formatter compiled into TySE. |
| Enable an extension | The typesetting job | Make `columns` available for this publication. |
| Invoke it at a particular place | The document author | Mark a `div` with `data-tyse="columns"` and supply two children. |

For the first experiment, use one name per marked element and one
implementation per enabled name. The extension interprets `data-title`
or `data-gap`. CSS classes remain available for styling. Reject ambiguous
registrations and unknown names explicitly requested by a job. Keep
selection local to the job and avoid global registration in Go `init`.

The spelling `data-tyse` and the policy for an unavailable extension in
HTML remain open. Ordinary HTML processing would preserve the warning
text and stack the columns. A diagnostic would help catch misspellings.
A later selector mapping could associate `section.warning` with a Go
implementation.

## What the arguments mean

An invocation has three parts. The **host** supplies identity, attributes
and resolved style context. **Parameters** carry extension-specific values.
**Content** supplies the ordered material enclosed by the host. A call
can also have no content arguments. Keep the existing
[empty-host bindings](CUSTOM-BOXES.md) for extensions that generate
everything themselves.

### From markup to prepared arguments

1. **Recognize the call during loading.** [`content.SourceInfo`](../../pagelayout/content/document.go)
   provides attributes, text style and child IDs. The [loader](../../pagelayout/content/resolve_box.go)
   requires an empty host for its load-time bindings. The experiment
   observes the marker in `ResolveBox` and declines replacement.
2. **Construct the interior once.** After normalization and preparation,
   give the producer the participating blocks as [`Content`](../compose/content.go).
   Validate its result and bind it to the host before fitting.
3. **Try the interior at each candidate width.** The fitter considers
   breaks in a sequence or requests a box from a formatter. The paginator
   selects the result to freeze for delivery.

[Source children and layout items](../../pagelayout/doc/CONTENT-LOADING.md#from-html-to-unsized-boxes)
can differ. CSS can suppress a child, routing can assign a subtree to
another flow, and normalization can group inline runs or introduce
anonymous blocks. Even the indentation in the examples creates source
text nodes. [`Content.Items()` and `Item.Content()`](../compose/items.go)
illustrate how to inspect normalized items and obtain a bounded child
without advancing its parent.

The first proof uses direct participating block children in main flow.
It accounts for collapsible indentation and checks the mapping from the
author's blocks to layout items. It preserves inline markup within paragraphs
and rejects visible text alongside blocks. A child routed to another flow
stays there and cannot also be a main-flow argument.

### Where the engine needs to help

**Preparation ownership.** The authored paragraphs belong to the document
preparation. The [text service](../compose/text.go) owns separate
preparations for generated text. The [interior checks](../compose/sequence.go)
require all the blocks to come from the host's document preparation.
For B1.4, first investigate whether the heading can join it. Otherwise
the engine must track which service can lay out each constituent and keep
all participating sessions alive through selection.

**Structural fitting.** [TySE's renderer](../../tyse/internal/typeset/render.go)
plans the document before preparing it. After preparation the application
supplies the [checked bindings](../../pagelayout/doc/API.md#authored-paragraphs-in-document-flow)
in `PaginationConfig.Interiors`. The main fitter reads their child lists
and keeps in a private copy of the root and bound hosts. It shares the
original paragraph subtrees, preserving source order and anchors.
The fitter excludes breaks inside a keep. The paginator checks planned
forced stops against that program and scores the legal alternatives.

## Ownership and acceptance

**The engine must account for each required child exactly once.**
Preserve source order and the host's CSS edges. When accepting a logical
result, reject omitted, duplicated or foreign children, including
duplicates hidden inside nested groups. At layout time require one
intact result issued for each child in the current formatter trial.

Rejected trials consume nothing. A finished box alone cannot
[advance a parent or construct its remainder](../../pagelayout/doc/API.md#deriving-a-parent-selection-from-child-selections).
An independent [`BlockFlow`](CUSTOM-BOXES.md#where-blockflow-fits) would
put the caller in charge of a separate queue. Both examples belong in
ordinary document flow.

Keep the [existing module boundaries](API-REFACTORING.md#recommendation).

- `tyse` selects Go implementations, supplies job services and manages
  diagnostics, resource lifetimes and publication. A possible home for
  compiled-in extensions is `tyse/internal/extensions`.
- `tyse-api/compose` offers extension authors checked operations on
  content and finished boxes. Introduce new public helpers only once
  the two examples establish which operations belong together.
- `pagelayout/content` owns the association with the source document,
  preparation and coverage checks. `css-box-layout` owns normalization,
  geometry and fitting. The paginator compares alternatives and freezes
  selections. The engines remain independent of both TySE modules.

## Recommended sequence for B1

Each milestone ends in a testable result. Expand one milestone at a
time into a detailed plan. Start in [integration tests](../internal/integration/)
with explicit Go bindings, ordinary main flow and fixed frame dimensions.
Keep the existing empty-host examples passing throughout. Decide the
public API and CLI spelling once both examples work.

| Milestones | Result to review before moving on |
| --- | --- |
| B1.1–B1.2 | A producer can return the authored body unchanged, with the same page breaks and painting as ordinary HTML. |
| B1.3 | The producer keeps two authored paragraphs together and leaves later breaks available. |
| B1.4 | The admonition adds a heading and survives a page break. This is a useful stopping point. |
| B1.5–B1.6 | A Go extension controls the arrangement of the host's own children during page search. |
| B1.7–B1.8 | The two operations compose, and TySE can enable each extension per job. |

### B1.1 — Identify the authored arguments

The [argument tests](../internal/integration/authored_arguments_test.go)
load both examples as ordinary documents, record the marked hosts and
trace each participating source child to its prepared block. The warning
yields three paragraph blocks and the columns yield two enclosing blocks.
The filename retains its style and source range. Indentation, routed
children and suppressed children contribute no arguments.

**Exit check passed.** Inspecting these arguments preserves ordinary
pagination and painting at both widths. The [reference results for B1.2](B1.1-PLAN.md#reference-results-for-b12)
include a break inside the warning's second paragraph.

### B1.2 — Return the original paragraphs as a sequence

The [producer](../internal/integration/authored_sequence_test.go) returns
`Sequence(P1, P2, P3)` or nests either adjacent pair in a subgroup. Each
fresh load records one call and one accepted interior. The application
closes the producer execution and reuses the binding at both widths.
The declaration orders blocks. A selected `pagelayout.Sequence` holds
the resulting pages of a span.

**Exit check passed.** With a 150 px frame height and Gentium Plus,
all three groupings match both ordinary HTML and the B1.1 inspection
control, including the styled filename, glyph positions and source ranges.

| Frame width | Pages | Second paragraph |
| ---: | ---: | --- |
| 412 px | 3 | Four lines on page 2 |
| 272 px | 4 | Five lines on page 2 and one on page 3, resuming at byte 143 |

The [fitter probe](../../pagelayout/content/interior_fit_test.go) verifies
that CSS reads the supplied children. A second preparation of the same
document rejects the first binding. [Failure tests](../internal/integration/authored_sequence_edges_test.go)
also show that a foreign paragraph in the second warning prevents
publication of the whole set. See the [complete results](B1.2-PLAN.md#6-prove-equivalence-at-both-widths).

### B1.3 — Keep two authored paragraphs together

**Exit check passed.** The [producer](../internal/integration/authored_keep_pages_test.go)
returns `Sequence(Keep(P1, P2), P3)`. Ordinary HTML and the flat sequence
split P2 on page 1. With the keep, A occupies page 1 alone. The opening
edge, P1 and all of P2 move together to page 2. B follows P3 on page 3.

| Frame in CSS px | Flat sequence resumes P2 at | Kept, default break on page 2 | Kept, page-only break on page 2 |
| --- | --- | --- | --- |
| 412 × 200 | Byte 136 | After P2 | After P2 |
| 272 × 290 | Byte 143 | After P2 | Inside P3 at byte 22 |

At 272 px the fitter offers **both** breaks. The default policy avoids
two one-line split penalties. With `LossPolicy{Page: 1}` the longer
prefix wins and the next page resumes at “separate device.” See the
[measured pages and scores](B1.3-PLAN.md#real-warning).

A forced break before P2 conflicts with the keep. `NewPagination`
reports an error at P2 matching both `ErrInvalidRequest` and
`layout.ErrUnsupportedFit`.
With no conflicting break, both 150 px templates return `NoFit`
after A. Exhaustive search reports `SearchInfeasible` and
leaves the span entry available for retry. The flat controls succeed.

Each producer ran once and yielded one accepted binding across both
widths. The [replay checks](B1.3-PLAN.md#6-prove-the-change-with-real-fonts)
delivered 26 selections twice after session closure. All 52 shipouts
preserved text, styles, source coverage and glyphs, including the bold
filename. Producer, acceptance and typography counters stayed fixed.

### B1.4 — Complete the admonition

Introduce the generated heading and move the keep to `H` and `P1`.
Resolve [preparation ownership](#where-the-engine-needs-to-help) here.
Exercise the [three-frame example](#what-the-fitter-sees) through
ordinary pagination and painting.

**Exit check.** Prepare the heading once. Resume inside `P2` at a new
width. Verify the original emphasis, section edges and surrounding text
when painting after preparation closes.

### B1.5 — Try a user-defined arrangement in isolation

Use the two prepared blocks from B1.1 and the existing caller-managed
formatter protocol. Try a second Go formatter that stacks the blocks at
narrow widths. Decide how to collect bindings for `Arrange` before
involving the document fitter. This experiment can start after B1.1.

**Exit check.** Measure and lay out at 412, 272 and 412 px. The repeated
width gives the same geometry. Substituting the second formatter requires
no engine change. Two occurrences with different gaps remain independent.

### B1.6 — Put the columns back into document flow

Combine the host binding from B1.2 with the formatter from B1.5.
Give it scoped access to the host's children while the fitter holds
the document session. Keep the row indivisible and retain the session's
protection against unrelated calls.

**Exit check.** Force [the narrower retry](#the-columns-formatter).
Only the selected row paints. Reject missing children, results from
another trial and use of expired services. Cancellation and formatter
errors publish no partial selection. Job cleanup releases all bindings.

### B1.7 — Place the admonition in a column

Use the same producer and formatter together. Construct the inner
warning first and pass its result as the left child.

```text
warning = Sequence(Keep(H, P1), P2, P3)
panel   = Arrange(TwoColumns{Gap: 12}, warning, right)
```

**Exit check.** The unchanged formatter lays out the warning at each
column width. The outer row still moves as a unit. The same warning
in ordinary flow can still split. This checks composition without
requiring arbitrary nested HTML calls or fragmentable columns.

### B1.8 — Connect both extensions to TySE

Settle registration, job selection and unavailable-name behavior.
Connect the proven bindings to [TySE's renderer](../../tyse/internal/typeset/render.go).
Use the same selection for manual files and
[prepared publications](../../tyse/doc/PREPARED-PROJECT.md). Preserve
stylesheet order and the version 1 descriptor. Publish the checked Go
operations, examples and module boundaries in the package guides.

**Exit check.** Compare PDFs for ordinary HTML, the warning alone,
the columns alone and a document using both. Check diagnostics for
unknown names, isolation between jobs and recovery after a failed render.

On failure or cancellation, release job resources, preserve the cause
and add the extension name and source location where available. Keep
borrowed fonts alive through painting after preparation closes. Preserve
[TySE's publication guarantee](../../tyse/internal/typeset/output.go).
A failed render returns no bytes and a zero summary, leaves the previous
file intact and cannot affect a subsequent job.

## Questions to revisit

- **Fragmentation.** Which spatial arrangement actually needs to split
  and reflow across frames? Keep this question separate from the B1
  test of placing a flowing sequence inside an indivisible row.
- **Empty sequences.** Should `Sequence()` represent a neutral value
  that can be inserted anywhere without effect? `Content{}` is invalid,
  `Empty()` reports exhaustion, and a visually empty paragraph can
  still have layout obligations.
- **Editing children.** What rules would allow omission, reordering or
  repetition? Copying a handle preserves source identity. A second
  occurrence needs its own identity and a policy for anchors.
- **Public API.** Which parts of the invocation should an extension author
  see in Go? Which values can be retained? A future Starlark adapter could
  use the same boundaries once we have answers from both examples.
