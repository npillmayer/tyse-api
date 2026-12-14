# Implementation plan for fixed custom boxes

The [design note](CUSTOM-BOXES.md) explains how an extension can supply the
interior of a block in ordinary document flow. This plan covers one fixed,
indivisible interior on an empty static block in the main channel. The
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
4. [ ] Retain the selected interior from `CustomSelections()` in the
   [frozen fragment](../../pagelayout/content/fit.go#L562). Associate it with
   the selected wrapper and preserve it through frame composition. Keep
   execution services out of the result.
5. [ ] Visit the interior during the [content phase of page painting](../../pagelayout/paint/paint.go#L292).
   Reuse finished-box traversal at the wrapper's content origin. Preserve
   the decoration order and apply each offset once. Require all six cases
   to pass without skips or overlays.
6. [ ] Test invalid hosts, conflicting source claims and resolver errors.
   Preserve error causes and reject the whole load on failure.
7. [ ] Add a real-font example under [tyse-api/internal/integration](../internal/integration/)
   and an SVG proof that shows the custom content among ordinary paragraphs.
8. [ ] Update the package guides, design documents and examples to describe
   the supported contract and remaining limits.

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
order, copied metadata, CSS and routing, declined bindings, host and interior
validation, and conflicting claims across two hosts.

The [empty-range regression](../../pagelayout/content/empty_test.go) checks
that a custom interior requires fitting while the adjacent empty spans can
still be skipped. In `box_only`, the paginator selects one page with a
100 × 20 px wrapper at (13, 23).

All six cases now produce the expected page counts and wrapper geometry.
The unbound control passes. The five bound cases still fail at the first
paint pass because the image is missing. Steps 4 and 5 address this.
