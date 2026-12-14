# Custom boxes in document pagination

**Design proposal · 14 December 2026.** A TySE extension should be able to
place a box between two paragraphs and let the ordinary paginator decide
which page it belongs on. The CSS fitter already understands that arrangement.
The [source resolver](../../pagelayout/content/load.go) now binds fixed
interiors to source elements. The paginator fits a custom box even when it
is the only content in the document. Each selected wrapper exposes its
[frozen interior](../../pagelayout/content/selected.go#L79). `WalkPage`
paints it in reading order at the wrapper's content origin.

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
with no ordinary CSS children. CSS resolves its width, margins, border and
padding. The extension supplies either a finished interior or a formatter
that receives the resolved content width. The
[structural fitter](../../css-box-layout/layout/fit_custom.go) accounts for
the space used by preceding siblings and validates any declared cuts.

## Where BlockFlow fits

The two paths use the same CSS structural fitter. They answer different
questions about who chooses the next rectangle and what remains to be laid out.

| Question | Document pagination | [BlockFlow](../flow/README.md) |
| --- | --- | --- |
| What is queued? | [Branch roots](../../pagelayout/content/normalize.go#L119) of type `content.Box`. The main channel normally has one residual root. | Individually admitted `content.Block` entries in reading order. |
| Who supplies the next rectangle? | The paginator tries frames from eligible page templates. | The client supplies each rectangle and chooses a trial. |
| How does fitting resume? | [Page state](../../pagelayout/state.go#L145) retains an exact continuation inside a tree, together with span and anchor state. | `Accept` returns the remaining queue for the tried version, with any partial entry at the front. |
| What can be painted? | A selected page with frozen frame fragments via `WalkPage`. | A finished `layout.Box` at a caller-supplied origin via `WalkBox`. |

For example, a client distributing address labels over a sheet
can try several cell sizes against the same queue. [EnumerateBlocks](../../pagelayout/content/block.go#L139)
builds a temporary CSS tree for those entries. Accepting a trial advances
only that queue. It conveys no information about where a chart belongs
between paragraphs A and B.

The existing [panel example](../internal/integration/paint_block_flow_test.go)
combines prepared HTML and generated text inside a custom box
([rendered result](../compose/testdata/proof/custom-flow.svg)). To embed a
panel in a document, the engine also needs to know where it belongs and
which source material it represents. A paragraph used inside the panel
must not be consumed twice. Keep `tyse-api/flow` available independently.
An author inserting a chart should have no queue to manage.

## What the experiments showed

Temporary Go test overlays exercised the existing paginator with its
[synthetic paragraph backend](../../pagelayout/page_test.go). Each paragraph
contained one letter and occupied 10 CSS pixels. Margins were zero. For the
custom case, the overlay set `RenderNode.Custom` on the empty `div` during
[projection](../../pagelayout/content/project.go#L178). It wrapped
`layout.EmptyBox(40, 20)` in `layout.FixedBlock` to stand in for the chart.
Page search and register handling were unchanged.

| Frame size | Interior | Page 1 | Page 2 |
| --- | --- | --- | --- |
| 100 × 30 or 100 × 40 px | Ordinary empty div | A, B (20 px) | — |
| 100 × 30 px | Fixed box | A, box (30 px) | B |
| 100 × 40 px | Fixed box | A, box, B (40 px) | — |

The auto-width wrapper occupied 100 × 20 px at y = 10 px within the frame.
This established placement and continuation for a fixed box in this fixture.
The overlay bypassed the missing public binding.

A second overlay used an image attachment as the interior and installed an
image callback. Across both pages, [WalkPage](../../pagelayout/paint/paint.go#L148)
visited the custom wrapper once and reported **zero images**.
[WalkBox](../../pagelayout/paint/box.go#L22) reported the same image once
when given the interior directly. At the time of the experiment, the fragment
omitted the fitter's `CustomSelections()`. A correct page count alone would
miss this failure.

[freezeFragment](../../pagelayout/content/fit.go#L563) now retains the
finished interior for each selected wrapper. Frame composition moves the
wrapper and checks the interior at its new content origin. The wrapper's
height already accounts for the interior, so the flow advances only once.

## First implementation · place and paint a fixed box

The first implementation supports an indivisible, fixed interior on an
otherwise empty, static block in the main flow.
The [implementation plan](CUSTOM-BOXES-PLAN.md) tracks the work and the
six acceptance cases.

1. **Bind the source element.** The host interprets the author's convention
   in `content.LoadOptions.ResolveBox` and supplies a finished box, for
   example through [compose](../compose/README.md). The loader checks the
   host and interior, preserves the source and computed outer style, and
   rejects conflicting source claims. A nil callback or declined binding
   preserves ordinary loading.
2. **Fit in the document tree.** Set `RenderNode.Custom` on the chosen leaf
   and use the existing [frame trials](../../pagelayout/page_arrangements.go#L99).
   Preserve the paginator's comparison of alternative breaks. Check that
   [empty-range detection](../../pagelayout/content/empty.go) cannot skip a
   custom interior merely because its host has no text or children.
3. **Retain the selected interior.** Associate the selected finished box with
   its wrapper in the frozen `content.FitFragment`. Retain the output needed
   for painting without retaining a formatter or a live preparation session.
4. **Paint in document order.** During page traversal, paint the wrapper's
   decoration once and visit its interior at the resolved content origin.
   Reuse finished-box traversal, accounting for the frame and wrapper offsets
   exactly once. Preserve ordering relative to surrounding paragraphs.

The [end-to-end test](../../pagelayout/paint/custom_box_test.go) uses the
public API, closes preparation and paints the selected pages twice. All six
cases pass. In the padded case the wrapper stays at (13, 33) while the image
appears once per pass at (17, 36), between paragraphs A and B.

## Subsequent work

1. **Responsive interiors.** Bind a `layout.ContainerExecutor` during
   document fitting. Try different template widths from the same input and
   retain only the selected result. Keep execution services outside frozen pages.
2. **Fragmentation.** Admit declared cuts. Carry the exact fixed remainder
   and logical progress through the document continuation. Test resumption
   at a different width, where composing the whole interior again could
   duplicate or lose material.
3. **Advanced placement.** Consider anchored rows and generated secondary
   flows when a feature needs to compete for space outside ordinary source
   order. The paginator must validate anchor eligibility, refit affected
   frames and compare placement with deferral.

The [PDF adapter separation](API-REFACTORING.md#rendering) remains independent.
Keep the Go binding in `pagelayout/content` expressed in terms of public
`layout` and `content` types. Neither engine needs to import `tyse-api`.
