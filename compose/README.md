# compose

Use `compose` to measure, lay out and fill prepared paragraphs or blocks.
A `Selection` pairs the finished `Box` with the exact remaining `Content`.
Start with a [prepared document](#host-setup), a [string](#prepare-supplied-text)
or a [mixed-style paragraph](#prepare-an-existing-paragraph). You can also
[declare paragraphs for an empty HTML block](#let-a-warning-span-frames)
before the document is prepared.

To see these operations in a typesetter, [render TySE's examples](../../tyse/examples/extensions/README.md).
TySE's [application package](../../tyse/internal/extensions/README.md)
interprets `data-tyse` and selects `admonition`, `columns` and `labelled`
per job. In your own application you choose how to recognize a host
and which Go callbacks to supply.

```go
import "github.com/npillmayer/tyse-api/compose"
```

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

## Host setup

Load and prepare source material with [`content`](../../pagelayout/content/README.md). The host
constructs the layout service from its matching preparation/session pair and an
explicit `content.GroupFitter` compatible with those preparation handles:

```go
service, err := compose.NewLayoutService(prepared, session, fittingBackend)
if err != nil {
    return err
}
defer service.Close()

article, err := compose.NewContent(prepared, root)
if err != nil {
    return err
}
```

For the [typography adapter](../../pagelayout/preparation/typography/README.md), use
`typography.FittingAdapter()` as the fitting backend. Font selection, preparation
and resource ownership remain explicit host responsibilities. `NewContent`
requires a covered normal-flow block root, such as a channel's first `Box` or
`prepared.Document().Residual().Root`. Construction performs no layout and needs
no live session. Empty text can still carry structural or decoration obligations;
newly constructed whole material is never marked exhausted.

Close the service and its borrowed preparation session separately. Copies
of `LayoutService` share closure. Serialize all use, including closure,
with other uses of shared services.

If the scope contains a host bound through `ResolveContainer`, use the
[document fitter or paginator](#reflow-a-warning-in-a-document). Direct
`LayoutService` calls have no parameter for the document's formatter executor.

## Prepare supplied text

Use `NewTextService` for two kinds of input. `PrepareText` takes a concrete
string and one resolved style. [PrepareGroup](#prepare-an-existing-paragraph)
takes a complete paragraph with its resolved style and paint spans.

```go
textService, err := compose.NewTextService(preparationBackend, fittingBackend)
if err != nil {
    return err
}
defer textService.Close()

style := textstyle.Initial() // github.com/npillmayer/w3c-dom/style/textstyle
style.Hyphens = "none"
label, err := textService.PrepareText(ctx, compose.TextRequest{
    Text: "Page 7",
    Style: style,
    Origin: compose.GeneratedOrigin{Name: "folio"},
})
if err != nil {
    return err
}
selected, err := textService.Layout(ctx, label, compose.LayoutRequest{Width: 120})
if err != nil {
    return err
}
labelBox := selected.Box() // ordinary Box for HBox/VBox/Compose and painting
```

Use a compatible `content.Preparer` and `content.GroupFitter`. For the
typography adapter, pass the configured backend and `prep.FittingAdapter()`.
Choose `normal` or `pre` whitespace and normal line height. For manual
hyphenation configure an explicit-marker hyphenator. When changing the color,
set both `Color` and `Foreground`.

`PrepareText` treats markup and placeholders literally. Resolve page numbers
before preparing a label. Supply a nonblank origin name. Ranges refer to
the original UTF-8 bytes, including any tab expanded to four spaces in `pre`.

Keep the same text service for `Intrinsic`, `Layout` and `Fill`, including
remainders at other widths. Its `Close` releases the sessions it created.
You may still inspect and paint finished boxes while keeping the borrowed
fonts available. See the [label assembly example](testdata/proof/supplied-text.svg).

## Prepare an existing paragraph

Use the same text service when you have a complete `content.GroupInput`.
To author a new paragraph with multiple styles, use
[`GroupFromStyledText`](../../pagelayout/preparation/typography/README.md#author-a-paragraph-with-styledtext)
and pass the result to `textService.PrepareGroup(ctx, input)`.
You can also reuse an existing input from a prepared snapshot.
The session that supplied the input may already be closed.
See the [executable example](example_test.go) for a paragraph resumed at
twice the initial width.

```go
input, ok := prepared.Input(group)
if !ok {
    return content.ErrInvalidPreparation
}
paragraph, err := textService.PrepareGroup(ctx, input)
if err != nil {
    return err
}
prefix, err := textService.Fill(ctx, paragraph, compose.FillRequest{
    Width: 160, Height: 60, Policy: compose.MostProgress,
})
if err != nil {
    return err
}
if !prefix.Rest().Empty() {
    // Measure the exact remainder for a wider receiver.
    widths, err := textService.Intrinsic(ctx, prefix.Rest(), compose.IntrinsicRequest{Width: 240})
    if err != nil {
        return err
    }
    fmt.Println(widths.MinContent, widths.MaxContent)
}
```

[`content.PrepareGroup`](../../pagelayout/content/README.md#prepare-one-supplied-paragraph)
checks the unedited input and prepares just that group. The result is a
paragraph leaf with its original source or generated origin, mixed styles
and paint. It uses the receiving width and omits the owner's decoration.
Choose the only paragraph of a normal-flow owner. Keep table cells,
inline objects and their interiors, markers and owning events in their
original document layout.

Each call creates a fresh preparation owned by `textService`. Use that
service for `Intrinsic`, `Layout` and `Fill`, including exact remainders.
Preparing the same source again preserves its identity. You can compose disjoint
fragments, while placing two complete copies still fails the overlap check.
Each call to `GroupFromStyledText` creates a fresh generated source identity.

The [side-by-side example](testdata/proof/supplied-group.svg)
compares an HTML paragraph, its supplied `GroupInput` and independently authored
`styled.Text` at two widths and on continuation into a wider receiver.

## Scoped producers and formatters

`Producer` and `Container` are immutable declarations with unique capability
identities. `NewExecution` binds their callbacks and borrows configured services
for one application run. There is no global registry. Names are diagnostic:
two declarations named `"columns"` are distinct. Copies retain their identity.

For example, `left` and `right` below are prepared Content values supported by
`service`. The callback receives fresh inspection slices and temporary services:

```go
columns, err := compose.NewContainer("columns", left, right)
if err != nil { return err }
formatter := compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
    a, err := r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: r.ContentWidth / 3})
    if err != nil { return compose.Box{}, err }
    b, err := r.Services.Layout(r.Items[1], compose.LayoutRequest{Width: r.ContentWidth * 2 / 3})
    if err != nil { return compose.Box{}, err }
    return compose.HBox(a, b)
})
execution, err := compose.NewExecution(compose.ExecutionConfig{
    Services: []*compose.LayoutService{service},
    Formatters: []compose.FormatterBinding{{Container: columns, Callback: formatter}},
    MaxWork: 10000,
})
if err != nil { return err }
defer execution.Close()
box, err := execution.Compose(ctx, columns, layout.ContainerRequest{Width: 180})
if err != nil { return err }
// Inspect or paint box; no Content or flow register has advanced.
```

Widths retain ordinary Content semantics: CSS source widths remain authoritative;
extracted/generated paragraphs use the line measure. A complete formatter may
return honest overflow; its Box is not a finite-fit certificate. Every required
input, including an empty paragraph, must occur as an intact complete Box issued
by a scoped Layout call. A discarded trial is harmless, while omission,
substitution, foreign output and undeclared duplication fail. Lower-level Box
assembly cannot bypass the check. Source-less spacers/wrappers remain ordinary
geometry. This does not derive a parent Selection or exact parent remainder.

For intrinsic sizing, implement `IntrinsicFormatter.Intrinsic(MeasureRequest)`
on the formatter object. Call `execution.Intrinsic(ctx, columns, request)` before
using it for auto-width decisions. Without a provider, it returns
`layout.ErrUnsupportedCapability`. Measurement callbacks receive only
`MeasurementServices`, with scoped child `Intrinsic` and nested
`MeasureContainer`; they cannot acquire final-layout services. Bounds must be
finite with `0 <= MinContent <= MaxContent`. `layout.FixedBoxIntrinsic(box)`
returns allocation width at both endpoints, preserving overflow in the Box.

Producers receive explicit copied string parameters and admitted Content:

```go
producer, err := compose.NewProducer("label", nil, map[string]string{"text": "A label"})
if err != nil { return err }
callback := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
    return r.Services.PrepareText(compose.TextRequest{
        Text: r.Parameters["text"], Style: resolvedStyle,
        Origin: compose.GeneratedOrigin{Name: "label"},
    })
})
execution, err := compose.NewExecution(compose.ExecutionConfig{
    TextService: textService,
    Producers: []compose.ProducerBinding{{Producer: producer, Callback: callback}},
})
if err != nil { return err }
defer execution.Close()
label, err := execution.Produce(ctx, producer)
if err != nil { return err }
// Use label with textService.Intrinsic/Layout/Fill, or declare it as a container child.
```

With `Execution.Produce`, a producer may return an admitted input or extracted child scope, prepare a
paragraph, or call another bound producer through its scoped service.
With `ExecutionConfig.TextService` configured, a producer holding a complete
`content.GroupInput` can use `return r.Services.PrepareGroup(input)`. Both
preparation methods use the invocation's context, work budget and rollback.
Produced Content records `Producer()` as an immutable capability; ordinary layout
never regenerates it. Different invocations preserve earlier values. Parameters
are application data: there is no placeholder syntax, interpolation or page context.
Production precedes formatting; formatter callbacks receive already prepared
Content. See the [executable example](hook_example_test.go).

Use `r.Services` during the callback. These services expire when the
callback returns. Standalone formatters may use the supplied inputs
or children extracted from them. For [authored arrangements](#arrange-authored-blocks-during-page-search),
use only the exact items supplied to the callback. Nested dispatch is
unavailable there. Reentering a reserved service fails. Serialize shared
services and execution.

Call `r.Services.Check()` in long loops. Nested calls share cancellation and
`MaxWork`. Zero means unlimited. Use `LayoutRequest.MaxSteps` to limit an
individual layout. Return errors promptly. A failed service call aborts the
invocation even if the callback ignores its error. Inspect the cause with
`errors.Is` and the capability with `errors.As` and `*layout.ExtensionError`.

A failed producer releases sessions created during that call. Earlier values
remain usable. Close `execution` and the borrowed services separately.

### Try two column layouts

Run the [columns example](../internal/integration/columns_example_test.go)
from the `tyse-api` module root. The fixture uses Gentium Plus from the
sibling `opentype` checkout. It prepares the two inner divs once.

```sh
go test ./internal/integration -run '^TestColumnsExample$' -count=1 -v
```

```html
<div data-tyse="columns" data-gap="12">
    <div><p>Save the original catalogue.</p></div>
    <div><p>Verify the copy before installing the update.</p></div>
</div>
```

The application chooses the [Go formatter](../internal/integration/columns_formatter_test.go).
`TwoColumns` gives each child half the width left after the gap. It packs
the results with `HBox` and `HSpace`. `AdaptiveColumns` delegates to that
formatter at 320 px and above. Here is its layout callback.

```go
func (c AdaptiveColumns) Compose(r compose.ComposeRequest) (compose.Box, error) {
    if !c.stacks(r.ContentWidth) {
        return TwoColumns{Gap: c.Gap}.Compose(r)
    }
    children, err := layoutColumnChildren(r, r.ContentWidth, c.Gap)
    if err != nil { return compose.Box{}, err }
    gap, err := compose.VSpace(c.Gap)
    if err != nil { return compose.Box{}, err }
    return compose.VBox(children[0], gap, children[1])
}
```

Both callbacks use `layoutColumnChildren` to call
`r.Services.Layout(item, compose.LayoutRequest{Width: track})` once per
child. The helper keeps overflowing children intact. The adaptive
`Intrinsic` method uses the same breakpoint. For the stack it takes
the larger minimum and the larger maximum independently. The gap adds
only height.
These types and helpers belong to the example. You can supply your own
implementation of the [two interfaces](hooks.go).

**Declare once.** The [application helper](../internal/integration/columns_binding_test.go)
reads the gap and extracts the participating blocks as `left` and `right`.
Here is the wiring for one occurrence, using the [host service](#host-setup).

```go
container, err := compose.NewContainer("columns", left, right)
if err != nil { return err }
panel, err := compose.NewContainerContent(container, compose.BlockOptions{})
if err != nil { return err }
binding := compose.FormatterBinding{Container: container, Callback: TwoColumns{Gap: 12}}
cfg := compose.ExecutionConfig{
    Services: []*compose.LayoutService{service},
    Formatters: []compose.FormatterBinding{binding},
}
equal, err := compose.NewExecution(cfg)
if err != nil { return err }
defer equal.Close()

cfg.Formatters[0].Callback = AdaptiveColumns{Gap: 12}
adaptive, err := compose.NewExecution(cfg)
if err != nil { return err }
defer adaptive.Close()
```

`NewExecution` copies the bindings. Changing the configuration leaves the
first execution intact. The panel retains the ordered children and the
capability. For [two occurrences](../internal/integration/columns_occurrences_test.go),
create a fresh container for each marker and collect both bindings in
one configuration. Publish the panels only after all bindings succeed.

**Try each width.** Use the executions serially. Direct trials take the
container and leave the input unchanged. `Fill` takes the panel and
checks the complete wrapped result against the available rectangle.

```go
for _, e := range []*compose.Execution{equal, adaptive} {
    for _, width := range []float32{412, 272, 412} {
        q := layout.ContainerRequest{Width: width}
        bounds, err := e.Intrinsic(ctx, container, q)
        if err != nil { return err }
        box, err := e.Compose(ctx, container, q)
        if err != nil { return err }
        info, _ := box.Info()
        fmt.Println(bounds, info.Width, info.Height)
    }
    miss, err := e.Fill(ctx, panel, compose.FillRequest{
        Width: 412, Height: 58, Policy: compose.MostProgress,
    })
    if err != nil { return err }
    if miss.Progress() || miss.Rest() != panel { return errors.New("expected deferral") }
    retry, err := e.Fill(ctx, miss.Rest(), compose.FillRequest{
        Width: 272, Height: 118, Policy: compose.MostProgress,
    })
    if err != nil { return err }
    if !retry.Progress() || !retry.Rest().Empty() { return errors.New("expected a whole panel") }
}
```

| Formatter | Offered width | Width per child | Right child origin | Height |
| --- | ---: | ---: | ---: | ---: |
| Both | 412 px | 200 px | (212, 0) | 58.59375 px |
| Equal | 272 px | 130 px | (142, 0) | 117.1875 px |
| Adaptive | 272 px | 272 px | (0, 41.296875) | 99.890625 px |

Both runs return to the same wide row. It needs slightly more than 58 px,
so both retries use the original panel. Across the two runs, one preflight
and two group preparations serve 12 child measurements and 20 child fits.
Each finite attempt lays out both children, including the deferred trial.

Close the executions, then the service and finally the document session.
[Retained boxes](../internal/integration/columns_replay_test.go) remain
usable with the borrowed fonts alive. These trials use an idle session.

### Arrange a label and description

At 360 px, “Requires” fits beside its description. Replacing just the
label with “Operating system” moves the description below it. The
[standalone Go example](../internal/integration/labelled_example_test.go)
from C1 uses the following fragment and two variants. It supplies
its own marker checks and formatter using the public Go API.

```html
<div data-tyse="labelled" data-gap="12">
  <div class="label" style="font-weight:700"><p>Requires</p></div>
  <div class="description"><p>A working installation of Go and access to the application's configuration directory.</p></div>
</div>
```

Run from the `tyse-api` root with the sibling checkouts in place. The
[fixture](../internal/integration/fixtures_test.go) reads Gentium Plus
[Regular](../../opentype/testdata/fonts/GentiumPlus-R.ttf) and
[Bold](../../tytui/demo/testdata/tables/fonts/GentiumPlus-Bold.ttf)
at 20 px with zero margins and no hyphenation.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestLabelledExample$' -count=1 -v
```

The [host adapter](../internal/integration/labelled_binding_test.go)
passes the two inner divs in source order and binds `LabelledBlock{Gap: 12}`.
The [formatter](../internal/integration/labelled_formatter_test.go)
measures both with `r.Services.Intrinsic`. It gives the label its
natural width (`MaxContent`) in a row if that width is positive and
at most one third of the offer. The space left after the label and
gap must also be positive and cover the description's `MinContent`
(112.12890625 px here). Otherwise both blocks get the full width
and the gap runs vertically.

| Offer (px) | Label and weight | Label max (px) | Layout | Description width (px) | Total height (px) |
| ---: | --- | ---: | --- | ---: | ---: |
| 360 | Requires 700 | 76.640625 | Row | 271.359375 | 87.890625 |
| 360 | Operating system 700 | 152.6171875 | Stack | 360 | 99.890625 |
| 220 | Requires 400 | 71.357421875 | Row | 136.642578125 | 175.78125 |
| 220 | Requires 700 | 76.640625 | Stack | 220 | 158.484375 |
| 540 | Operating system 700 | 152.6171875 | Row | 375.3828125 | 58.59375 |

At 220 px the regular label passes the one-third rule. Its description
wraps to six lines. The bold label exceeds the limit, giving the
description four full-width lines below it. The row is taller because
the formatter chooses by width before it lays out either child.

Both arrangements are indivisible. A 540 × 58 px frame falls just
short of the “Operating system” row. `Execution.Fill` returns the whole
panel in `Rest()`. Retrying it at 360 × 100 px measures both children
again and fits the stack. The [document test](../internal/integration/labelled_document_test.go)
also shows why `Compose` measures afresh at `r.ContentWidth`. Wrapper
edges can reduce a 460 px measurement offer to 448 px at layout time.

**In TySE**, run the [C2 walkthrough](../../tyse/examples/extensions/README.md#compare-two-labels)
with `--extension labelled`. TySE ships its own [formatter](../../tyse/internal/extensions/labelled.go)
and [marker rules](../../tyse/internal/extensions/README.md#labelled).
Each marked `div` takes two direct `div` children and a required
`data-gap` in whole CSS pixels. One flag enables every occurrence.
The [integration review](../doc/C2-PLAN.md#record-for-c3) explains
which decisions belong to TySE. Neither implementation adds a
label-specific operation to `compose`.

### Arrange authored blocks during page search

Run the [document example](../internal/integration/columns_document_example_test.go)
from `tyse-api`. It uses the same HTML twice, with a 12 px gap on
the first host and a 20 px gap on the second.

```sh
go test ./internal/integration -run '^TestColumnsDocumentExample$' -count=1 -v
```

Choose the operation by what the HTML already contains.

| Input and desired result | When to bind | What stays live during search |
| --- | --- | --- |
| An authored sequence with possible breaks, keeps or a prepared heading | [`Execution.ProduceInterior`](#return-the-authored-paragraphs) after preparation | The document session. The producer has finished. |
| An empty element that displays independently generated paragraphs as one unit | [`Container.DocumentBlock`](#reflow-a-warning-in-a-document) in `ResolveContainer` during loading | The document session, formatter execution and separate text service. |
| An authored block whose children move together in a row or stack | [`Container.BindInterior`](interior.go) after preparation | The document session and formatter execution. The parent fitter provides child access. |
| An authored child with a heading or keeps inside that row | [`Execution.ProduceSequenceChild`](#use-the-whole-warning-in-a-column) before binding the parent | The same session and formatter execution. The producer has finished. |

**Keep the original host.** Record marked elements in `ResolveBox` and
return a zero box, `false` and `nil` to leave the HTML intact. Plan and
prepare the document once. Start with `compose.NewContent(prepared, doc.Residual().Root)`.
The [two-panel example](../internal/integration/columns_document_example_test.go)
finds both hosts among the root items. The [wrapped article](../internal/integration/wrapped_article_test.go)
follows `Content.Items()` and `Item.Content()` through `main` and `article`
to the observed hosts. Keep each whole host and extract **all** participating
block items from that same handle, once and in source order. The
[marker checks](../internal/integration/columns_binding_test.go) require
two divs and parse the gap. These are application choices.

**Decide which hosts belong in the batch.** The source parent describes
the HTML. `ParagraphPrefix.Parent` records a panel's claim to a direct
child. For the [article example](../internal/integration/wrapped_article_test.go)
use the following rules.

| Warning location | Prefix parent | Producer operation | Entry in `cfg.Interiors` |
| --- | --- | --- | --- |
| Inside an ordinary article | Zero | `ProduceInterior` | Warning |
| Directly inside a panel in the article | Panel source | `ProduceSequenceChild` | Panel only |

Submit both entries together when the article contains both examples.
The [supported path](../../pagelayout/content/README.md#bind-an-authored-interior)
requires one matching normalized slot per authored step. Ordinary
ancestors can be shared. Overlapping document bindings fail in either
order. Keep the warning returned by the child producer in its exact
slot, even if another warning has the same text and styles.

For each `host`, use `host.Items()` and `Item.Content()` to stage a
checked interior and a formatter binding. Here `interiors` is a slice of
`content.PreparedInterior` and `bindings` a slice of `compose.FormatterBinding`.

```go
items, err := host.Items()
if err != nil { return err }
if len(items) != 2 { return errors.New("expected two column blocks") }
children := make([]compose.Content, len(items))
for i, item := range items {
    children[i], err = item.Content()
    if err != nil { return err }
}
container, err := compose.NewContainer("columns", children...)
if err != nil { return err }
interior, err := container.BindInterior(host)
if err != nil { return err }
interiors = append(interiors, interior)
bindings = append(bindings, compose.FormatterBinding{
    Container: container, Callback: TwoColumns{Gap: gap},
})
```

Use a new container for each occurrence, even when both names and
texts match. Its capability connects the original host to the callback.
The host already supplies the CSS wrapper. Reserve `NewContainerContent`
for a standalone panel. Discard the batch if any declaration fails.

**Run the formatter inside page search.** Start with a
[pagination configuration](../../pagelayout/README.md#paginate-and-deliver-a-document)
for the prepared document, its session, backend and template catalog.
The example's eligibility function permits just the wide template on
page 1 and the narrow one on page 2.

```go
execution, err := compose.NewExecution(compose.ExecutionConfig{Formatters: bindings})
if err != nil { return err }
defer execution.Close()
cfg.Interiors, cfg.Containers = interiors, execution
run, err := pagelayout.NewPagination(cfg)
if err != nil { return err }
result, err := run.Paginate(ctx, run.InitialState())
if err != nil { return err }
if !result.Complete() { return errors.New("incomplete pagination") }
```

Keep the execution live through the last search. Omit a layout service
borrowing the document session from `ExecutionConfig.Services`. The
parent fitter already holds that session. Registering such a service
causes `content.ErrSessionBusy`. Inside the formatter use `r.Services`
with the exact `r.Items` from this call. Each child may be tried at
several widths. Place one complete result from this call for each child,
including empty blocks. Services expire on return. See the [native
profile](../../pagelayout/content/README.md#arrange-the-original-child-blocks)
for supported subtrees and restrictions.

| Main frame | Selected host | Gap | Track width | Height | Right paragraph on page |
| --- | --- | ---: | ---: | ---: | ---: |
| 412 × 87 px | First | 12 | 200 | 58.59375 | (225, 23) |
| 272 × 118 px | Second | 20 | 126 | 117.1875 | (159, 23) |

Both frames start at (13, 23) CSS px. The second host's 196 px tracks
on page 1 would need another 58.59375 px. The formatter runs again
on page 2 and wraps the same children into three and four lines.
The two attempts made one formatter call for the first host and two
for the second. The default total loss was 2,106,608 units. Counts and
loss are observations for this fixture.

**Deliver the selection.** Return each completed span's `Selected()`
sequence from the function that owns the execution. After it closes,
close any separate direct layout service and then the document session.
Keep borrowed fonts available. Call
[`Sequence.Shipout`](../../pagelayout/README.md#render-selected-pages)
on each selection and [`paint.WalkPage`](../../pagelayout/paint/README.md#order-and-placement)
on each delivered page. The walker visits each chosen child once.
The [delivery tests](../internal/integration/columns_delivery_test.go)
also compare glyph positions for both formatters after closure.

## Return the authored paragraphs

Suppose a warning already contains three paragraphs, including a bold filename.
Use the scoped `Keep` operation to keep the first two together while
preserving their text, inline styles and source ranges. For an empty
section that needs new paragraphs, use [`compose.KeepTogether`](#let-a-warning-span-frames)
with unprepared paragraph declarations during loading.

Load the authored warning as ordinary HTML. An application can record the section in
`ResolveBox` by returning an empty box, `false` and `nil`. Plan and prepare the
document once. Find the section by its source in the residual main tree and
retain its whole block as `host`. The [Go fixture](../internal/integration/authored_sequence_test.go)
shows the full path from marker to selected pages.

Use the document's [layout service](#host-setup). The section can sit
below [ordinary wrappers](../../pagelayout/content/README.md#bind-an-authored-interior)
in the residual main tree. For a standalone warning inside an article,
leave `content.ParagraphPrefix.Parent` unset. Extract the whole paragraph
blocks once from the section. Each occurrence gets its own producer,
even when two warnings have identical text.

```go
items, err := host.Items()
if err != nil { return err }
args := make([]compose.Content, len(items))
for i, item := range items {
    args[i], err = item.Content()
    if err != nil { return err }
}
producer, err := compose.NewProducer("admonition", args, map[string]string{"title": "Warning"})
if err != nil { return err }
callback := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
    s, ok := r.Services.(interface {
        Sequence(...compose.Content) (compose.Content, error)
    })
    if !ok { return compose.Content{}, errors.New("sequence service unavailable") }
    return s.Sequence(r.Inputs...)
})
execution, err := compose.NewExecution(compose.ExecutionConfig{
    Services: []*compose.LayoutService{service},
    Producers: []compose.ProducerBinding{{Producer: producer, Callback: callback}},
})
if err != nil { return err }
interior, err := execution.ProduceInterior(ctx, host, producer)
if err := errors.Join(err, execution.Close(), service.Close()); err != nil { return err }
cfg.Interiors = []content.PreparedInterior{interior}
```

Here `cfg` is the application's [pagination configuration](../../pagelayout/doc/API.md#authored-paragraphs-in-document-flow)
for that same document and preparation. Keep the document session open for
page selection. For several markers, collect all bindings before assigning
`cfg.Interiors`. Discard the set if any invocation fails. An empty slice
selects ordinary HTML.

To keep the warning's first two paragraphs together, replace the callback
above with this one. The third paragraph can still split across frames.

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
    if err != nil { return compose.Content{}, err }
    return s.Sequence(opening, r.Inputs[2])
})
```

Both `ProduceInterior` and `ProduceSequenceChild` offer these methods.
Each call charges one unit of work. The producer groups blocks before
it knows the frame size.
Each paragraph still wraps at the receiving width. In the following
shorthand, P1, P2 and P3 stand for the three issued blocks.

| Declaration | Where the fitter can end a fragment inside the section |
| --- | --- |
| `Sequence(P1, P2, P3)` | At ordinary line and paragraph breaks |
| `Sequence(Keep(P1), Keep(P2), P3)` | Between the two singletons, after P2 or inside P3 |
| `Sequence(Keep(P1, P2), P3)` | After P2 or inside P3 |
| `Keep(Keep(P1), Keep(P2), P3)` | None. The entire section must fit together. |

`Sequence` preserves the keeps of its groups. An enclosing `Keep` covers
every line of all its members and removes any break between inner keeps.
See the [grouping tests](sequence_keep_test.go) for nested examples.

Run the [Go example](sequence_example_test.go) from `tyse-api`. It uses
the package's [fixed-cell test backend](compose_test.go). At 20 px of
height the opening cannot fit. At 30 px the fitter offers the first two
paragraphs together. At 40 px it also offers all three.

```sh
go test ./compose -run '^ExampleExecution_ProduceInterior$' -count=1 -v
```

The result must contain every issued block exactly once in order, including
empty paragraphs. A fresh extraction, a foreign block or a group saved from a
previous call fails with `ErrUnadmittedContent`. Empty groups, duplication
and reordering fail with `ErrInvalidExtensionOutput`. Text preparation
and nested producer calls are unavailable here. The title is just a
parameter in this example.

Use `errors.As` with `*compose.Error` for the host and
`*layout.ExtensionError` for the producer capability. The declaration
remains inspectable via `Content.Items` after the callback.
Passing a group to `Sequence` carries its keeps. Extracting an individual
item returns its original block handle. The group has no independent
layout root. The [native binding](../../pagelayout/content/README.md#bind-an-authored-interior)
keeps the original paragraph owners and styles. The paginator chooses
among legal prefixes. The resulting `pagelayout.Sequence` holds the
selected pages of a span.

A forced page break before P2 conflicts with a keep covering P1 and P2.
[`NewPagination`](../../pagelayout/doc/API.md#authored-paragraphs-in-document-flow)
rejects the combination before search. A short frame can instead defer
the opening intact, including the section's top edge. If no template
can take it, exhaustive search returns `SearchInfeasible`. See the
[real-font results](../doc/B1.3-PLAN.md#real-warning) for two widths.

### Keep a prepared heading with the first paragraph

The [runnable admonition](admonition_example_test.go) adds “Warning”
above three existing paragraphs. The first includes a bold filename.
Run it from the `tyse-api` root with the sibling checkouts providing
[Gentium Plus Regular](../../opentype/testdata/fonts/GentiumPlus-R.ttf)
and [Bold](../../tytui/demo/testdata/tables/fonts/GentiumPlus-Bold.ttf).

```sh
go test ./compose -run '^ExampleExecution_ProduceInterior_heading$' -count=1 -v
```

1. **During loading**, observe `<section data-tyse="admonition" data-title="Warning">`
   in `ResolveBox`. Return `layout.Box{}, false, nil` to keep the authored
   children. Plan the ordinary document.
2. **Before preparation**, [declare a paragraph prefix](../../pagelayout/content/README.md#prepare-a-paragraph-for-an-authored-section)
   using the decoded title and a copy of the section's text style with
   weight 700. Call `content.PrepareWithPrefixes` once. The document
   session owns the heading and the body.
3. **During production**, give the producer just the three original blocks
   from `host.Items()`. Its scoped `Prefix` method retrieves the prepared
   heading. The `title` parameter is a string. Only the document
   preparation can supply the associated block.

In the [producer](../internal/integration/admonition_sequence_test.go),
add `Prefix() (compose.Content, error)` to the scoped interface alongside
`Sequence` and `Keep`. Replace the grouping in the callback with these lines.

```go
h, err := s.Prefix()
if err != nil { return compose.Content{}, err }
opening, err := s.Keep(h, r.Inputs[0])
if err != nil { return compose.Content{}, err }
return s.Sequence(opening, r.Inputs[1], r.Inputs[2])
```

The result has four blocks. The heading and first paragraph move together.
The second paragraph can split across frames. Every binding for this host
must include its prepared heading exactly once at the start, kept with at
least the first paragraph.

Producer entry and these three calls cost four units of work. Each extra
lookup costs one unit and returns the same handle within the call. A new
call issues a fresh handle. Calling `Prefix` on a host without a declared
prefix fails with `layout.ErrUnsupportedCapability` and aborts the binding.

Close the producer execution and the layout service that borrowed the
document session. Install the binding in [`PaginationConfig.Interiors`](../../pagelayout/doc/API.md#authored-paragraphs-in-document-flow).
Keep the session open through both searches. The [shared example helpers](warning_example_test.go)
extract the arguments, load the fonts, select the pages and count lines
during glyph playback. After closing the session, keep the borrowed fonts
alive for playback. The original title remains available through
[`prepared.GeneratedText`](../../pagelayout/content/README.md#inspect-a-prepared-heading).

| Last frame width | Lines on pages 1, 2 and 3 | Default loss |
| ---: | --- | ---: |
| 272 px | 1, 5, 7 | 3,456,391 |
| 412 px | 1, 5, 4 | 3,456,391 |

Page 1 contains only the paragraph before the warning. Page 2 starts
with the heading and ends at byte 88 of the second body paragraph.
The [reference comparison](../doc/B1.4-PLAN.md#three-frames-with-real-fonts)
shows the exact lines that follow at each width.

## Fill a warning inside a panel

Suppose the warning section is a direct child of a panel. The panel
itself can sit inside an article. Only the panel gets a document binding.
Use [`Execution.ProduceSequenceChild`](execution.go) to get a reusable
`Content` value for the section. The [same admonition producer](../internal/integration/admonition_sequence_test.go)
can declare the heading and keep before it knows the available space.

1. When preparing the heading, set `content.ParagraphPrefix.Parent` to
   the panel's source and `Host` to the section's source.
2. Extract `section` from the whole panel with `Item.Content()`. Use
   that exact `section` to [extract the producer's three arguments](#return-the-authored-paragraphs).
   Rebuilding the section with `NewContent` loses its parent and slot.
3. Register the producer and the document service as above. Close the
   producer execution after the call. Keep the service and its session
   open for fitting.

```go
warning, err := execution.ProduceSequenceChild(ctx, section, producer)
if err := errors.Join(err, execution.Close()); err != nil { return err }
first, err := service.Fill(ctx, warning, compose.FillRequest{
    Width: 412, Height: 170, Policy: compose.MostProgress,
})
if err != nil { return err }
if !first.Progress() || first.Rest().Empty() { return errors.New("expected a partial warning") }
last, err := service.Fill(ctx, first.Rest(), compose.FillRequest{
    Width: 272, Height: 260, Policy: compose.MostProgress,
})
if err != nil { return err }
if !last.Rest().Empty() { return errors.New("expected the rest to fit") }
top, _ := first.Box().Info()
bottom, _ := last.Box().Info()
fmt.Println(top.Height, bottom.Height) // 163.484375 163.484375
```

`section.Items()` still lists the three authored blocks. `warning.Items()`
starts with the prepared heading and returns all four blocks in order.
Extracting a whole item returns its original handle. The [checked child](sequence_child_test.go)
keeps the section's root and records the producer in `warning.Producer()`.
The callback's intermediate groups remain inspectable and have no layout root.

In the [Gentium example](../internal/integration/columns_warning_standalone_test.go),
the first fill ends at byte 88 of the second paragraph. The remainder
starts with that continued paragraph at ordinal 2, followed by the last
paragraph at ordinal 3. Use the same service for this remainder and any
items extracted from it. You can try another width from the same
checkpoint or start again with the whole `warning`. Neither operation
calls the producer again.

### Use the whole warning in a column

Run the [combined example](../internal/integration/columns_warning_example_test.go)
from `tyse-api` with the [Gentium Plus fixtures](#keep-a-prepared-heading-with-the-first-paragraph).
The [source](../doc/B1.7-PLAN.md#one-explicit-pair-of-calls) puts the
warning section and a second block side by side, with paragraphs A and B
before and after the panel.

```sh
go test ./internal/integration -run '^TestColumnsWarningExample$' -count=1 -v
```

**Produce the inner warning first.** The application [checks both markers](../internal/integration/columns_warning_test.go)
and [prepares the heading](../internal/integration/columns_warning_prefix_test.go)
once. Extract `section` and `right` from the same panel, `outer`.
Use the [producer above](#fill-a-warning-inside-a-panel) on `section`.
After closing its execution you may skip the independent fills and
close the layout service. Keep the document session open.

**Pass the whole result to the formatter.** These values can refer to
the same section while serving different purposes.

| Value | Available material | Use |
| --- | --- | --- |
| `section` | Three authored paragraphs | Extract the producer inputs. A prepared heading makes the raw section invalid for this slot. |
| `warning` | Heading and all three paragraphs, with the opening keep | Pass this value in the original slot, even after independent fills. |
| `first.Rest()` after the partial fill | The rest of P2 and all of P3 | Resume with the same service. A document binding requires the entire child. |

Use the [existing formatter](../internal/integration/columns_formatter_test.go)
and a fresh container for this occurrence. Here `cfg` is the
[pagination configuration](#arrange-authored-blocks-during-page-search)
for the prepared document.

```go
columns, err := compose.NewContainer("columns", warning, right)
if err != nil { return err }
interior, err := columns.BindInterior(outer)
if err != nil { return err }
formatting, err := compose.NewExecution(compose.ExecutionConfig{
    Formatters: []compose.FormatterBinding{
        {Container: columns, Callback: TwoColumns{Gap: 12}},
    },
})
if err != nil { return err }
defer formatting.Close()
cfg.Interiors = []content.PreparedInterior{interior}
cfg.Containers = formatting
```

**Paginate with one binding for the panel.** Keep `formatting` open through
the last `Paginate` call. The [native fitter](../../pagelayout/content/README.md#arrange-the-original-child-blocks)
holds the session and supplies access to both children during each call.
Registering the document service here would reenter that session.

| Page | Frame (px) | Width per child | Row height | Selected content |
| --- | --- | ---: | ---: | --- |
| 1 | 836 × 297 | 412 px | 268.375 px | A alone. A and the row need 297.671875 px. |
| 2 | 556 × 386 | 272 px | 356.265625 px | The whole row followed by B, occupying 385.5625 px. |

The [width trials](../internal/integration/columns_warning_fit_test.go)
give the formatter two items each time. The warning uses 34 px for
its own edges, leaving 378 px for text on the first trial and 238 px
on the second. The formatter needs no knowledge of the heading or keep.

The [pagination example](../internal/integration/columns_warning_pages_test.go)
shows why the distinction matters. In a 412 × 170 px rectangle the
standalone warning can split inside its second paragraph. In an
836 × 170 px frame the panel gives the warning the same 412 px width,
but the row must fit as a whole. The paginator leaves the panel pending
and can retry both children at a new width. Only the selected row
[activates notes](../../pagelayout/page_arrangement_anchors_test.go)
linked from either child.

For delivery, `paint.WalkPage` enters the selected row once at the
panel's content origin. To draw the row separately, pass the panel's
`SelectedBox.Interior()` to [`WalkBox`](../../pagelayout/paint/typography/README.md#finished-box-assemblies).
Supply the desired origin in CSS pixels. In the [decorated example](../internal/integration/columns_warning_delivery_test.go)
the frame starts at (13, 23). The panel's border and padding put the
row at (19, 29), and the warning's own edges put its text at (36, 46).
Both walks can run after the execution and session close while the
borrowed fonts remain available.

## Measure whole or remaining content

```go
widths, err := service.Intrinsic(ctx, remaining, compose.IntrinsicRequest{
    Width: 200,
})
if err != nil {
    return err
}
fmt.Println(widths.MinContent, widths.MaxContent)
```

The request has no `MaxSteps`. Width is a finite, nonnegative containing width
for source dimension resolution, not a paragraph line measure; zero is definite.
Results are finite CSS pixels with `0 <= MinContent <= MaxContent`.

For blocks, this reports source-resolved border-box contributions, excluding the
root's margins. Auto widths measure available children; an authored 300px width
contributes 300px at both endpoints plus horizontal padding/borders. Child
margins participate in their contributions. Detached paragraphs report natural
inline widths without their owner's width or decoration. No query certifies
physical fit; use `Layout` to inspect geometry and overflow.

Whole, continued and extracted scopes use the same operation. Measurement excludes
consumed children and atomics, retaining the exact paragraph checkpoint and pending
discretionary carry. It does not consume, extract or service-bind input, create a
selection, or perform a layout trial. An exhausted value returns zero widths after
normal validation; an unconsumed empty paragraph can measure zero without being
exhausted. Empty blocks may still contribute source widths and horizontal edges.

Unresolved percentages inside an auto intrinsic scope remain errors, even when
the request supplies a containing width. A consumed percentage-width atomic is
skipped; an unresolved remaining one still fails. Supported manual hyphenation
uses the backend's bounded intrinsic profile. Failure/cancellation returns zero
widths and leaves input and prior output reusable. Calls require the same live
serialized execution and service qualification as `Layout` and `Fill`.

## Complete layout at a containing width

```go
selection, err := service.Layout(ctx, article, compose.LayoutRequest{
    Width: 180,
    MaxSteps: 10000,
})
if err != nil {
    return err
}
if selection.Progress() {
    info, _ := selection.Box().Info()
    fmt.Println(info.Width, info.Height, selection.Rest().Empty())
}
```

`Layout` completes exactly the material still available in a whole or continued
block or paragraph. Success returns a finished `Box` and exhausted
`Content`; the input and any parent remain unchanged. Already exhausted input
returns a valid nonprogressing selection with an invalid Box and the same rest.
There is no height cut. Errors, cancellation and work limits publish no selection.
`MaxSteps: 0` imposes no structural work cap; numeric representation limits remain.

Both `Layout` and `Fill` interpret `Width` as finite, nonnegative containing space
in CSS pixels. A block with source `width: 300px` retains that content width when
offered 200px; percentages and auto widths follow ordinary source resolution,
including margins, padding and borders. A detached paragraph uses `Width` as its
line measure, excluding the source owner's box decoration and width.

`Layout` retains finite overflow, including negative margin positions and
unbreakable text exceeding its line measure. It does not certify receiver fit.
`Box.Info()` reports allocation and signed allocation/content bounds. For native
inspection, `content.BoxFragment(selection.Box())` exposes copied `Geometry()`,
`UsedValues()` and `Paragraphs()`. Box dimensions preserve the existing native
nonnegative extent from the receiver origin,
including positive occupied bounds and root margin advances. It is not a full
bounding rectangle for material at negative coordinates. There is no authored
width override or special margin policy. When complete output fits, `Fill` and
`Layout` use the same geometry and source-width resolution.

## Compose finished results

After laying out two extracted Content values, pass their results directly to
fixed packing or explicit placement:

```go
gap, err := compose.HSpace(12)
if err != nil { return err }
panel, err := compose.HBox(left.Box(), gap, right.Box())
if err != nil { return err }
info, _ := panel.Info()
fmt.Println(info.Width, info.Height)
```

`HBox` aligns allocation tops; `VBox` aligns left edges. Both are variadic and
preserve nested groups and ordinary zero-size spacers. Native allocation includes
its published root spacing: packing does not reapply margins or collapse them.
`Compose` accepts explicit finite offsets and allocation; complete output may
overflow. These operations do not consume Content or create a parent remainder.

The facade validates native logical coverage, including visually empty content.
Repeated placement of the same source obligation fails with
`content.ErrOverlappingContent`; `*content.CoverageError` reports the qualified
source and placement path. Disjoint exact prefixes/suffixes and independently
loaded documents can compose. Ordinary spacers have no source claim and can be
reused.

For standalone output use [`WalkBox`](../../pagelayout/paint/typography/README.md#finished-box-assemblies)
after service closure. For images, pass an explicitly sized resource
to `content.NewImageBox` and keep it available through painting.
See the [text and image example](testdata/proof/box-composition.svg).

## Place a box in a document

Suppose your Markdown extension emits `<div data-tyse-box="panel"></div>`
between two paragraphs. Pass the finished `panel` from the preceding
example to this helper. `compose.Box` is an alias for `layout.Box`.

```go
func loadPanel(reader io.Reader, panel compose.Box) (*content.Document, error) {
    return content.Load(reader, content.LoadOptions{
        ResolveBox: func(src content.SourceInfo) (compose.Box, bool, error) {
            for _, attr := range src.Attributes {
                if attr.Key == "data-tyse-box" && attr.Val == "panel" {
                    return panel, true, nil
                }
            }
            return compose.Box{}, false, nil
        },
    })
}
```

The [loader](../../pagelayout/content/README.md#insert-a-fixed-box-between-paragraphs)
keeps the element's outer style. Keep the tags adjacent. Even whitespace
between them creates a child.
Choose a fixed size that fits the intended frame after CSS edges. The
resolver runs before the receiving width is known. Each binding needs
disjoint source claims, so construct a fresh image box for each occurrence.

[Paginate the returned document](../../pagelayout/README.md#paginate-and-deliver-a-document)
as usual. The paginator can break before or after
the panel. `WalkPage` enters the interior once at the wrapper's content
origin. The [bookshop example](../internal/integration/paint_custom_document_test.go)
also shows how to prepare labels from `src.TextStyle` during loading, close
their service and [draw the chart](testdata/proof/custom-document.svg)
using glyph and image callbacks.

## Reflow a warning in a document

Use `ResolveBox` for the fixed chart above. Use `ResolveContainer` when
the same warning should wrap differently in two candidate frames. Both
bindings keep the interior together. For cuts in caller-managed regions,
see [custom block flow](#custom-block-flow).

Run the [binding example](document_example_test.go) from `tyse-api`.

```sh
go test ./compose -run '^ExampleContainer_DocumentBlock$' -count=1 -v
```

The example fits one document twice. Five pixels of padding on each side
leave 60 px in the wider frame and 30 px in the narrower one. The six
letters of “Backup” occupy one line and then two. The example uses a
[ten-pixel cell backend](compose_test.go) and the [labelRequest helper](text_test.go).
The [Gentium Plus example](../internal/integration/responsive_document_test.go)
adds a heading and a gap, then lets the paginator choose a template.
[Compare the rendered pages](testdata/proof/responsive-document.svg).

1. Use `NewTextService` to prepare each generated paragraph once.
   Call `NewContainer` for each occurrence. When matching an empty
   main-flow host, return the declaration from `warning.DocumentBlock()`
   with `true` from `ResolveContainer`. The loader tries `ResolveBox` first.
   A declaration reserves whole, distinct paragraphs and their owners.
   Reusing a paragraph in another host conflicts even if the second
   binding only claims a fixed prefix.
2. Bind that same container to a formatter in `NewExecution`. A new
   container with the same name has a different capability. Register
   the text service in `ExecutionConfig.Services`. Leave out any service
   that borrows the active document session. Execution checks every
   registered service before calling the formatter. Even an unused
   document service can cause `content.ErrSessionBusy`.
3. In `Compose`, use `r.Services.Layout` on each admitted item at
   `r.ContentWidth`. Return a finished box of exactly that width with
   each input placed whole once. A `VBox` can include a `VSpace` between
   children. CSS adds the host edges. For measurement, implement
   `IntrinsicFormatter` and use `r.Services.Intrinsic`. In a vertical
   stack take the largest `MinContent` and the largest `MaxContent` independently.
4. Keep bindings stable through all trials. A short frame may defer the
   warning and request another width. Serialize execution and use the
   scoped services inside callbacks to avoid reentering a busy service.
   After the final trial close the execution, text service and document
   session. Keep borrowed fonts available for replay. `WalkPage` enters
   the selected interior automatically.

For a document containing a responsive host, choose the entry point
according to the work you need.

| Operation | Where to pass the execution |
| --- | --- |
| Search page templates | `pagelayout.PaginationConfig.Containers` |
| Fit or resume a document at a known width | `content.FitRequest.Containers` on each `content.Fit` call |
| Measure the document | `content.IntrinsicRequest.Containers` on `Fitter.MeasureIntrinsic` |

`Execution.Layout` and `Execution.Fill` can format explicit entries from
`NewContainerContent`. When given a native document scope, they cannot
dispatch a responsive host inside it. Reaching that host returns
`layout.ErrUnsupportedCapability`.

For fixed and responsive interiors, place a forced page break on an
[enclosing block](../doc/CUSTOM-BOXES.md#current-limits). The span planner
rejects a break on the host itself.

A resolver error aborts loading. A missing binding, invalid width, declared
cut, failed callback or incomplete coverage aborts the trial and discards
earlier candidates. Place native results intact as children. Transferring
their payloads to new boxes fails with `content.ErrUnsupportedBox`.
Inspect `*layout.ExtensionError` with `errors.As` and
the cause with `errors.Is`. A valid warning that is too tall can move to
another frame. See [loader diagnostics](../../pagelayout/doc/CONTENT-LOADING.md#responsive-box-bindings)
and the [document contract](../doc/CUSTOM-BOXES.md).

## Let a warning span frames

The [runnable Go example](structure_example_test.go) loads an empty
`<section data-tyse-structure="backup"></section>` between two paragraphs.
The application recognizes the attribute in `content.LoadOptions.ResolveStructure`.
It copies `src.TextStyle` into each `compose.Paragraph`, changes the heading's
weight to 700 and sets `SpaceBefore` to 4 CSS pixels for each body paragraph.
Each paragraph needs a nonblank `Text.Origin.Name` and literal UTF-8 text
that survives whitespace processing. Use ordinary HTML for mixed inline styles.

```go
opening := compose.KeepTogether(heading, p1)
if whole {
    return content.NewStructure(opening, compose.KeepTogether(p2), compose.KeepTogether(p3))
}
return content.NewStructure(opening, compose.Paragraphs(p2, p3))
```

Both choices keep the heading and **all** of the first paragraph together.
Two separate keeps allow a break between P2 and P3. A single
`KeepTogether(p2, p3)` would require both to fit in the same frame.
`Paragraphs` permits ordinary line breaks across frames. All paragraphs
wrap at the available width.

Return the declaration, `true` and the construction error from the resolver.
The [loader](../../pagelayout/doc/CONTENT-LOADING.md#structured-paragraph-bindings)
preserves the section as an ordinary block. It can carry `break-before:page`.
Call `pagelayout.Plan`, then `content.Prepare` once for the document.
These paragraphs need no separate text service, formatter or `Containers`
executor. After pagination close the session and keep borrowed fonts live
for `Shipout` and glyph replay.

Run the example from the module root with the [Gentium Plus fixtures](testdata/proof/README.md#supplied-group-proof).

```sh
go test ./compose -run '^ExampleKeepTogether$' -count=1 -v
```

The example replays each selection twice. It counts all lines on each
page, including the surrounding HTML paragraphs.

```text
whole paragraphs [4 3 3]
flowing body [4 5 2]
```

In the [three-frame comparison](testdata/proof/structured-document.svg),
the flowing policy starts P3 in the narrow frame. Its last line starts
with “installation” in the wide frame. See the [proof guide](testdata/proof/README.md#structured-warning-across-three-frames)
to regenerate the image.

## Fill and carry exact remainders

Dimensions are finite, nonnegative CSS pixels. Set the policy explicitly:

```go
first, err := service.Fill(ctx, article, compose.FillRequest{
    Width: 240, Height: 300, Policy: compose.MostProgress,
})
if err != nil {
    return err
}
if !first.Progress() {
    return nil // No fit; article is unchanged.
}

remaining := first.Rest()
if !remaining.Empty() {
    second, err := service.Fill(ctx, remaining, compose.FillRequest{
        Width: 180, Height: 300, Policy: compose.MostProgress,
    })
    if err != nil {
        return err
    }
    if second.Progress() {
        remaining = second.Rest()
        // Inspect or retain second.Box().
    }
}
// article and first.Rest() remain reusable for other trials.
```

The [executable example](example_test.go) uses two unequal-width receivers and a
synthetic ASCII backend. `MostProgress` selects the furthest logical endpoint
after complete enumeration. Equal endpoints retain stable enumeration order and
the selected alternative's exact checkpoint; position equality does not permit
checkpoint substitution. `FillRequest.MaxSteps` optionally caps core fitting
work; zero means no core cap. Backend work also follows its context/yield contract.

| Outcome | `Box()` | `Rest()` | `Progress()` |
| --- | --- | --- | --- |
| Prefix fits | Frozen prefix | Exact suffix | true |
| All remaining material fits | Frozen result, possibly zero-height | Valid exhausted content | true |
| No progress fits | Invalid Box | Unchanged input | false |
| Input already exhausted | Invalid Box | Unchanged exhausted input | false |
| Error or interrupted enumeration | Invalid Box | Invalid content | false |

Errors return an invalid `Selection`. Successful selections always have valid
rest; completion is `selection.Rest().Empty()`. Invalid zero `Content` is distinct
from exhausted content and reports `Empty() == false`. Check `Progress()` before
using a selection as placed material. Logical progress at zero height does not
by itself establish a valid page in the root pagination package.

Whole content can be used by any service for the same preparation. A
service-produced remainder, including an exhausted value, belongs to its
originating service. All requests check validity, dimensions, policy, cancellation
and execution availability, even for exhausted input. Closing the service or its
borrowed preparation session prevents further layout and filling. A fresh service cannot
reconstruct an old remainder from its root or logical position.

## Inspection, lifetime and errors

`Content.Items()` inspects the immediate layout items still available in that
particular content value:

```go
items, err := remaining.Items()
if err != nil {
    return err
}
for _, item := range items {
    info, _ := item.Info()
    source, _ := info.Box.Info()
    fmt.Println(info.Ordinal, info.Kind, info.Continued, source.Context.Path)
}
```

`BlockItem` represents a normalized block, including an anonymous wrapper.
`ParagraphItem` represents a complete inline group as an inspection unit; spans,
text nodes and inline atomics are not separate items. The source `Box` remains
the original whole box, even when only a suffix is available.

For children `A`, `B`, and `C`, filling all of `A` and part of `B` leaves items
`B` (ordinal 1, continued) and `C` (ordinal 2, whole). If the cut is between
descendants of `B`, the immediate item remains `B`, with `Continued == true`.
An untouched child is not continued merely because its parent has begun.
Empty-looking children remain present until their structural/edge obligations
are consumed. Exhausted content returns no items; invalid content returns an error.
Use `Content.Empty()` to query exhaustion.

The returned slice and each `ItemInfo` are independent values. An `Item` retains
its exact parent content value; neither later fitting nor changes to a returned
slice retarget it. `Item.Valid()` and `Item.Info()` remain usable after execution
closes. Enumeration requires no live session and invokes no backend. Invalid
zero items return zero information and `false`.

Use `Item.Content()` to extract an exact block view as described below. Calling
`NewContent(prepared, info.Box)` for a block explicitly requests the original whole
subtree and can replay consumed material; it is not a way to resume the inspected
item.

`Content.Info()` returns the original root and opaque preparation identity.
Different suffixes share that source information; it does not describe the shape
of their remaining material. Content values and selections retain no mutable
service, session or backend. Remainders privately retain immutable checkpoints;
selections retain their exact input association as well as output and rest.

`Selection.Box()` returns the shared immutable finished value. Retain the Box
alone when resumption is no longer needed: Selection also retains its exact input
and rest. Box inspection/painting needs no preparation or execution service, while
declared borrowed font/image resources must remain valid. Native attachments
contain copied source/paint facts, never source/layout trees or checkpoints.

`content.BoxFragment(box)` returns an independent wrapper for inspecting a native
attachment; manual parents return nil, so inspect their `Children()` or use
`layout.WalkBox`. Detached `content.Box` handles have source facts but no execution
authority. Join them to original inputs with `SourceIdentity()`, not raw handle
equality.

`*compose.Error` supplies `Op`, the source `Root` when available, and the original
cause through `Unwrap`. Use `errors.Is` for extension validation/lifecycle errors,
`context.Canceled`, `layout.ErrFitLimit`, or `content.ErrFitInterrupted`, and
`errors.As` for preparation and backend diagnostics. Failures publish no
provisional best, advance no input and leave earlier selections reusable.

## Custom block flow

Use these entries for caller-supplied rectangles. At an HTML position,
[return a finished box](#place-a-box-in-a-document) or
[declare a responsive interior](#reflow-a-warning-in-a-document).

`NewBoxContent` admits a finished Box at its fixed size. `NewContainerContent`
admits a responsive formatter and preserves its ordered logical input scopes.
Both return the same `Content` type. `BlockOptions` supplies copied outer CSS and
paint; nil Style selects auto width and zero edges. Formatting receives the resolved
interior width and must return that allocation width. Existing inner styles and
margins stay inside the containment boundary. No HTML node is fabricated.

```go
panel, err := compose.NewContainerContent(container, compose.BlockOptions{})
if err != nil { return err }
trial, err := execution.Fill(ctx, panel, compose.FillRequest{
    Width: 240, Height: 120, Policy: compose.MostProgress,
})
if err != nil { return err }
if trial.Progress() {
    // trial.Box() is frozen; trial.Rest() is exact (possibly exhausted).
}
```

A custom entry is indivisible unless its finished interior explicitly declares
shallow cuts. Without a legal fitting prefix, width, height or descendant bounds
return unchanged Content. Completion of a zero-height entry still advances.
`Execution.Layout` retains a complete result even when it overflows; it does not
certify fit. These methods also accept native Content through compatible configured
LayoutServices. Fixed Content can use LayoutService directly; responsive Content
requires an executor with the bound capability. Read `info, ok := panel.Info()`
and check `ok && info.Block.Valid()` to identify a custom entry. Use `panel.Items()`
to inspect a formatter's children. Fixed finished boxes are leaves.

To try the same entry in a persistent queue, use [`flow.NewBlockFlow`](../flow/README.md)
from `github.com/npillmayer/tyse-api/flow` with
`github.com/npillmayer/css-box-layout/registers`.

```go
entry, err := panel.FlowBlock()
if err != nil { return err }
queue := registers.Register[content.Block]{}.Append(entry)
state, err := flow.NewBlockFlow(queue)
if err != nil { return err }
choice, err := flow.FillBlockFlow(ctx, state, content.BlockRequest{
    Width: 240, Height: 120,
}, execution)
if err != nil { return err }
if choice.Progress() {
    next, err := choice.Accept(state)
    if err != nil { return err }
    _ = next // retain this version only after the host accepts the trial
}
```

Check `Progress()` for partial and zero-height entries. `Count()` counts
only fully consumed entries. Call `Accept` with the exact flow you tried.
It returns a new queue with any partial remainder at the front. To reject a
trial, keep the old flow. For painting alone, retain `choice.Box()`.

For a native paragraph or block, use `service.Fill` directly. To place it
inside a custom entry, supply it as a formatter input or finish it first
and call `NewBoxContent`. See the [custom flow example](testdata/proof/custom-flow.svg).

## Declare shallow vertical breaks

Ordinary `VBox` remains indivisible. Declare immediate-child cuts explicitly on a
finished, nonempty vertical assembly whose outer Box has no native payload or
baseline:

```go
stack, err := compose.VBox(a, b, c) // completed child Boxes
if err != nil { return err }
stack, err = compose.WithVerticalBreaks(stack)
if err != nil { return err }
input, err := compose.NewBoxContent(stack, compose.BlockOptions{})
if err != nil { return err }
first, err := execution.Fill(ctx, input, compose.FillRequest{
    Width: 200, Height: 55, Policy: compose.MostProgress,
})
if err != nil { return err }
// Carry first.Rest() to the next region. No guessed child index is needed.
```

With content-bearing children of heights 20, 30 and 40, a 55px budget permits
50px and 20px prefixes; Fill selects 50px after exhaustive enumeration. Nesting
`VBox(VBox(a, b), c)` keeps `(a, b)` intact, even if that inner assembly is also
annotated. A formatter can return an annotated assembly of its completed child
inputs. Its fixed remainder resumes without that formatter or preparation service.

Standalone childless empty Boxes are spacers. Neither boundary next to a spacer
is admitted; spacers are never trimmed or discarded. Nesting and retained child
geometry stay intact. All fragments retain the original interior width. A wider
region changes only the outer CSS wrapper; a narrower one can yield no-fit.
Top CSS edges appear only on the first fragment and bottom edges only on the last.

For exhaustive engine-facing alternatives use `content.EnumerateBlocks` or
`flow.EnumerateBlockFlow`. Both preserve Exhausted/Stopped/Failed. Low-level
`layout.SplitCuts` returns opaque handles for `SplitAt` and `EnumerateSplits`.
Cuts are exact-input qualified: stale/foreign handles fail. No arbitrary prefix
and remainder pair can be submitted. Complete alternatives have no remainder.
No selecting API publishes a provisional best after interruption or failure.

See [a stack split across three regions](testdata/proof/split-flow.svg).
For tables use [repeated headers](#repeated-table-headers).

## Extract and fill a block item

`Item.Content()` returns exactly the available material of a `BlockItem`, including
a continued child. The result is the same `Content` type used for whole material:

```go
child, err := items[0].Content()
if err != nil {
    return err
}
choice, err := service.Fill(ctx, child, compose.FillRequest{
    Width: 180, Height: 240, Policy: compose.MostProgress,
})
if err != nil {
    return err
}
if choice.Progress() {
    childRest := choice.Rest()
    fmt.Println("child exhausted:", childRest.Empty())
}
```

An extracted `B` from the remaining sequence `B continued, C whole` begins at
exactly `B`'s accepted cut. Filling it stops at `B`'s own end, however much room
the receiver offers. A partial result retains an exact remainder bounded to `B`.
The original parent still contains `B`'s suffix and `C`; neither extraction nor
individual filling advances it. Recursive block extraction works through
`child.Items()` and through items of a child's remainder.

Keep the exact remainder for the next receiver. Extracting a child of an
ordinary block again starts an independent trial. A whole [produced
sequence](#fill-a-warning-inside-a-panel) returns the same issued handles
on each inspection.

Geometry is relative to the child's own receiver. Its source styling remains
unchanged, used widths resolve at the new allocation, and ancestor decoration is
excluded. Consumed top margins/padding/borders stay consumed; side edges continue
and bottom edges accompany the child's final material. Margins follow standalone
fitting rules. Exact discretionary carry and accepted atomic interiors survive;
unconsumed atomic interiors can resolve at a new width.

Extraction performs no backend work and remains available after execution closes.
An item from service-independent whole content remains service-independent until
filled. Every extracted child of a service-bound parent inherits its service
qualification, including untouched later siblings. Actual filling requires that
live service and its matching preparation session.

Invalid items return `ErrInvalidContent` and invalid content.
See the [executable examples](example_test.go) for independent
child completion and an unchanged parent remainder.

## Extract and fill a paragraph item

The same `Item.Content()` method accepts `ParagraphItem`, including a continued
paragraph. A block with inline material exposes one such item through `Items()`.
Extract it and use `LayoutService.Fill` exactly as for a block. Partial fills retain
the exact paragraph checkpoint; they do not reconstruct it from a text offset.
Completion stops at the paragraph's end and leaves the parent unchanged.

Read `info, ok := paragraph.Info()` and compare `info.Root.SourceIdentity()`
with the detached fragment root's identity. Use
`fragment.SelectedRoot().Paragraph()` to inspect the selected occurrence.
A paragraph has no child items. Check `paragraph.Empty()` to distinguish
exhaustion from an empty paragraph that still needs a first layout.

The receiver supplies the line measure. The paragraph keeps its typography
and inline styles and starts at the receiver origin. The owner's margins,
borders, padding and background are excluded. Selected inline objects keep
their interiors and decoration. Objects in the remaining text can resolve
at a new width. Resume using the same service and `selection.Rest()`.

## Repeated table headers

First select and completely lay out the native table scope. The content loader's
[bounded profile](../../pagelayout/content/README.md#native-tables-and-repeated-headers) applies.
`content.BoxTable(finishedTable)` inspects its immutable header, rows, columns and
spacing. `NewTableContent` explicitly enables repetition on this finished geometry:

```go
key, err := layout.NewCapability("report table")
if err != nil { return err }
table, err := compose.NewTableContent(finishedTable, compose.TableBreakSpec{
    Capability: key,
    // Groups: []int{2, 1, 2}, // optionally group five body rows
})
if err != nil { return err }
execution, err := compose.NewExecution(compose.ExecutionConfig{
    Fragmenters: []compose.FragmenterBinding{{
        Capability: key,
        Callback: compose.FragmenterFunc(func(ctx context.Context,
            q layout.SplitRequest, yield func(layout.SplitAlternative) bool,
        ) (layout.FitEnumeration, error) {
            return layout.EnumerateSplits(ctx, q, yield)
        }),
    }},
})
if err != nil { return err }
defer execution.Close()
selected, err := execution.Fill(ctx, table, compose.FillRequest{
    Width: 220, Height: 160, Policy: compose.MostProgress,
})
if err != nil { return err }
if selected.Progress() {
    // Place selected.Box() and carry selected.Rest() to the next receiver.
}
```

The callback receives only the exact finished input and usable local budget. It
can inspect `q.Box.Sequence()` (Prefix, Units, GroupSizes and Tracks), then use
`SplitCuts`/`SplitAt` or `EnumerateSplits` to enumerate checked alternatives. Core
requires every declared fitting choice, including shorter prefixes, before accepting
exhaustion. Missing/foreign/duplicate results, errors and interruption cannot
publish a provisional selected result. Grouping is declared when constructing
Content, not reconstructed from offsets during resumption.

For a queue, append the entry from `table.FlowBlock()` to a register and pass
that register to `flow.NewBlockFlow`. Supply
`content.BlockRequest{Width: w, Height: h, Fragments: execution}` to
`flow.FillBlockFlow` or `flow.EnumerateBlockFlow`. Accept only a result for the exact input
flow version. Direct and flow filling share the same selection and remainder.

A header plus five rows can split into header+3, then header+1, then header+1.
Every fragment counts header height, spacing and decoration. Only data rows advance;
a header alone is not progress. The initial table and all continuations retain the
same column widths and completed cell layouts. Wider receivers do not reflow them;
a narrower receiver can return no-fit. The header Box subtree is shared, with new
presentation occurrences. Sequence-bound permission prevents duplicate logical
consumption, and headers with owning events are rejected. Plain tables remain
indivisible. No header-only table, span, collapsed border or cell splitting is
added by this capability.

You can close preparation before splitting. Resume with the same capability
in a fresh execution and keep borrowed fonts alive through painting.
See [the report laid out in three receivers](testdata/proof/table-fragments.svg).
