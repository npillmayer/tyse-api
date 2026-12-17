# BOX-EXT-00 adapter acceptance expectations

Status: frozen expectations, updated 2026-12-12. BOX-EXT-03 supplies native Box
adaptation/composition evidence; BOX-EXT-04 adds supplied-text preparation and
retained rendering. BOX-EXT-05 adds scoped producer/formatter execution and
lifetime/coverage evidence. BOX-EXT-06 adds whole-entry flow acceptance and retained
rendering. The [Content/Box contract](../../../pagelayout/doc/API.md#content-and-boxes) and
[cross-module API design](../../../css-box-layout/doc/API.md)
define ownership and package dependencies.

`box-ext-00.json` complements the independent
[core geometry data](../../../css-box-layout/layout/testdata/extension/README.md).
From the css-box-layout checkout, run:

```sh
python3 layout/testdata/extension/verify.py --content-fixtures ../tyse-api/compose/testdata/box-ext-00.json
```

The checker validates selection outcome tables, linked root-spacing arithmetic,
simple per-owner text-bound cases and fake paragraph metrics. It calls no Go
library, requires no fonts and does not certify runtime ownership or fitting.

All dimensions are CSS pixels; rectangles are `[x,y,w,h]`. The text fixture uses
three indivisible 20px words separated by 5px spaces and 10px lines, greedy packing
with no hyphenation. Min/max widths are 20/70; widths 70 and 40 require one/three
lines. These metrics are a deterministic preparer specification, not real-font
expectations. Preparation occurs once; accepted output is immutable across trials.

| Data | Runtime evidence and remaining work |
| --- | --- |
| Selection, native spacing and independent identities | BOX-EXT-03 complete: actual Box results, exact Rest/Progress and native spacing fixtures |
| Copied payloads, duplicate coverage, service closure | BOX-EXT-03 complete: detached ownership, qualified coverage and closed-service proof; BOX-EXT-05 adds execution binding, invocation expiry and producer rollback |
| Supplied text and preparation failure | BOX-EXT-04 complete: neutral/facade lifecycle tests, real-font source parity, two-width reuse, generated origins and retained proof |
| Text overflow, source sizing and acceptance | BOX-EXT-03 preserves owner policy/native bounds; consume-on-acceptance flow integration follows in 06 |

`Selection.Box()` now executes the native selection matrix. Tests in
[box_test.go](../box_test.go) reproduce horizontal/vertical native envelopes,
independent namespaces, exact disjoint remainders, zero-height coverage and nested
overlap rejection. Existing scope/intrinsic/overflow tests now inspect shared Boxes
and qualified source identities. The [rendering proof](proof/README.md) uses real
retained text and an image after closure with sealed provider counters.
Invalid, exhausted and visually empty Content remain distinct. See the
[supplied text tests](../text_test.go), [typography integration](../../internal/integration/text_test.go)
and [retained painting tests](../../internal/integration/paint_text_test.go).

BOX-EXT-05 evidence: [hook tests](../hooks_test.go),
[lifecycle tests](../hook_lifecycle_test.go),
[executable example](../hook_example_test.go) and
[real-font integration](../../internal/integration/hook_test.go). They cover
scoped production, two-width complete formatting, optional intrinsic sizing,
required empty children, nested budgets/cycles, rollback, resource reservation and
retained rendering after closure. The independent contract record count stays
40 core plus 22 adapter records; those numeric fixtures do not replace runtime
hook/lifecycle evidence. Placeholder/interpolation support remains deferred.

BOX-EXT-06 runtime evidence lives in [block_flow_test.go](../../flow/block_flow_test.go),
[core custom fitting](../../../css-box-layout/layout/custom_test.go) and the
[real-font rendering test](../../internal/integration/paint_block_flow_test.go).
[custom-flow.svg](proof/custom-flow.svg) shows the same native/generated panel at
180 and 260 CSS pixels, after prior flow, with outer padding and borders. The test
rejects a short receiver, retries successfully, accepts the exact suffix, closes
all execution, then paints twice with sealed service counters. Regenerate only
intentionally using `TYSE_API_CUSTOM_FLOW_PROOF` on that test.

For a warning that changes height with the frame, see the [responsive proof](proof/README.md#responsive-warning-in-document-flow).

For a fixed box in an HTML document, see the [bookshop proof](proof/README.md#custom-box-in-document-flow).
The [integration test](../../internal/integration/paint_custom_document_test.go)
loads the chart and its surrounding paragraphs as one main branch. The
paginator chooses the frame and `WalkPage` delivers the complete page.
