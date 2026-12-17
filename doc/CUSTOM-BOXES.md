# Custom boxes in document pagination

Use [`content.LoadOptions.ResolveBox`](../../pagelayout/content/README.md#insert-a-fixed-box-between-paragraphs)
to place a finished, indivisible box between HTML paragraphs. The application
chooses the element and supplies the contents. CSS sizes and decorates the
wrapper. The ordinary paginator decides which frame receives it.
For generated text that should wrap to the chosen width, use
[`ResolveContainer`](#responsive-interiors) on the same kind of host.

The [runnable loader example](../../pagelayout/content/resolve_box_example_test.go)
shows the binding on its own. The [composition guide](../compose/README.md#place-a-box-in-a-document)
shows how to supply an existing panel.

## One document, one reading order

Suppose a Markdown extension generates the following intermediate HTML.
The attribute illustrates a possible TySE convention. It has no special
meaning in the current loader.

```html
<p>Sales increased in the final quarter.</p>
<div data-tyse-box="sales-chart"></div>
<p>The increase was concentrated in December.</p>
```

The [bookshop example](../internal/integration/paint_custom_document_test.go)
resolves `sales-chart` to three rows of month names, bars and sales figures.
The [rendered page](../compose/testdata/proof/custom-document.svg) shows
the chart in the position of the `div`, with its CSS background and padding.
If the chart does not fit after the first paragraph, the paginator can try
it in the next frame. The second paragraph follows it in reading order.

```text
main register
    └── document root
            ├── paragraph A
            ├── BoxCustom  ←  interior supplied by the extension
            └── paragraph B
```

The [CSS wrapper](../../css-box-layout/layout/custom.go) is a static block
with no ordinary CSS children. Its width, margins, border and padding can
depend on the frame. The fixed chart keeps the size supplied at load
time. In the example the frame is 524 CSS pixels wide. After 24 px padding
on each side, the chart occupies 476 px. A wider frame can leave spare
space. A narrower frame can reject the placement.

## Responsive interiors

A warning occupies the same place in the main tree as the chart.
The loader records a capability and source obligations. The application
keeps the formatter and prepared paragraphs alive in an execution.
Each frame trial resolves the CSS content width before requesting the
interior. The formatter stacks the heading, a 4 px gap and the body.
If the warning moves, the exact checkpoint before it allows a fresh
trial at the next width. Only the selected geometry reaches paint.

The execution borrows the generated text service. The document fitter
already holds the document session during a trial, so leave services that
borrow that session out of the execution. For direct fitting, pass the
execution in `content.FitRequest.Containers`. For page search, set
`pagelayout.PaginationConfig.Containers`.

In the [comparison proof](../compose/testdata/proof/responsive-document.svg)
the same body occupies two lines at a 460 px frame width and three at
254 px. The following paragraph starts 20 px below the wrapper in both.
See the [binding example](../compose/README.md#reflow-a-warning-in-a-document)
and [verification plan](RESPONSIVE-BOXES-PLAN.md).

## Where BlockFlow fits

The two paths use the same CSS structural fitter. They answer different
questions about who chooses the next rectangle and what remains to be laid out.

| Question | Document pagination | [BlockFlow](../flow/README.md) |
| --- | --- | --- |
| What is queued? | [Branch roots](../../pagelayout/content/normalize.go) of type `content.Box`. The main channel normally has one residual root. | Individually admitted `content.Block` entries in reading order. |
| Who supplies the next rectangle? | The paginator tries frames from eligible page templates. | The client supplies each rectangle and chooses a trial. |
| How does fitting resume? | [Page state](../../pagelayout/state.go) retains an exact continuation inside a tree, together with span and anchor state. | `Accept` returns the remaining queue for the tried version, with any partial entry at the front. |
| What can be painted? | A selected page with frozen frame fragments via `WalkPage`. | A finished `layout.Box` at a caller-supplied origin via `WalkBox`. |

For example, a client distributing address labels over a sheet
can try several cell sizes against the same queue. [EnumerateBlocks](../../pagelayout/content/block.go)
builds a temporary CSS tree for those entries. Accepting a trial advances
only that queue. It conveys no information about where a chart belongs
between paragraphs A and B.

The [panel example](../internal/integration/paint_block_flow_test.go)
demonstrates a different use of the same box machinery. The caller supplies
a width and a formatter combines prepared HTML with generated text in a
[standalone region](../compose/testdata/proof/custom-flow.svg). To use such a
panel between paragraphs, finish it at a chosen width first and return the
resulting box from the resolver.

## First implementation · place and paint a fixed box

1. **Bind the source element.** After routing, the [loader](../../pagelayout/doc/CONTENT-LOADING.md#fixed-box-bindings)
   visits participating main-tree elements in source order. The application
   can match an attribute on the copied `content.SourceInfo` and return
   `box, true, nil`. A nil resolver or `false` with no error preserves
   ordinary loading. Any error stops loading and returns no document.
2. **Fit in the document tree.** The loader sets `RenderNode.Custom` on
   the chosen element before normalization. The [structural fitter](../../css-box-layout/layout/fit_custom.go)
   accounts for preceding siblings and the wrapper's edges. [Frame trials](../../pagelayout/page_arrangements.go)
   can select a shorter prefix and carry the chart to another frame.
   [Empty-range detection](../../pagelayout/content/empty.go) requires
   fitting even when the chart is the only content.
3. **Retain the selected interior.** [Fragment construction](../../pagelayout/content/fit.go)
   retains the fitter's `CustomSelections()` with the selected wrappers.
   [`SelectedBox.Interior()`](../../pagelayout/content/selected.go) exposes
   the finished box separately from `Children()`. Frame composition checks
   its translated bounds. The wrapper already accounts for its height.
4. **Paint in document order.** [`WalkPage`](../../pagelayout/paint/README.md#order-and-placement)
   decorates the wrapper once, then visits the box at its content origin
   between the surrounding paragraphs. Supply `Image` and `Marker` callbacks
   when those resources occur. Keep borrowed fonts and images available
   after preparation closes. A separate `WalkBox` call would duplicate output.

## What the tests establish

The original experiment placed the wrapper correctly but lost its interior
before painting. That is why the [six acceptance cases](CUSTOM-BOXES-PLAN.md#acceptance-test)
check the actual content callbacks on each page. With 10 px paragraphs and
a 20 px chart, a 30 px frame takes the first paragraph and chart together.
At 29 px the chart moves to page two and the final paragraph to page three.
With padding, the wrapper stays at (13, 33) and the image appears at (17, 36).

The [real-font test](../internal/integration/paint_custom_document_test.go)
closes the chart label service before document preparation and the document
session before delivery. Two deliveries reproduce the same [SVG](../compose/testdata/proof/custom-document.svg),
including the label, bar and count for each month, without repeating layout.

## Current limits

- Use an empty, static block in normal main flow. Even a whitespace text
  node, a hidden child or a routed child makes the host nonempty. The
  [host rules](../../pagelayout/doc/CONTENT-LOADING.md#fixed-box-bindings)
  exclude inline, atomic, table and visibly marked list ancestry.
- Put a forced break on an ordinary block around the host. For either
  binding, `pagelayout.Plan` rejects a break on the host itself with
  `unsupported-break-location`. This [tested placement](../../pagelayout/plan_custom_test.go)
  starts a new span after the preceding paragraph.

  ```html
  <p>Before the warning.</p>
  <section style="break-before:page">
    <div data-tyse-box="backup"></div>
  </section>
  ```

- Keep native boxes intact when placing them in a composition. The
  [content adapter](../../pagelayout/content/finished_box.go) binds each
  paint payload to the immutable box whose bounds the fitter checks.
  Copying a payload onto a new allocation fails with `content.ErrUnsupportedBox`
  at fixed-box admission or during a responsive trial.
- Each fixed binding needs a valid box with disjoint native source claims. Two
  occurrences of one image box conflict. Two adjacent ranges of one
  paragraph can coexist. Only supported attachments can cross this boundary.
- Responsive bindings reserve distinct, complete generated paragraphs.
  The resolver receives no frame width or page context. Neither document
  binding accepts declared cuts. Use [explicit custom entries](../compose/README.md#custom-block-flow)
  for splitting in caller-managed regions.
  Templates with content-height receivers have a [narrower source profile](../../pagelayout/doc/FRAME-CONSTRAINTS.md#supported-scope)
  that excludes these custom blocks.
- An image box carries caller-supplied data and dimensions. HTML `img`
  loading stays outside the source profile. The [docrender bindings](../../docrender/doc/PAINT.md#drawing-callbacks)
  leave `Image` for the application to implement.

## Subsequent work

1. **Fragmentation.** Admit declared cuts. Carry the exact fixed remainder
   and logical progress through the document continuation. Test resumption
   at a different width, where composing the whole interior again could
   duplicate or lose material.
2. **Advanced placement.** Consider anchored rows and generated secondary
   flows when a feature needs to compete for space outside ordinary source
   order. The paginator must validate anchor eligibility, refit affected
   frames and compare placement with deferral.

The [PDF adapter separation](API-REFACTORING.md#rendering) remains independent.
Keep the Go binding in `pagelayout/content` expressed in terms of public
`layout` and `content` types. Neither engine needs to import `tyse-api`.
