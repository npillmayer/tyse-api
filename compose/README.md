# compose

Use `github.com/npillmayer/tyse-api/compose` to turn styled material into
finished boxes. A `Content` value can be tried at several widths. A
`Selection` pairs the finished `Box()` with the exact remaining `Content`
in `Rest()`.

[Choose an entry point](#choose-how-content-enters-the-layout) or go to
[preparation](#preparation), [measurement and fitting](#measurement-and-fitting),
[callbacks](#scoped-producers-and-formatters), [document bindings](#document-bindings)
or [custom flow](#custom-block-flow). [Run the Go showcases](../internal/integration/README.md#run-the-go-showcases)
to see how a client binds callbacks to HTML.
For the distinction between prepared material and finished geometry,
see [Content and boxes](../doc/CONTENT-AND-BOXES.md).

## Run a Go example

From the `tyse-api` module root, try the [identity producer](hook_example_test.go).
It passes a 20 × 10 px box through a callback, closes the execution and
checks that the result still holds the original box. It needs no fonts
or layout backend.

```sh
GOWORK=off go test -mod=readonly ./compose -run '^ExampleExecution_Produce$' -count=1 -v
```

The [paragraph and fitting examples](example_test.go) use a
[test backend](compose_test.go) with ten-pixel ASCII cells. The
[label and panel example](hook_example_test.go) adds a supplied
[text request](text_test.go). Run either group without font files.

```sh
GOWORK=off go test -mod=readonly ./compose -run '^Example(LayoutService_.*|Content_Items|Item_Content)$' -count=1 -v
GOWORK=off go test -mod=readonly ./compose -run '^ExampleExecution$' -count=1 -v
```

Use the same test backend to [keep two authored paragraphs together](sequence_example_test.go)
or [reflow one generated warning](document_example_test.go).

```sh
GOWORK=off go test -mod=readonly ./compose -run '^Example(Execution_ProduceInterior|Container_DocumentBlock)$' -count=1 -v
```

The [authored warning](admonition_example_test.go) and
[generated paragraphs](structure_example_test.go) use the
[typography backend](warning_example_test.go) with the
[Gentium Plus fixtures](testdata/proof/README.md#supplied-group-proof).

```sh
GOWORK=off go test -mod=readonly ./compose -run '^Example(Execution_ProduceInterior_heading|KeepTogether)$' -count=1 -v
```

Go verifies each example's expected output and reports `PASS`. For
measurements and page positions in the verbose log, run the
[integration tests](../internal/integration/README.md#run-the-examples).

## Choose how content enters the layout

| What the application has | Use | Who chooses the break? |
| --- | --- | --- |
| Ordinary markup, links or styled runs | [HTML and CSS](../../pagelayout/content/README.md#load-and-route-html) | The document fitter offers legal prefixes to the paginator. |
| Finished geometry, such as a chart | [`ResolveBox`](#place-a-box-in-a-document) | The paginator places the entire box. |
| Two prepared blocks and a width you control | [`NewContainerContent` and a formatter](#try-two-column-layouts) | You can place the whole panel or retry it at another width. |
| A marked HTML block whose children need a spatial arrangement | [`Container.BindInterior`](#arrange-authored-blocks-during-page-search) | The document fitter asks the formatter for one complete interior at each trial width. The paginator can defer the whole host. |
| An empty host with an indivisible layout of generated paragraphs | [`ResolveContainer`](#reflow-a-warning-in-a-document) | The formatter builds one complete interior per trial. The paginator can defer it. |
| New paragraphs for an empty host | [`ResolveStructure`](#let-a-warning-span-frames) | The paginator chooses among prefixes that respect your keeps. |
| A marked section with its own paragraphs | [`Execution.ProduceInterior`](#return-the-authored-paragraphs) | The fitter excludes breaks inside keeps. The paginator chooses among the remaining alternatives. |
| A title and an authored body | [`PrepareWithPrefixes` and `ProduceInterior`](#keep-a-prepared-heading-with-the-first-paragraph) | The heading moves with the first paragraph. Later paragraphs can split. |
| An authored child you want to fit independently with its heading and keeps | [`Execution.ProduceSequenceChild`](#fill-a-warning-inside-a-panel) | You can request the complete child or fill successive rectangles. |
| A warning and a sibling in a two-column panel | [`ProduceSequenceChild` followed by `BindInterior`](#use-the-whole-warning-in-a-column) | The formatter places both complete children in one row. |
| A queue and rectangles you control | [`flow.BlockFlow`](../flow/README.md) | You try and accept a prefix independently of document pagination. |

## Preparation

### Host setup

[Load the HTML](../../pagelayout/content/README.md#load-and-route-html)
with `content.Load`. Pass the resulting document and your preparer to
`content.Prepare`. Keep the returned snapshot and session together.

In [ExampleLayoutService_Fill](example_test.go), `doc` is the loaded
document, `prepared` and `session` are that pair and `backend` also
implements `content.GroupFitter`. With the [typography backend](../../pagelayout/preparation/typography/README.md),
use `typography.FittingAdapter()` as the third argument.

```go
defer session.Close()
service, err := compose.NewLayoutService(prepared, session, backend)
if err != nil {
	panic(err)
}
defer service.Close()
article, err := compose.NewContent(prepared, doc.Residual().Root)
if err != nil {
	panic(err)
}
```

Choose a covered normal-flow block as the root. Creating `Content` does
no layout. Close the service before closing the session it borrows.
For documents with formatter bindings, use the
[document fitter or paginator](#arrange-authored-blocks-during-page-search)
to supply the executor during layout.

### Prepare supplied text

For a label like “Page 7”, create a text service with
`compose.NewTextService(preparer, fitter)` using compatible preparation
and fitting backends. Call `PrepareText` with a `compose.TextRequest`.
Supply literal UTF-8, one resolved style and a nonblank `Origin.Name`.
Resolve placeholders yourself before preparation.

Use `normal` or `pre` whitespace and normal line height. Configure an
explicit-marker hyphenator for manual hyphenation. When changing colour,
set both `Color` and `Foreground`. The [label test](../internal/integration/paint_text_test.go)
tries widths of 100 and 36 px from one preparation, then uses the wide
label [under an image](testdata/proof/supplied-text.svg).

Keep the text service for measurement, layout and resumption. Closing
it releases the sessions it created. Keep borrowed fonts available for
painting.

### Prepare an existing paragraph

Call `PrepareGroup` with one complete, unedited `content.GroupInput`.
Use `prepared.Input(group)` for the only child of a normal-flow owner,
even after its original session closes. To author a mixed-style paragraph,
use [`GroupFromStyledText`](../../pagelayout/preparation/typography/README.md#author-a-paragraph-with-styledtext).
The paragraph keeps its styles and source ranges. The receiver supplies
the line width and the owner's decoration is omitted.

[ExampleLayoutService_PrepareGroup](example_test.go) fits `AB` at 20 px
and resumes with `CDEF` at 40 px. [Compare the three inputs](testdata/proof/README.md#supplied-group-proof)
to see the same line breaks with real fonts.

## Measurement and fitting

Use finite, nonnegative dimensions in CSS pixels. To choose a width,
use `Intrinsic`. For a finished result at that width, use `Layout`.
To find how much fits a bounded rectangle, use `Fill`.

### Measure whole or remaining content

Call `service.Intrinsic` with a context, the content and a
`compose.IntrinsicRequest`. `Width` is the containing width for resolving
CSS dimensions. Zero is a definite width. A block's `MinContent` and
`MaxContent` include its horizontal padding and borders and exclude
its outer margins. A detached paragraph reports its natural inline widths.

Measure `Rest()` to exclude material already placed.
[ExampleLayoutService_Intrinsic](example_test.go) measures `AAAA BBB CC`
at 40 and 110 px. After the first word fits, the remaining bounds are
30 and 60 px. Measurement leaves the input available.

### Complete layout at a containing width

`service.Layout` takes a context, content and a `compose.LayoutRequest`.
It finishes the input even when the box overflows. For example, an
authored width of 300 px can exceed a 200 px offer. Inspect `Box().Info()`
for the allocation and retained bounds.

In [ExampleLayoutService_Layout](example_test.go), `Fill` takes `ABC`.
`Layout` finishes `DEFGHI` at 20 px in three lines, 30 px high.
The same suffix is still available for another trial.

### Fill and carry exact remainders

In [ExampleLayoutService_Fill](example_test.go), the [host setup](#host-setup)
creates `article` from `ABCDEFG` and provides `service`. The example uses
`context`, `fmt` and the test's `fragmentText` helper to show the selected
text. In a renderer keep `selection.Box()` for painting.

```go
remaining := article
for _, receiver := range []compose.FillRequest{
	{Width: 30, Height: 10, Policy: compose.MostProgress},
	{Width: 20, Height: 20, Policy: compose.MostProgress},
} {
	selection, err := service.Fill(context.Background(), remaining, receiver)
	if err != nil {
		panic(err)
	}
	if !selection.Progress() {
		break // No fit: the caller chooses another receiver or stops.
	}
	fmt.Println(fragmentText(selection))
	remaining = selection.Rest()
	if remaining.Empty() {
		break
	}
}
```

![The first region takes ABC. Rest carries DEFG into a narrower region, where DE and FG fill two lines.](../doc/diagrams/fill-remainder.svg)

[Graphviz source](../doc/diagrams/fill-remainder.dot)

Set `Policy` explicitly. `MostProgress` chooses the furthest logical
endpoint after complete enumeration. An optional `MaxSteps` limits
fitting work. Zero leaves it uncapped.

| Result | `Progress()` | `Box()` | `Rest()` |
| --- | --- | --- | --- |
| Prefix fits | true | Finished prefix | Exact suffix |
| Input finishes, even at zero height | true | Finished result | Valid exhausted content |
| Nothing fits | false | Invalid | Original input, available for retry |
| Input already exhausted | false | Invalid | Same exhausted input |
| Error or interrupted search | false | Invalid | Invalid |

Check the error first. On success `Rest().Empty()` means the input is
exhausted. A zero `Content` is invalid and reports `Empty() == false`.
Keep the originating service for its remainders and their children,
including untouched siblings. Starting again with `NewContent` replays
the whole source block.

### Extract and fill a block item

`Content.Items()` lists the immediate items still available. Inspect
`Item.Info()` for the original ordinal, kind and continuation flag.
In [ExampleContent_Items](example_test.go), after consuming `A` and the
first letter of `BCD`, ordinal 1 is continued and ordinal 2 (`E`) is whole.

Call `Item.Content()` on the continued `BlockItem` to fit `CD` independently.
It stops at the block's own end. The parent still has `CDE`. Repeat the
same operation on the child's items to descend through wrappers.

### Extract and fill a paragraph item

A `ParagraphItem` represents one inline group. Extract it with
`Item.Content()` and use `Fill` with the desired line measure. It keeps
its typography and inline objects. The owner's margins, borders, padding
and background stay with the block.

[ExampleItem_Content](example_test.go) starts with `ABCD` followed by `E`.
After `A` fits, the extracted block finishes as `BCD`, its paragraph
fits `BC` at 20 px, and the parent still has `BCDE`. A paragraph has no
child items. Test `Empty()` to distinguish exhaustion from an empty
paragraph awaiting layout.

### Compose finished results

Use `HBox` to align tops, `VBox` to align left edges and `Compose` for
explicit offsets. Add gaps with `HSpace` and `VSpace`. A native allocation
already includes its published margins. Preserve them when packing.
The [text and image proof](testdata/proof/README.md) combines a paragraph
with an image and a second block.

Disjoint fragments of one source can appear together. Placing two
trials covering the same source fails with `ErrOverlappingContent`.
Preparing the same group again preserves its source identity. Spacers
carry no source claim.

### Inspection, lifetime and errors

Keep `selection.Rest()` to resume. For painting alone, retain just
`selection.Box()`. A `compose.Box` is a `layout.Box`. Inspect or paint it with
[`WalkBox`](../../pagelayout/paint/typography/README.md#finished-box-assemblies)
after closing the services, keeping borrowed fonts and images live.
Use `SourceIdentity()` to match a detached source to its original.

Serialize access to shared services and backends, including `Close`.
Closing one copy of a service closes all copies. Use `errors.Is` for
`context.Canceled` and `layout.ErrFitLimit`. Use `errors.As` for the
operation and root in `*compose.Error` or the callback capability in
`*layout.ExtensionError`. Failed trials leave earlier selections usable.

## Scoped producers and formatters

Use `NewProducer` to supply content and `NewContainer` to arrange items
at a width. Create a declaration for each occurrence. Two declarations
named “columns” are distinct. Bind each declaration to its callback in
`NewExecution` for the job.

### Return a producer result

[ExampleExecution_Produce](hook_example_test.go) admits one fixed
20 × 10 px box as `input`. Here is its declaration and callback.

```go
identity, err := compose.NewProducer("identity", []compose.Content{input}, nil)
if err != nil {
	panic(err)
}
pass := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
	return r.Inputs[0], nil
})
```

Register the pair in `ExecutionConfig.Producers` and call
`execution.Produce` with the context and `identity`. Returning the exact
input preserves the box, paint and any fixed remainder. This needs no
layout service. Rewrapping the box creates a different input.

An ordinary producer may also return a prepared input, an extracted
prepared child, a newly prepared paragraph or a nested producer's result.
Register matching services in `ExecutionConfig.Services`. Set
`ExecutionConfig.TextService` for `r.Services.PrepareText` or
`r.Services.PrepareGroup`. [ExampleExecution](hook_example_test.go)
turns the parameter “AB” into a label, then lays it out in a 20 × 10 px
panel. Use `ProduceContent` when the result must be a native
`content.PreparedInput`. Responsive declarations go to a formatter.

### Format the supplied children

Bind a `ContainerFormatter` in `ExecutionConfig.Formatters`. For a direct
trial call `execution.Compose` with a context, the container and a
`layout.ContainerRequest`. The [single-paragraph formatter](document_example_test.go)
receives a container with one generated paragraph and uses the full
interior width.

```go
format := compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
	return r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: r.ContentWidth})
})
```

For several children, try widths as needed. Place one intact result from
this call for every required item, including empty ones. When formatting
a CSS host, return an allocation exactly `r.ContentWidth` wide. Keep any
overflow visible to the fitter.

For `execution.Intrinsic`, implement `IntrinsicFormatter` on the same
formatter. Its callback can measure children and nested containers.
Return finite widths with `0 <= MinContent <= MaxContent`. Measurement
without a provider returns `layout.ErrUnsupportedCapability`.

Use `r.Services` synchronously. They expire on return. Call
`r.Services.Check()` in long loops. Nested calls share cancellation and
`MaxWork`. Zero means unlimited. Return errors promptly. A failed
service call aborts the invocation and failed production releases newly
created sessions. Close the execution and its borrowed services separately.
See [callback permissions and return rules](../doc/EXECUTION.md#what-a-callback-can-do).

### Try two column layouts

Give [the Go formatters](../internal/integration/columns_formatter_test.go)
two prepared blocks and a 12 px gap. Use `NewContainerContent` and
`Execution.Fill` to test a bounded region. Run the examples for
columns and labels as [integration tests](../internal/integration/README.md#run-the-examples)
from the module root with the [font fixtures](../internal/integration/README.md#font-fixtures).

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(ColumnsExample|ColumnsDocumentExample|ColumnsWarningExample|LabelledExample|LabelledDocumentExample)$' -count=1 -v
```

In [`TestColumnsExample`](../internal/integration/columns_example_test.go),
both policies put two 200 px tracks side by side at 412 px. A 58 px
height falls just short of the required 58.59375 px. Retry with
`Rest()` in a 272 × 118 px region.

| Go formatter | Arrangement at 272 px | Height |
| --- | --- | ---: |
| `TwoColumns` | Two 130 px tracks | 117.1875 px |
| `AdaptiveColumns` | Two full-width blocks stacked below the 320 px threshold | 99.890625 px |

The [Go client](../internal/integration/columns_formatter_test.go) chooses
which formatter to bind. Both can work with the same prepared children.

### Arrange a label and description

[`LabelledBlock`](../internal/integration/labelled_formatter_test.go)
measures both children at each offer. Use a row if the label's
`MaxContent` is positive and at most one third of the width, and the space
left after the label and gap is positive and at least the description's
`MinContent`. Otherwise stack two full-width blocks.

In [`TestLabelledExample`](../internal/integration/labelled_example_test.go),
at 360 px the bold label “Requires” fits beside its description while
“Operating system” goes above it. A 540 × 58 px trial defers the whole
long-label row. At 360 × 100 px the stack fits. See also
[the measured cases](../doc/EXTENSION-INTEGRATION.md#labelled-blocks).

## Document bindings

For a host with authored children, preserve the HTML and bind a prepared
interior. For an [empty static host](#place-a-box-in-a-document), supply
its content during loading. In both cases the host keeps its CSS wrapper
and its position in reading order. Deliver the selected sequence with
`Shipout` and [`paint.WalkPage`](../internal/integration/columns_document_example_test.go).

### Find an authored host

The [showcase client](../internal/integration/showcase_document_test.go)
uses [`extensions`](../extensions/README.md) to declare hosts and bind
the whole job. The steps below describe the underlying `compose`
operations for callers who need to work directly with the handles.

1. Observe marked elements in `content.LoadOptions.ResolveBox` and return
   `layout.Box{}, false, nil` to leave the markup intact. Your application
   chooses the markers. The [example client](../internal/integration/showcase_declarations_test.go)
   uses `data-tyse`, checks each host and rejects unsupported nesting.
2. Plan the document. Declare any [headings](#keep-a-prepared-heading-with-the-first-paragraph)
   before preparation. Prepare once and start at the residual root.
3. Follow `Content.Items()` and `Item.Content()` to the whole host.
   Extract all its direct participating blocks once from that same handle,
   in source order. The [wrapped article](../internal/integration/wrapped_article_test.go)
   walks through `main` and `article`. Keep identical occurrences separate.

### Return the authored paragraphs

To keep “Save” and “Verify” together and allow a break before “Store”,
pass the three original blocks to `NewProducer`. In
[ExampleExecution_ProduceInterior](sequence_example_test.go), the callback
obtains `Keep` and `Sequence` from the request's temporary services.
The excerpt uses `errors` and `compose`.

```go
callback := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
	s, ok := r.Services.(interface {
		Sequence(...compose.Content) (compose.Content, error)
		Keep(...compose.Content) (compose.Content, error)
	})
	if !ok || len(r.Inputs) != 3 {
		return compose.Content{}, errors.New("expected three warning paragraphs and keep support")
	}
	opening, err := s.Keep(r.Inputs[0], r.Inputs[1])
	if err != nil {
		return compose.Content{}, err
	}
	return s.Sequence(opening, r.Inputs[2])
})
```

Bind the callback and document service. Call `execution.ProduceInterior`
with the context, host and producer. Put the resulting
`content.PreparedInterior` in `pagelayout.PaginationConfig.Interiors`.
The producer execution and layout service may now close. Keep the
document session open through fitting.

`Keep` protects all lines of the group. `Sequence` preserves existing
keeps and allows ordinary breaks elsewhere. Return every supplied
block exactly once in order. Within this callback, use the issued values.
Re-extracting blocks, preparing more text and calling other producers
are unsupported.

At 50 px wide, “Verify” wraps. The example offers no prefix at 20 px
high, two paragraphs at 30 px, and a choice of two or three at 40 px.
[Check the page breaks with real fonts](../internal/integration/authored_keep_pages_test.go).

### Keep a prepared heading with the first paragraph

In [ExampleExecution_ProduceInterior_heading](admonition_example_test.go)
the application reads “Warning” from `data-title`. Copy the section's
text style, set weight 700 and declare a
[`content.ParagraphPrefix`](../../pagelayout/content/README.md#prepare-a-paragraph-for-an-authored-section).
Set `Host` to the section source and leave `Parent` zero for a standalone
warning. Call `content.PrepareWithPrefixes` so the heading and body share
one session.

Give the producer only the original paragraph blocks. Add
`Prefix() (compose.Content, error)` to the callback's service assertion.
Check that the request has [at least one paragraph](../internal/integration/admonition_sequence_test.go).
Retrieve the prepared heading from the checked service `s` and keep it
with the first block. The callback owns its copy of `r.Inputs`, so it
can replace just the first entry and leave later paragraphs free to break.

```go
h, err := s.Prefix()
if err != nil {
	return compose.Content{}, err
}
opening, err := s.Keep(h, r.Inputs[0])
if err != nil {
	return compose.Content{}, err
}
r.Inputs[0] = opening
return s.Sequence(r.Inputs...)
```

Reuse the same binding for both searches. The example counts lines
across three pages. It reports `[1 5 7]` at a final width of 272 px and
`[1 5 4]` at 412 px. [Check the delivered paragraphs](../internal/integration/admonition_delivery_test.go).

### Arrange authored blocks during page search

[`TestColumnsDocumentExample`](../internal/integration/columns_document_example_test.go)
uses two marked hosts with identical text and different gaps. The
[resolver](../internal/integration/showcase_declarations_test.go)
reads `data-gap` and supplies a factory with `left` and `right` roles.
`Declarations.Bind` performs the following binding and registration
steps. Compare the [direct control](../internal/integration/columns_document_fit_test.go).

1. Pass the original children to `NewContainer`. Call `BindInterior`
   on the container with the exact host used for extraction. Stage one
   interior and one `FormatterBinding` per occurrence. Bound subtrees may
   share ancestors but must be disjoint.
2. Put the interiors in `PaginationConfig.Interiors`. Bind the formatters
   in `NewExecution` and set `PaginationConfig.Containers` to that execution.
   Keep it live through the last search.
3. The document fitter lends access to authored children. Use the exact
   `r.Items` and scoped services. Leave services using the active document
   session out of `ExecutionConfig.Services` to avoid `content.ErrSessionBusy`.
4. [Paginate the document](../../pagelayout/README.md#paginate-and-deliver-a-document).
   Check completion before delivering the selected pages. The whole row
   can move to another page and be tried again at its new width.

For a failed trial, use `errors.As` to recover the `*layout.ExtensionError`
and pass it to `compose.TrialSlot`. If the first failure came from measuring
or laying out an admitted child, the result gives its zero-based position
in the original `r.Items`, even if the formatter ignored the service error.
Other failures return `-1, false`.

At a frame origin of (13, 23), the 412 px page with a 12 px gap places
the paragraphs at x = 13 and 225. The 272 px page with a 20 px gap
places them at x = 13 and 159.

### Fill a warning inside a panel

For a warning directly inside a panel, set the heading's `Parent` to
the panel source. Extract the section from that panel and its arguments
from that section. Call `Execution.ProduceSequenceChild` to get reusable
`Content`. Rebuilding the section with `NewContent` loses its panel slot.

To try rectangles independently, keep the document service and session
open. Use `service.Fill` on the produced warning. In
[`TestColumnsWarningStandalone`](../internal/integration/columns_warning_standalone_test.go),
the first fill ends inside the second paragraph. `Rest().Items()` starts
with that continued paragraph at ordinal 2 and the last paragraph at
ordinal 3. The original warning remains available for a whole layout.

### Use the whole warning in a column

Produce each warning once, in [either or both slots](../internal/integration/columns_warning_slots_test.go).
Pass the **whole** result in its original slot. Bind just the enclosing
panel. The formatter lays out both children completely at each offered width.

![A prepared heading and the warning's paragraphs form one child. Its sibling takes the second slot. Only the enclosing panel gets a document binding.](../doc/diagrams/warning-in-columns.svg)

[Graphviz source](../doc/diagrams/warning-in-columns.dot)

In [`TestColumnsWarningExample`](../internal/integration/columns_warning_example_test.go),
`DirectChild: "admonition"` on the columns definition lets `extensions`
stage the warning and bind the panel. Page one holds A alone.
Page two holds the entire 556 × 356.265625 px row
and then B. The [wrapped article test](../internal/integration/wrapped_article_layout_test.go)
also places a separate standalone warning in the same article.

### Place a box in a document

For a fixed chart, a responsive panel or a generated sequence, start with
an empty, static block in the main flow. Keep the tags adjacent. Even
whitespace between them creates a child.

The [bookshop example](../internal/integration/paint_custom_document_test.go)
recognises `data-tyse-box="sales-chart"` in `content.LoadOptions.ResolveBox`.
It returns the finished chart, `true` and a nil error. The host supplies
the background and padding. In the [rendered page](testdata/proof/custom-document.svg),
the 476 px chart plus 24 px on each side fills a 524 px frame.

### Reflow a warning in a document

Use `ResolveContainer` for a generated warning that can change height
but must stay together.

1. Prepare distinct generated paragraphs with `NewTextService`. Pass
   them whole to `NewContainer` for each host. Return the declaration
   from `Container.DocumentBlock()` for the matching element.
2. Register the text service and formatter with `NewExecution`. Supply
   the execution in `PaginationConfig.Containers` for page search,
   `content.FitRequest.Containers` for direct fitting or
   `content.IntrinsicRequest.Containers` for measurement.
3. Keep the execution and text service live through the last trial. Use
   `r.Services.Layout` at the offered interior width. A frame that is
   too short can defer the entire warning.

[ExampleContainer_DocumentBlock](document_example_test.go) fits “Backup”
at 70 and 40 px. After 5 px padding on each side the interiors measure
60 × 10 and 30 × 20 px. [Compare two pages with real text](testdata/proof/responsive-document.svg).

### Let a warning span frames

Use `content.LoadOptions.ResolveStructure` to supply new paragraphs for an
empty host such as `<section data-tyse-structure="backup"></section>`.
Set each paragraph's resolved style, literal text and nonblank origin
name. Each paragraph needs text that survives whitespace processing.
The document session prepares the text.

In [ExampleKeepTogether](structure_example_test.go), `heading`, `p1`,
`p2` and `p3` are `compose.Paragraph` values. The helper `backupWarning`
takes a boolean `whole` and returns `(content.Structure, error)`.

```go
opening := compose.KeepTogether(heading, p1)
if whole {
	return content.NewStructure(opening, compose.KeepTogether(p2), compose.KeepTogether(p3))
}
return content.NewStructure(opening, compose.Paragraphs(p2, p3))
```

Both policies keep the heading with the entire first paragraph. Separate
keeps on the remaining paragraphs give line counts `[4 3 3]`. Allowing
line breaks within them gives `[4 5 2]`. [Compare the three frames](testdata/proof/structured-document.svg).

## Custom block flow

When you choose the rectangles, use `NewBoxContent` for fixed geometry
or `NewContainerContent` for a responsive container. `BlockOptions{}`
gives automatic width and zero outer edges. Supply `Style` and `Paint`
to customise the wrapper. Inner margins stay inside it.

Try one entry with `Execution.Fill`. For a queue, convert each custom
entry with `Content.FlowBlock()` and follow [the flow example](../flow/README.md).
Keep the original queue for retries. Accepting a trial returns the
next version with any partial entry first. For an ordinary prepared
paragraph or block, use [`LayoutService.Fill`](#fill-and-carry-exact-remainders)
directly. The [custom flow proof](testdata/proof/README.md#custom-block-flow)
shows a responsive panel after a spacer.

### Declare shallow vertical breaks

A `VBox` stays together by default. Call `WithVerticalBreaks` on an
undecorated vertical assembly without a baseline to allow cuts between
adjacent non-spacer children. Nested groups remain intact. For three
content-bearing children of heights 20, 30 and 40 px, a 55 px budget
admits prefixes of 20 and 50 px. `MostProgress` selects 50 px.

A formatter can return such an assembly. Its fixed remainder keeps
the original interior width, even in a wider receiver. A narrower
receiver may have no fit. The top edges appear on the first fragment
and bottom edges on the last. [Inspect the split panel](testdata/proof/README.md#shallow-vertical-fragmentation)
or [compare the available prefixes](../flow/block_split_test.go).

### Repeated table headers

Follow [`TestRepeatedTableHeaderProof`](../internal/integration/paint_table_test.go)
for a [native table](../../pagelayout/content/README.md#native-tables-and-repeated-headers)
with a repeatable header.

1. Lay out the whole table. Inspect it with `content.BoxTable`. Create
   a capability with `layout.NewCapability` and pass it in
   `compose.TableBreakSpec` to `NewTableContent`. Leave `Groups` empty
   to allow a break after each body row, or supply positive group sizes
   covering the body in order.
2. Register a `FragmenterBinding` for that capability in
   `ExecutionConfig.Fragmenters`. The example delegates to
   `layout.EnumerateSplits` to offer every fitting prefix.
3. Use `Execution.Fill` or put the execution in `content.BlockRequest.Fragments`
   for the queue. Supply the same capability on every continuation.

The [three regions](testdata/proof/table-fragments.svg) show three,
one and one body rows. Allow room for the header on each fragment.
Only body rows advance the input. Columns and completed cells keep
their original geometry across widths.
