# Implementation plan for fixed custom boxes

The [design note](CUSTOM-BOXES.md) explains how an extension can supply the
interior of a block in ordinary document flow. Each binding supplies one
fixed, indivisible interior on an empty static block in the main channel. The
paginator owns page selection throughout. No `BlockFlow` is required.

## Checklist

1. [x] Add [six acceptance cases](../../pagelayout/paint/custom_box_test.go)
   using the existing synthetic paragraph backend. Check the selected pages
   and paint them twice after closing preparation.
2. [x] Add `ResolveBox func(SourceInfo) (layout.Box, bool, error)` to
   [content.LoadOptions](../../pagelayout/content/load.go). The
   [loader](../../pagelayout/content/resolve_box.go) calls it with copied
   source facts in main-tree order. It validates each binding before
   normalization and sets `RenderNode.Custom`, preserving source identity and
   CSS style. The acceptance test assigns the resolver directly.
3. [x] Make [EmptyRange](../../pagelayout/content/empty.go) account for custom
   interiors. A document containing only the chart produces one page.
4. [x] Retain the finished box from `CustomSelections()` in the
   [frozen fragment](../../pagelayout/content/fit.go#L563).
   [SelectedBox.Interior](../../pagelayout/content/selected.go#L79) exposes
   that box on its wrapper after frame composition and session closure.
5. [x] Visit the interior during the [content phase of page painting](../../pagelayout/paint/paint.go#L331).
   [Finished-box traversal](../../pagelayout/paint/box.go) starts at the
   wrapper's content origin. Each wrapper receives one decoration callback
   and each offset applies once.
6. [x] Test invalid hosts, conflicting source claims and resolver errors.
   The [loader tests](../../pagelayout/content/resolve_box_test.go#L82) check
   that a failed load returns no document and preserves the original cause.
7. [x] Add a [real-font example](../internal/integration/paint_custom_document_test.go)
   and an [SVG proof](../compose/testdata/proof/custom-document.svg) of a
   bookshop sales chart between two ordinary HTML paragraphs.
8. [x] Update the [composition guide](../compose/README.md#place-a-box-in-a-document),
   [loader example](../../pagelayout/content/resolve_box_example_test.go) and
   [design documents](../../pagelayout/doc/API.md#fixed-boxes-in-document-flow)
   to describe the supported contract and [remaining limits](CUSTOM-BOXES.md#current-limits).

## Acceptance test

Run from the `pagelayout` module root.

```sh
go test ./paint -run '^TestCustomBoxPaginationAndPaint$' -count=1 -v
```

The test calls `Paginate`, closes the preparation session and delivers
each selected sequence through `Shipout` and `WalkPage`. Each paragraph
occupies 10 CSS pixels. The frame is 100 px wide with its content origin
at (13, 23). The chart is a 40 × 20 px image with a recognizable payload.

| Case | Frame height | Page 1 | Page 2 | Page 3 | Image origin |
| --- | ---: | --- | --- | --- | --- |
| `unbound` | 30 px | A, B | — | — | — |
| `exact_fit` | 30 px | A, chart | B | — | (13, 33) |
| `one_page` | 40 px | A, chart, B | — | — | (13, 33) |
| `box_only` | 30 px | chart | — | — | (13, 23) |
| `one_pixel_short` | 29 px | A | chart | B | (13, 23) |
| `padded` | 43 px | A, chart, B | — | — | (17, 36) |

The test records CSS wrapper decorations separately from image and paragraph
callbacks. In the padded case the wrapper stays at (13, 33) and grows to
100 × 23 px. Only the image moves by the 4 px left and 3 px top padding.

## Verification · 14 December 2026

The [loader tests](../../pagelayout/content/resolve_box_test.go) cover source
order, copied metadata, CSS, routing and declined bindings. Run them from
`pagelayout` with `go test ./content -run '^TestResolveBox' -count=1`.
Input, CSS profile and routing failures occur before the first resolver call.
Once resolution starts, a failure returns a `*content.LoadError` with a
diagnostic at the offending source element.

| Diagnostic | Verified behavior |
| --- | --- |
| [`box.host`](../../pagelayout/content/resolve_box_test.go#L275) | Unsupported hosts and ancestors fail. Even collapsed whitespace, suppressed children and routed children count as source children. |
| [`box.interior`](../../pagelayout/content/resolve_box_test.go#L166) | Invalid or splittable boxes and unsupported attachments fail. Repeated images identify the conflicting placement. [Overlapping paragraph ranges](../../pagelayout/content/resolve_box_test.go#L216) fail while adjacent ranges succeed. |
| [`box.resolve`](../../pagelayout/content/resolve_box_test.go#L122) | A callback error stops resolution even after a successful binding. Both `errors.Is` and `errors.As` reach the original cause. |

The [empty-range regression](../../pagelayout/content/empty_test.go) checks
that a custom interior requires fitting while the adjacent empty spans can
still be skipped. In `box_only`, the paginator selects one page with a
100 × 20 px wrapper at (13, 23).

The [selection test](../../pagelayout/content/selected_test.go#L22) checks
which wrappers carry interiors in the full selection, a prefix, a resumed
suffix and an empty alternative. [Frame composition](../../pagelayout/content/compose_test.go#L12)
preserves the association and checks translated descendants against the
frame. [Embedded paragraphs](../../pagelayout/content/compose_overflow_test.go#L46)
keep their own text overflow permissions.

All six acceptance cases pass without skips or overlays. Both paint passes
after preparation closes give the expected pages, reading order, wrapper
geometry and image positions. The [nested case](../../pagelayout/paint/custom_box_test.go#L148)
also checks decoration order, manual placement offsets, missing callbacks
and the location and cause of image failures.

The [bookshop example](../internal/integration/paint_custom_document_test.go)
passes the entire document to the paginator. After preparation closes, two
`Shipout` passes through `WalkPage` must reproduce the same chart, surrounding
text and SVG bytes. Run the test from `tyse-api` to compare with the saved
[proof](../compose/testdata/proof/README.md#custom-box-in-document-flow).

```sh
go test ./internal/integration -run '^TestCustomDocumentProof$' -count=1 -v
```
