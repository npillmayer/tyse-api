# Integrating Go extensions into TySE

**Historical record.** The command examples and TySE source paths below
predate the removal of the showcases. See the [current integration guide](../doc/EXTENSION-INTEGRATION.md).

**Stages B1 and C1–C3 · Design and implementation.** An author marks an HTML
element as an extension call. TySE supplies the participating children
as prepared `compose.Content` values. A producer groups the material
into a sequence or a formatter arranges it at each trial width. Both
paths install a checked `content.PreparedInterior` at the original host.
The host retains its place in the document and its CSS decoration.

**TySE ships three Go extensions.** [Render two articles](../../tyse/examples/extensions/README.md#keep-the-article-wrappers)
to try `admonition` and `columns`, or [compare two labels](../../tyse/examples/extensions/README.md#compare-two-labels)
to try `labelled`.
For the underlying Go operations, start with the following examples.
The [runnable Go example](../compose/admonition_example_test.go) adds a
heading to an authored warning and keeps it with the first paragraph.
The remainder can reflow in a narrower frame. The [columns example](../compose/README.md#arrange-authored-blocks-during-page-search)
arranges two prepared blocks at widths chosen during page search.
The [combined example](../internal/integration/columns_warning_example_test.go)
passes the whole warning to that formatter.
The [C1 labelled block](#c1--arrange-a-label-and-description) tests the
Go API independently. [C2](#c2--enable-labelled-blocks-in-tyse) follows
TySE's own implementation from a job option to the resulting PDF.
[C3](#c3--define-each-compiled-extension-once) shows where to add another
formatter that takes the same arguments.

| Extension | Result constructed once per occurrence | What happens when the frame changes |
| --- | --- | --- |
| [Admonition](#the-admonition) | A sequence with a generated heading kept together with the first authored paragraph | The fitter wraps the text, respects the keep and can continue later paragraphs in another frame. |
| [Columns formatter](#the-columns-formatter) | A host binding for two authored blocks, paired with a separate formatter binding | TySE fits two equal tracks in one indivisible row. A separate Go example can switch to a stack. |
| [Warning in a column](#b17--place-the-admonition-in-a-column) | A checked warning in its original slot beside the second block, with one binding for the panel | Both children reflow from the beginning. The panel moves as a unit. |
| [Labelled block](#c2--enable-labelled-blocks-in-tyse) | A formatter binding for an authored label and description | The formatter measures both children at each offer. It can switch between a row and a stack. |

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
and [`Execution.ProduceSequenceChild`](../compose/README.md#fill-a-warning-inside-a-panel)
offer `Sequence` and `Keep` on the callback's services. These operations
return groups scoped to the current call. The first entry point checks
the final group and returns a document binding. The second returns
the original child with the checked sequence attached as `Content`.
Neither chooses a width. `Arrange` stands for the application's
[declaration and binding steps](#where-does-the-procedure-live). There
is no public `compose.Arrange` or producer method of that name.

| Operation | What the result describes | Who acts on it |
| --- | --- | --- |
| `Sequence(a, b, …)` | An ordered group of blocks with their paragraph boundaries, styles and break constraints intact. | The structural fitter considers ordinary legal breaks. |
| `Keep(a, b, …)` | A sequence that must fit wholly in one frame. Lines may wrap. | The fitter excludes every break within and between the members. |
| `Arrange(formatter, a, b, …)` | Ordered children and a capability identifying a user-defined formatter. | The document fitter or a direct caller supplies the width. The formatter lays out the interior. The whole host can be deferred. |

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
   warning and another helper can [place it in a column](#b17--place-the-admonition-in-a-column).
   For distinct inputs, `Sequence(Sequence(a, b), c)` and
   `Sequence(a, Sequence(b, c))` have the same reading order and legal breaks. This freedom to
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
    <p>Verify that the backup can be opened and contains all expected entries.
       Check the first and last entries against the original catalogue before you install the update.</p>
    <p>Store the backup on a separate device.</p>
</section>
<p>Continue when the copy is complete.</p>
```

The extension knows the heading's text and style as soon as the application
observes the marked section. It copies the section's resolved text style,
sets weight 700 and declares the decoded `data-title` as a
[`content.ParagraphPrefix`](../../pagelayout/content/README.md#prepare-a-paragraph-for-an-authored-section).
The application prepares that heading, H, together with the document.

In this example the [producer](../compose/README.md#keep-a-prepared-heading-with-the-first-paragraph)
receives three authored arguments, P1, P2 and P3. It retrieves H
through its scoped services and returns one declaration. The
[TySE implementation](../../tyse/internal/extensions/admonition.go)
accepts any positive number of direct paragraphs.

```text
H       = Prefix()
opening = Keep(H, P1)
warning = Sequence(opening, P2, P3)
```

[`ProduceInterior`](../compose/execution.go) requires the exact H first,
kept with at least P1, followed by every authored block once in order.
The [authored-only example](#b13--keep-two-authored-paragraphs-together)
keeps P1 and P2 together. Moving the keep to H and P1 frees P2 to split.

### What the fitter sees

With Gentium Plus at 20 px, the top edge, H and P1 together need
104.890625 px. The [measured example](B1.4-PLAN.md#three-frames-with-real-fonts)
uses one main frame per page. A and B are the surrounding paragraphs.

| Page | Frame in CSS px | Selected content | Lines |
| --- | --- | --- | ---: |
| 1 | 412 × 90 | A alone. The opening and its top edge move together. | 1 |
| 2 | 412 × 170 | H, all of P1, then two lines of P2 | 5 |
| 3 | 272 × 260 | Three more lines of P2, then P3, the closing edge and B | 7 |
| Alternate 3 | 412 × 260 | Two more lines of P2, then P3, the closing edge and B | 4 |

Page 2 consumes the space after “Check the first”. The exact checkpoint
keeps the section open and resumes at byte 88 of the processed P2 text,
beginning with “and last entries”. Both final widths work from that
same checkpoint. If every eligible frame is too short to hold the
opening, exhaustive search returns
`SearchInfeasible` and leaves the span available for retry.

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
The mixed case admits exactly one generated paragraph before the
authored body. Arbitrary insertions and editing remain open.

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

The [two Go formatters](../internal/integration/columns_formatter_test.go)
use the same prepared divs with automatic widths and zero edges.
`TwoColumns` aligns the tops and uses the taller child to determine
the row height. `AdaptiveColumns` uses that same rule at 320 CSS px
and above. Below 320 px it gives each child the full width and puts
the gap between the blocks vertically.

```text
columns = Arrange(TwoColumns{Gap: 12}, left, right)    // declaration, once

// Inside TwoColumns.Compose for one trial
w = (contentWidth - Gap) / 2
row = HBox(Layout(left, w), HSpace(Gap), Layout(right, w))  // Box
```

| Formatter | Offered width | Width per child | Right child origin | Height |
| --- | ---: | ---: | ---: | ---: |
| Both | 412 px | 200 px | (212, 0) | 58.59375 px |
| Equal | 272 px | 130 px | (142, 0) | 117.1875 px |
| Adaptive | 272 px | 272 px | (0, 41.296875) | 99.890625 px |

At 412 × 58 px the row is too tall. [`Execution.Fill`](../internal/integration/columns_fit_test.go)
returns the untouched panel. Trying that remainder at 272 × 118 px
rewraps both original children and consumes the panel completely.
Both policies reproduce a fresh trial at the new width. In this
[standalone example](../compose/README.md#try-two-column-layouts) the
application chooses the rectangles. In [document flow](#what-changes-in-document-flow)
the paginator can try both receivers on the same page or carry the
pending host to a later page.

### Where does the procedure live?

Keep the immutable declaration in the container and the executable Go
formatter in the job's [`compose.Execution`](../compose/execution.go).
For example, two occurrences can share the HTML name `columns` and use
different gaps. Each gets its own [capability](../../css-box-layout/layout/extension.go),
an opaque identifier that survives copying.

```text
Declaration for one occurrence         Bindings for this job
  children = [left, right]
  capability = K1 ───────────────────► K1 → TwoColumns{Gap: 12}
                                       K2 → TwoColumns{Gap: 20}
```

**Binding decision for Go callers.** Stage one pair per occurrence
before layout. The [application helper](../internal/integration/columns_binding_test.go)
creates a fresh [`Container`](../compose/hooks.go) for the ordered
children. For a caller-managed panel use [`NewContainerContent`](../compose/block.go).
For a document use [`Container.BindInterior(host)`](../compose/interior.go)
with the exact host used for extraction. Both paths pair the declaration
with a `FormatterBinding` containing that same container and the Go
callback. The gap belongs to the callback.

Collect the pairs locally, then call `NewExecution` once with all the
bindings. If any marker, factory or binding fails, discard the set
before publishing any bindings. The execution copies the bindings.
The application may drop its copies or use them to build a second
execution. Closing one execution releases its own
references. Each declaration still describes its children and capability.
It cannot run the callback on its own.

When a column contains a produced sequence, the application stages
the two calls from the inside out. First run the producer with an idle
document service. Close that execution and use its whole result in
the container. Then create the formatter execution for page search.
The producer has no access to the formatter registry. Returning a new
arrangement from inside a producer remains an open case.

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

In a caller-managed trial, the document session is idle when
[`Execution`](../compose/hook_run.go) reserves a layout service. The
standalone panel has a wrapper of its own. In document flow the
marked div already supplies that wrapper. Two changes put the
**same formatter** to work there.

1. **Bind the original children once.** After preparation, install
   `container.BindInterior(host)` through `PaginationConfig.Interiors`.
   Set `PaginationConfig.Containers` to the execution holding the
   matching formatter. Keep [`DocumentBlock`](../compose/README.md#reflow-a-warning-in-a-document)
   for independently generated paragraphs in an empty host.
2. **Lend child access for one trial.** The document fitter already
   holds the session. It supplies [scoped operations](../../pagelayout/content/arrangement_access.go)
   for the exact ordered children, under the same reservation and page
   budget. Registering a service borrowing that session would cause
   `content.ErrSessionBusy`. During composition the formatter may try
   several widths and must place one complete result per child from
   the current call. Access expires on return.

For A, the marked div and B in sequence, a 412 × 87 px frame holds
A alone. A and the row would need 87.890625 px. The next frame is
272 × 148 px. Equal columns followed by B occupy 146.484375 px.
Substituting the adaptive callback produces a stack and B in 129.1875 px.
The [selected interior](../../pagelayout/doc/API.md#authored-arrangements-in-document-flow)
accounts for the children's owning links and supplies their only
appearance during painting. The ordinary unbound document remains
available from the same preparation.

The row tests one idea behind a flex layout extension. Full CSS Flexbox
also needs property validation, flex item generation and sizing rules.
The [current CSS profile](../../pagelayout/doc/CONTENT-LOADING.md#supported-html-and-css)
checks display values before the extension resolvers run. The example
uses ordinary blocks and an explicit marker. See the [flex formatting
discussion](../../pagelayout/doc/API.md#container-formatting-and-page-arrangements).

## How a name reaches a Go implementation

1. **The application supplies the implementations.** TySE compiles
   [three definitions](../../tyse/internal/extensions/definitions.go).
   Each pairs a name and argument rule with a producer function or a
   formatter constructor. The same list supplies CLI help and diagnostics.
   The reusable Go API accepts callbacks without prescribing HTML names.
2. **The caller enables names for one job.** Pass
   [`--extension NAME`](../../tyse/cmd/tyse/README.md#select-extensions-for-one-invocation)
   once per name or set [`typeset.Options.Extensions`](../../tyse/internal/typeset/README.md#select-inputs)
   inside TySE. A single flag enables every occurrence of that name.
   Order is immaterial. A repeated or unknown option value fails before
   opening files (CLI exit 2).
3. **The author marks each call.** A `section` uses `data-tyse="admonition"`
   and `data-title`. A `div` uses `data-tyse="columns"` or `data-tyse="labelled"`
   and a required `data-gap` in whole CSS pixels. A host can appear under `body` or
   below [ordinary main-flow blocks](#b19--keep-the-article-wrappers).
   Only a warning in a direct slot of `columns` can be a nested call.
   See the [complete marker rules](../../tyse/internal/extensions/README.md#mark-a-block).

With no names selected TySE processes the markup as ordinary HTML.
Once the caller opts in, every participating marker needs an enabled
implementation. For example, enabling only `columns` for the
[combined input](../../tyse/examples/extensions/combined.html) reports
the child section and suggests `--extension admonition` (CLI exit 1).
CSS classes remain available for styling.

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
   requires an empty host for its load-time bindings. TySE
   observes the marker in `ResolveBox` and declines replacement.
2. **Declare any heading before preparation.** Plan the ordinary document
   and collect the prefixes for the marked warnings. One document preparation
   covers their text and the original paragraphs.
3. **Construct the interior once.** After normalization and preparation,
   extract the participating blocks as [`Content`](../compose/content.go).
   For a document host, bind the producer's sequence or the formatter's
   container. For a sequence inside an arrangement, produce the child
   first and bind only its parent. Collect all bindings before fitting.
4. **Try the interior at each candidate width.** The fitter considers
   breaks in a sequence. For an arrangement the document fitter asks
   the formatter for one complete box at the resolved content width.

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

**Preparation ownership.** [`PrepareWithPrefixes`](../../pagelayout/content/prepare.go)
appends headings in host order after the original document groups.
Each heading has a separate source and shares the body's preparation
identity and session. The [interior checks](../compose/sequence.go)
admit only the handles issued for this call. During production the
extension can retrieve the prefix and group blocks. It cannot prepare
more text or invoke a nested producer. The [standalone text service](../compose/text.go)
owns separate preparations. A heading whose text depends on inspecting
already prepared children remains an open case.

**Structural fitting.** [TySE's renderer](../../tyse/internal/typeset/render.go)
plans the document before preparing it. After preparation the application
supplies the [checked bindings](../../pagelayout/doc/API.md#authored-paragraphs-in-document-flow)
in `PaginationConfig.Interiors`. The main fitter copies the affected
paths from the root to the hosts. Sequences share the original paragraph
subtrees. Arrangements use an indivisible leaf with access to the
prepared child blocks. Both preserve source order and anchors.
The fitter excludes breaks inside a keep. The paginator checks planned
forced stops against that program and scores the legal alternatives.
Preparing a heading without installing its binding leaves ordinary
pagination unchanged. The application rejects a failed set of bindings
before starting search.

## Ownership and acceptance

**The engine must account for each required child exactly once.**
Preserve source order and the host's CSS edges. When accepting a logical
result, reject omitted, duplicated or foreign children, including
duplicates hidden inside nested groups. At layout time require one
intact result issued for each child in the current formatter trial.
The [coverage check](../../pagelayout/content/extension.go) enforces
that obligation. Left and right positions and the direction of the gap
belong to the formatter and need their own geometry checks.

Rejected trials consume nothing. A finished box alone cannot
[advance a parent or construct its remainder](../../pagelayout/doc/API.md#deriving-a-parent-selection-from-child-selections).
An independent [`BlockFlow`](CUSTOM-BOXES.md#where-blockflow-fits) would
put the caller in charge of a separate queue. All three extensions belong in
ordinary document flow.

Keep the [existing module boundaries](API-REFACTORING.md#recommendation).

- `tyse` selects Go implementations, supplies job services and manages
  diagnostics, resource lifetimes and publication. Its
  [extensions package](../../tyse/internal/extensions/README.md) owns the
  compiled implementations and their marker rules.
- `tyse-api/compose` checks the extraction, callback inputs and results.
  It exposes the same producer operations for a standalone sequence and
  for a sequence used as an argument.
- `pagelayout/content` owns the association with the source document,
  preparation and coverage checks. `css-box-layout` owns normalization,
  geometry and fitting. The paginator compares alternatives and freezes
  selections. The engines remain independent of both TySE modules.

## Recommended sequence for B1

The [integration tests](../internal/integration/) exercise explicit Go
bindings, ordinary main flow and fixed frame dimensions. The
[application tests](B1.8-PLAN.md#9-compare-the-selected-pdfs) cover
selection, diagnostics and PDF publication.

| Milestones | Result to review before moving on |
| --- | --- |
| B1.1–B1.2 | A producer can return the authored body unchanged, with the same page breaks and painting as ordinary HTML. |
| B1.3 | The producer keeps two authored paragraphs together and leaves later breaks available. |
| B1.4 | The admonition adds a heading and survives a page break. This is a useful stopping point. |
| B1.5 | A Go formatter lays out the host's two children for caller-supplied rectangles. |
| B1.6 | The document fitter invokes the formatter during page search. |
| B1.7 | A formatter takes a producer's checked result as a child. |
| B1.8 | TySE can enable each extension per job. |
| B1.9 | A publication can keep its article structure, CSS and page breaks around either extension. |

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

**Exit check passed.** The [three-frame example](#what-the-fitter-sees)
matches an authored heading at both final widths, including glyphs,
colors, edge geometry and a default loss of 3,456,391. One preflight
prepares five original paragraphs and H. One producer invocation yields
a binding reusable across all the searches.

The application closes the producer execution and its borrowed layout
service before search. It closes the document session after selection
and keeps borrowed fonts live for delivery. Across [12 deliveries](B1.4-PLAN.md#8-prove-reflow-and-delivery-with-the-generated-heading)
the heading, bold filename and B appear once each. The heading maps to
the supplied title, and the filename still maps to `strong` in P1.
Replay requires no further production, preparation or fitting.

Run the [Go example](../compose/admonition_example_test.go) from `tyse-api`.

```sh
go test ./compose -run '^ExampleExecution_ProduceInterior_heading$' -count=1 -v
```

### B1.5 — Try a user-defined arrangement in isolation

**Exit check passed.** The [two-width demonstration](../internal/integration/columns_example_test.go)
measured and composed the same children at 412, 272 and 412 px. Changing
only the callback in a second execution changed the narrow row to a
stack. Both runs reproduced the first wide row. [Two sibling markers](B1.5-PLAN.md#5-prove-occurrence-and-job-isolation)
kept their own children and gaps even when the binding order was reversed.
[Replay after closure](B1.5-PLAN.md#6-check-indivisible-fit-failures-and-replay)
preserved every placement and glyph without invoking a formatter again.

Run the [guide example](../compose/README.md#try-two-column-layouts) from
`tyse-api`. The [implementation record](B1.5-PLAN.md#7-review-and-document-the-boundary)
lists the observed work and the limits of this result.

```sh
go test ./internal/integration -run '^TestColumnsExample$' -count=1 -v
```

### B1.6 — Put the columns back into document flow

**Exit check passed.** The [document example](../internal/integration/columns_document_example_test.go)
installs two independent occurrences with gaps of 12 and 20 px. The
first fits on the wide page. The second retries at the narrower width.
The [delivery tests](B1.6-PLAN.md#9-deliver-and-replay-the-selected-interior)
reproduce the selected paragraphs and glyphs after closure. Missing
or stale children, expired services, cancellation and callback failures
publish no partial row.

Run the [example](../compose/README.md#arrange-authored-blocks-during-page-search)
from `tyse-api`. The [implementation record](B1.6-PLAN.md#10-review-and-publish-the-contract)
gives the measured trials, loss and limits.

```sh
go test ./internal/integration -run '^TestColumnsDocumentExample$' -count=1 -v
```

### B1.7 — Place the admonition in a column

The [Go example](../compose/README.md#use-the-whole-warning-in-a-column)
uses the original admonition producer and `TwoColumns` formatter unchanged.
Set `ParagraphPrefix.Parent` to the panel and `Host` to the section.
Extract both children from the same panel. Call `ProduceSequenceChild`
on the section and pass the result directly to
`compose.NewContainer("columns", warning, right)`. Only the panel
gets a document binding.

**Exit check passed.** Who chooses the break depends on how the
application uses the warning.

- [Filled independently](B1.7-PLAN.md#5-return-the-checked-child-as-go-content)
  at 412 × 170 px, the warning keeps the heading with P1 and splits at
  byte 88 of P2. Its remainder can resume at 272 or 412 px. The whole
  value remains available for the arrangement.
- [Inside the panel](B1.7-PLAN.md#8-prove-deferral-page-search-and-source-ownership),
  the formatter requests a complete warning at each track width. Page 1
  holds A alone. Page 2 takes the entire narrower row and B. A failed
  trial consumes neither child. [Delivery after closure](B1.7-PLAN.md#9-deliver-and-replay-the-selected-result)
  reproduces the selected heading, paragraphs and glyphs.

This supports a paragraph sequence in any direct slot of a document
arrangement. Nested arrangements, fragmentable rows and recursive
marker evaluation remain outside the contract. Run the
[example](../internal/integration/columns_warning_example_test.go) from `tyse-api`.

```sh
go test ./internal/integration -run '^TestColumnsWarningExample$' -count=1 -v
```

### B1.8 — Connect both extensions to TySE

[TySE's renderer](../../tyse/internal/typeset/render.go) uses the same
[job selection](#how-a-name-reaches-a-go-implementation) for manual files
and [prepared publications](../../tyse/doc/PREPARED-PROJECT.md). The
version 1 descriptor and stylesheet order are unchanged. The renderer
closes the formatter execution and preparation session before painting.
It retains the fonts needed by the selected pages through delivery.

**Exit check passed.** The [four examples](B1.8-PLAN.md#11-review-and-publish-the-contract)
cover ordinary HTML, each extension and their combination. The
[failure and isolation tests](B1.8-PLAN.md#10-prove-failure-recovery-and-job-isolation)
cover diagnostics, cancellation, concurrent jobs and retry. Errors retain
the cause and identify the call where possible. A failed render returns
no bytes and a zero summary. [File publication](../../tyse/internal/typeset/output.go)
preserves the previous file.

### B1.9 — Keep the article wrappers

The [two-article example](../../tyse/examples/extensions/article.html)
places a warning in the first article and a panel containing another
warning in the second. Both articles keep their surrounding paragraphs,
styles and source identities. CSS starts the second article on a new
page. Removing the forced break allows continuous flow.

**Which parent matters?** The source parent describes where the author
put the element. `content.ParagraphPrefix.Parent` identifies the panel
whose formatter will receive a warning as an argument.

| Authored path below `body` | Source parent of warning | Prefix parent | Document binding |
| --- | --- | --- | --- |
| `main → article → warning` | Article | Zero | Warning |
| `main → article → panel → warning` | Panel | Panel | Panel |

The [path check](../../pagelayout/content/README.md#bind-an-authored-interior)
matches each authored static block to one normalized slot under the
same parent. There is no special treatment of article tags. A wrapper
between a panel and a warning prevents the warning from occupying a
direct slot. The [walkthrough](../../tyse/examples/extensions/README.md#fix-an-indirect-warning)
shows the error and the correction.

The application extracts whole items through the original ancestors and
submits one batch of disjoint document bindings. Each binding owns its
entire subtree. The checked child stays in its panel slot. The engine
copies shared ancestors once for that batch. The standalone warning
can continue at a new width, while the panel still moves as one row.
See the [Go example](../compose/README.md#arrange-authored-blocks-during-page-search).

**Exit check passed.** The [publication checks](B1.9-PLAN.md#9-compare-manual-and-prepared-publications)
compare equivalent manual and verified inputs with both stylesheet
orders. The summaries and PDF bytes agree. The [implementation review](B1.9-PLAN.md#10-review-and-publish-the-contract)
records the remaining limits.

## C1 — Arrange a label and description

The [runnable example](../compose/README.md#arrange-a-label-and-description)
changes only the label at 360 px. “Requires” sits beside the description,
while “Operating system” sits above it. At 540 px the longer label also
fits beside the description. This choice belongs to the formatter.
Page search sees one indivisible result and can retry the same content
in a different frame.

The [wrapped article](C1-PLAN.md#5-paginate-and-replay-a-wrapped-article)
shows why the choice must be made again during composition. Intrinsic
measurement at 460 px favoured a row. At the resolved 448 px width
the formatter measured both arguments again and returned a stack.
The existing callback services and host binding covered both trials.

The [C1 assessment](C1-PLAN.md#6-publish-the-example-and-assess-the-api)
separates the reusable Go operations from the work of recognizing and
binding a call in an application.

## C2 — Enable labelled blocks in TySE

Run the [same HTML twice](../../tyse/examples/extensions/README.md#compare-two-labels).
With no selection, both labels sit above their descriptions. With
`--extension labelled`, TySE measures each pair independently. At
360 px the label can use up to 120 px. “Requires” fits alongside
the description with a 12 px gap. “Operating system” exceeds the
limit, so the formatter puts the gap below the label instead.

TySE's [formatter](../../tyse/internal/extensions/labelled.go) and
the [standalone C1 client](../internal/integration/labelled_formatter_test.go)
implement the same width rule. TySE binds each call to the original
host and two direct `div` children. Its [retry test](../../tyse/internal/extensions/labelled_retry_test.go)
shows why the decision belongs to each trial. A row that missed the
first frame became a stack in the narrower second frame. The
[PDF checks](../../tyse/internal/typeset/extension_labelled_pdf_test.go)
found the same placement in manual and verified publication jobs.

## C3 — Define each compiled extension once

The [C2 inventory](C2-PLAN.md#change-inventory) counted eleven places
where adding `labelled` required a name or its own selection field.
For another formatter with the same argument rule and no nested calls,
the [C3 review](C3-PLAN.md#6-review-the-result) found **two edits in one
file** following TySE's convention. Declare the name and add its entry
to [`compiledDefinitions`](../../tyse/internal/extensions/definitions.go).
The count excludes the layout algorithm, tests and documentation.

The difference between `columns` and `labelled` illustrates the boundary.
Both require a `div`, a gap and two blocks. Only the `columns` entry
permits `admonition` in a direct slot. Each job [selects names](../../tyse/internal/extensions/selection.go)
independently. Each occurrence supplies its own gap and prepared children.
Binding constructs its formatter once. Page trials can reuse that
formatter at different widths.

The [fourth formatter test](../../tyse/internal/extensions/definitions_test.go)
gave a private job a new name, `probe`, and the labelled algorithm.
In one article the 12 px gap yielded a row and the 20 px gap a stack
at the same width. A deliberate failure in a parallel job identified
the second occurrence and its description. The CLI still accepts only
the three shipped names.

Keep the [definition list private to TySE](../../tyse/internal/extensions/README.md#add-a-compiled-formatter).
An independent Go client already supplies callbacks through `compose`.
A formatter taking three blocks would first need a new TySE argument
rule. Revisit registration if a client needs to install an implementation
into TySE at run time, for example from a project script. C3 introduces
no scripting or registration API.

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
- **Scripting.** How should a future Starlark adapter expose the Go
  contract for immutable values and callback services that expire on return?
