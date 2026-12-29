# Implementation plan for separating the PDF adapter

**Stage A · Complete · 19 December 2026.** This plan covers
[migration step 6](API-REFACTORING.md#migration-status) of the Go API
refactoring. It implements the [rendering design](API-REFACTORING.md#rendering).
A Go client can send page decorations to a `print.Target` without importing
PDF or Folio. TySE retains its direct PDF drawing and error handling.

## What changes for a caller?

The [neutral adapter](../../docrender/adapter/pagelayout/README.md)
and [direct PDF adapter](../../docrender/adapter/pagelayoutpdf/README.md)
each export `Decorations`. Callers of the removed `pagelayout.PDFDecorations`
should import `docrender/adapter/pagelayoutpdf` and call
`pagelayoutpdf.Decorations(page)`. Neutral callers keep their existing import.

| Caller | Call | Glyph callback for the same destination |
| --- | --- | --- |
| Inspect, capture or submit operations to a target | `pgprint.Decorations(target)` | `typrint.FragmentGlyphs(target)` |
| Draw directly into a PDF page, as TySE does | `pgpdf.Decorations(page)` | `page.PaintFragmentGlyphs` |

```go
import (
    pgprint "github.com/npillmayer/docrender/adapter/pagelayout"
    pgpdf   "github.com/npillmayer/docrender/adapter/pagelayoutpdf"
    typrint "github.com/npillmayer/docrender/adapter/typography"
)
```

A caller imports only the packages it uses. A PDF page already implements
`print.Target`, so `pgprint.Decorations(page)` remains valid. The difference
is visible when conversion fails **before** the page receives a batch.
For instance, two solid borders with different opaque colors cause a
neutral `print.ErrUnsupported`. The direct binding also supplies
`pdf.ErrUnsupported`. A wrapper around `Submit` alone would never see this
failure.

The [TySE renderer](../../tyse/internal/typeset/render.go) uses the direct
PDF adapter. The [tytui demo](../../tytui/demo/pdf.go) continues to use the
neutral path.

## Package boundaries

The arrows below show the production imports, including the
PDF backend's dependency on Folio. Both bindings
return [`paint.Decorations`](../../pagelayout/paint/paint.go).

```text
adapter/pagelayout     ──┬──► adapter/internal/decoration ──► print
                         └──► print

adapter/pagelayoutpdf  ──┬──► adapter/internal/decoration
                         ├──► print
                         └──► pdf ┬─► print
                                  └─► Folio
```

- **`adapter/internal/decoration`** owns conversion of resolved page, frame,
  box and marker records, plus the context attached to callback errors.
  Both public adapters can import this Go `internal` package. Clients
  outside `adapter` see only the two binding functions.
- **`adapter/pagelayout`** owns `Decorations(print.Target)`, including
  checks for nil and typed-nil targets. It knows nothing about PDF errors.
- **`adapter/pagelayoutpdf`** owns `Decorations(*pdf.Page)`. It translates
  conversion errors and passes successful batches to
  [`(*pdf.Page).Submit`](../../docrender/pdf/target.go).
- **`pdf`** owns target validation, font embedding and serialization.
  **`print`** owns immutable drawing values, capture, rewriting and replay.
  Keep both independent of the page layout engine.

The [shared callback factory](../../docrender/adapter/internal/decoration/callbacks.go)
exposes one function inside `docrender/adapter`.

```go
func Callbacks(submit func(print.Batch, error) error) paint.Decorations
```

Each callback passes its conversion result to the binding once. The binding
can translate an error or submit a complete batch. The factory adds page,
frame, box or marker context to the returned error. This keeps both the
conversion and the attribution of failures in one place.

## Behavior to preserve

### Geometry, order and lifetime

- The [walker](../../pagelayout/paint/typography/paint.go) supplies page-local
  decoration coordinates in CSS pixels. Convert them once by 72/96.
  The application sizes the sheet separately. Glyph translations already
  use big points. Preserve the top-left origin and downward Y axis.
- Use effective fragment edges. Paint the background followed by top,
  bottom, left and right bands. Preserve the current float32 border-fit
  arithmetic and promotion before adding offsets. Omit zero-width sides.
  Retain transparent and zero-area operations in neutral batches.
- Use retained marker ink, origin and stroke for discs, circles and
  squares. Preserve all paint roles. Both bindings leave `Image` unset.
- A valid decoration produces one complete batch. Failed conversion
  submits nothing. Propagate a target failure once, without retry. A
  rejected PDF batch leaves previous successful drawing intact.
- Keep the selected pages usable after preparation closes, with borrowed
  fonts alive through the walk. Direct [glyph painting](../../docrender/pdf/fragment.go)
  skips transparent glyphs. [Capture](../../docrender/adapter/typography/glyphs.go)
  retains their fonts for possible recoloring. Keep TySE on direct glyph
  painting so this difference cannot change which inputs render.

### Error matrix

Use `errors.Is` for all applicable causes. Check diagnostic context separately.
Preserve the frame ID, box tree and ID when available, and marker ID.
The neutral column assumes a recording target unless the row names a PDF page.

| Case | Neutral binding | Direct PDF binding |
| --- | --- | --- |
| Negative extent, oversized border or invalid circle stroke | `print.ErrInvalidInput`, zero submissions | Same cause plus `pdf.ErrInvalidInput` |
| Mixed visible border colors or unknown marker type | `print.ErrUnsupported`, zero submissions | Same cause plus `pdf.ErrUnsupported` |
| Valid geometry with a partially transparent background | Recording target retains alpha. A PDF target rejects the batch. | `Page.Submit` returns both unsupported categories and the operation index |
| Nil or typed-nil neutral target, nil or uninitialized PDF page, valid input | `print.ErrInvalidInput` on use | Both invalid-input categories on use |
| Target rejects a valid batch | Preserve the target's cause and any earlier accepted batches | Preserve the existing `Page.Submit` error chain and batch context |

Also exercise `pgprint.Decorations(page)` with a conversion failure.
It must report only the print category even though the destination is a PDF
page. Keep the existing precedence when both input and destination are bad.
The neutral binding checks for a missing target first. The PDF binding
classifies a failed conversion before it attempts submission.

## Acceptance fixtures

### One selection, three delivery paths

The [`selectedPages` fixture](../../docrender/adapter/pagelayoutpdf/integration_test.go)
uses the checksum-pinned [Gentium Plus face](../../opentype/testdata/fonts/GentiumPlus-R.ttf)
and closes preparation before returning two selected pages.
[`TestPDFTargetMatchesDirectTwoPageTraversal`](../../docrender/adapter/pagelayoutpdf/pdf_target_test.go)
walks those same pages into three independent PDF documents.

1. Direct PDF decorations and `Page.PaintFragmentGlyphs`.
2. Neutral decorations and `adapter/typography.FragmentGlyphs` targeting a PDF page.
3. The same neutral callbacks targeting `print.CapturePage`, followed by
   `print.ReplayPage` without a transform.

Compare the parsed drawing instructions in order, allowing the existing
differences in graphics and text grouping. Byte equality across the three
documents would overconstrain serialization. Keep independent assertions
for two 225 × 120 bp pages, four frame visits including unused frames,
three glyphs, inline object interleaving and the continued root's opening
and closing edges. Those expectations catch a conversion bug shared by
all three paths. Keep the marker tests separate from this fixture.

### A failure that distinguishes the bindings in TySE

Use the existing `fixture()` in the [render tests](../../tyse/internal/typeset/render_test.go)
and override its HTML file with the following content.

```html
<body style="hyphens:none">
  <p>First page.</p>
  <p style="break-before:page;border:2px solid #000000;border-left-color:#ff0000">Second page.</p>
</body>
```

The second paragraph passes CSS loading and pagination. Different colors
on positive-width sides fail during box conversion. This specifically
detects an accidental switch to the neutral binding. The existing
partial-alpha **text** test exercises a different failure in glyph painting.

- Require `paint page 2` and `decoration box` context plus both
  `print.ErrUnsupported` and `pdf.ErrUnsupported`. Box IDs vary between runs.
- `Render` must return nil bytes and a zero summary. `RenderFile` must
  return a zero summary and preserve a pre-existing destination.
- Keep the ordinary success fixture separate. It produces two 480 × 660 bp
  pages with the selected font embedded and the reported glyph count
  matching the parsed PDF.

[`TestRenderDecorationFailure`](../../tyse/internal/typeset/render_test.go)
exercises both entry points. Run it from `tyse` with
`go test -mod=readonly ./internal/typeset -run '^TestRenderDecorationFailure$' -count=1 -v`.

## Implementation sequence

Run the focused tests after each step. Each step should leave the existing
application buildable. Record the observed results here as the work lands.

### 1. Establish the acceptance tests

- [x] Align the indirect `uax` requirement in [`tyse/go.mod`](../../tyse/go.mod)
  from `v0.3.0-alpha1` to `v0.3.0-alpha1.0.20261208153712-7a046efcdcb2`.
  This was the only change requested by `go mod tidy -diff`. The local
  replacement remains in place and the second comparison was clean.
- [x] Add `TestRenderDecorationFailure` and verify the original direct
  binding. Both subtests passed. A temporary Go overlay that changed
  only the call to `Decorations(page)` made both fail as intended.
  The page and box context survived, but `pdf.ErrUnsupported` was lost.
- [x] Extend the external adapter tests. `TestPDFTargetDecorationErrors`
  compares both bindings on the same PDF page, including rejection of
  background operation 0 and border operation 1. Neither rejection
  changes earlier drawing. `TestNilPDFTargetErrorPrecedence` distinguishes
  a missing target from an unsupported marker. The callback tests check
  error causes, identities, submission counts and the unset `Image` field.
- [x] Run the three-path comparison and the independent geometry, marker,
  capture, replay and failure tests. Record the imports before extraction.

**Exit check passed.** The reference pages produced the same drawing
instructions through all three paths. The adapter, PDF, print and TySE
render and project tests passed. Race checks passed for the page adapter
and `TestRenderDecorationFailure`. Production rendering code is unchanged.

#### Import baseline

With Go 1.27.4 and `GOWORK=off`, the production dependency counts were
82 for `adapter/pagelayout`, 34 for `adapter/typography`, 58 for `pdf`
and 1 for `print`. The page adapter directly imported `docrender/pdf`
and reached 12 Folio packages through it.

Inspect the direct imports from `docrender` independently of those counts.

```sh
go list -mod=readonly -f '{{.Imports}}' ./adapter/pagelayout
go list -mod=readonly -f '{{.TestImports}} {{.XTestImports}}' ./adapter/pagelayout
```

The external tests additionally import `folio/reader`, the typography
bridges for preparation and painting, and the OpenType glyph and render
adapters. These test imports are excluded from the production counts.

### 2. Extract the shared conversion code

- [x] Create `docrender/adapter/internal/decoration`. Document `Callbacks`
  and keep the [rectangle and border](../../docrender/adapter/internal/decoration/rectangles.go)
  and [marker](../../docrender/adapter/internal/decoration/markers.go)
  helpers private.
- [x] Route both public bindings through `decoration.Callbacks`.
  Keep `nilTarget` in the [neutral binding](../../docrender/adapter/pagelayout/decorations.go)
  and PDF error translation in `PDFDecorations`.
- [x] Verify the internal package's production imports and update the
  [dependency table](../../docrender/doc/API.md#current-package-dependencies)
  and [drawing guide](../../docrender/doc/PAINT.md#drawing-callbacks).

**Exit check passed.** Both entry points retain their original paths.
Page, frame, box and marker callbacks share conversion and error context.
The full `docrender` and `tyse` test suites passed, including the three
delivery paths and late decoration failure. Vet passed for the adapters,
PDF and print packages. The page adapter also passed the race detector.

`go list -mod=readonly -deps` found 36 nonstandard dependencies for the
converter, excluding itself. Neither public binding, PDF nor Folio appears
in that graph. The public page adapter still includes the PDF binding.
Its count rose from 82 to 83 with the addition of the internal package.

### 3. Introduce the direct PDF package

- [x] Create `docrender/adapter/pagelayoutpdf` with `doc.go` and
  `decorations.go`. Implement `Decorations(*pdf.Page) paint.Decorations`
  using the internal factory. On conversion failure wrap the original
  cause together with `pdf.ErrUnsupported` for `print.ErrUnsupported`,
  otherwise with `pdf.ErrInvalidInput`. On success return
  `page.Submit(batch)` directly.
- [x] For the interval until TySE migrates, let the old
  `pagelayout.PDFDecorations` forward to the new function. It contains
  no conversion or error logic. Remove this temporary dependency in step 5.
- [x] Move direct PDF tests, PDF inspection helpers and the PDF example
  to `pagelayoutpdf_test`. Rename `ExamplePDFDecorations` to
  `ExampleDecorations` there. Keep the existing neutral example, recording
  target tests and neutral marker checks with `pagelayout_test`.
- [x] Keep the real-font tests that use `selectedPages` together in the
  new package's external integration tests. Move the two-page neutral
  traversal, capture and replay checks with the fixture. Retain all
  independent assertions. Check references to `sourceID`, `captureTarget`,
  color and border helpers when splitting files. Keep PDF readers and
  test helpers in `_test.go` files. Separate the import checks from the
  rendering fixture into `dependencies_test.go`.
- [x] Run the comparison using `pgpdf.Decorations` on the direct path
  and `pgprint.Decorations` on both neutral paths. Check the two examples
  independently and exercise all three marker shapes and their errors.

**Exit check passed.** The [neutral](../../docrender/adapter/pagelayout/neutral_example_test.go)
and [direct PDF](../../docrender/adapter/pagelayoutpdf/example_test.go)
examples both passed. The three delivery paths produced matching drawing
instructions on both pages. The [marker tests](../../docrender/adapter/pagelayoutpdf/markers_test.go)
verified disc, circle and square drawing against independently positioned
print operations. Partial alpha failed without changing the PDF.

The full `docrender` suite, adapter vet checks, race tests for both bindings
and TySE render and project tests passed. At the end of step 3 the TySE
renderer was the only caller of the deprecated function.
The [import checks](../../docrender/adapter/pagelayout/dependencies_test.go)
now run separately from the real-font fixture.

At this stage the new direct adapter had 83 nonstandard production
dependencies. The temporary forwarder brought the neutral adapter to 84.
The internal converter retained 36 and remained independent of PDF and Folio.

### 4. Migrate the TySE renderer

- [x] In `tyse/internal/typeset/render.go` change the `pgpdf` import to
  `github.com/npillmayer/docrender/adapter/pagelayoutpdf`. Change
  `pgpdf.PDFDecorations(page)` to `pgpdf.Decorations(page)`.
- [x] Keep the glyph-counting closure around `page.PaintFragmentGlyphs`,
  sheet sizing, preparation closure, `Shipout`, error wrapping and
  [file publication](../../tyse/internal/typeset/output.go) intact.
- [x] Run both the manual and prepared-project tests, including the new
  late conversion error, existing late glyph failure and destination
  protection. Check the CLI build and tests.
- [x] Search sibling Go sources for `PDFDecorations`. Migrate any remaining
  direct callers before removing the old function. Neutral callers keep
  their current import.

**Exit check passed.** Only the adapter import and the call in
[`render.go`](../../tyse/internal/typeset/render.go) changed. The CLI
produced byte-identical PDFs before and after the migration for the
[sample document](../../tyse/examples/content.html) and
[template](../../tyse/examples/pages.html) with Gentium Plus Regular.
Both runs reported two pages and 736 glyphs.

The CLI build, full TySE test suite, vet and the docrender adapter, PDF
and print tests passed. The late decoration, glyph and project failure
tests also passed under the race detector. Existing destinations survived
the failures. `go list -mod=readonly -deps ./cmd/tyse` confirmed that the
CLI uses `adapter/pagelayoutpdf` without pulling in `adapter/pagelayout`.
After the migration, the only Go reference to `PDFDecorations` was the
temporary forwarder itself.

### 5. Remove the old binding and enforce the import boundaries

- [x] Delete the temporary forwarder and remove the PDF-specific imports
  from `adapter/pagelayout`. A permanent wrapper taking `*pdf.Page` would
  restore the dependency this change is meant to remove.
- [x] Extend [`TestDependencyBoundaries`](../../docrender/adapter/pagelayout/dependencies_test.go)
  to inspect production packages
  with `go list -mod=readonly -deps` and a timeout. Compare exact package
  paths and slash-delimited descendants. Keep all existing exclusions.
- [x] Apply the rules below and rerun the existing [print](../../docrender/print/print_test.go)
  and [glyph adapter](../../docrender/adapter/typography/glyphs_test.go)
  dependency tests. Run the application tests again with the forwarder gone.

| Production package | Required boundary |
| --- | --- |
| `adapter/pagelayout` and `adapter/internal/decoration` | Exclude `docrender/pdf`, `adapter/pagelayoutpdf`, `github.com/carlos7ags/folio`, concrete typography bridges, font discovery and shaping adapters. |
| `adapter/pagelayoutpdf` | Can depend on `pdf` and the shared converter. Exclude concrete pagination typography bridges, font selection, the TySE modules and demo applications. |
| `pdf` | Keep `pagelayout`, `css-box-layout` and `w3c-dom` out of the backend. |
| `print` | Keep `typography/fontresource` as its only nonstandard dependency. |

**Exit check passed.** Before removal the new test caught the direct PDF
adapter, the PDF backend and 12 Folio packages in the neutral adapter's
production dependencies. After removal all four package checks passed,
as did the print and glyph adapter checks. No sibling Go source refers to
`PDFDecorations`. Folio remains in [docrender's module file](../../docrender/go.mod)
for the PDF backend.

The neutral adapter dropped from [82 dependencies before extraction](#import-baseline)
to 37. The direct PDF adapter has 83 and the shared converter has 36.
The builds, vet checks and full test suites passed for `docrender` and
`tyse`. Both page adapters also passed the race detector.

### 6. Publish and verify the split

- [x] Give each adapter its own package guide, Go documentation and
  working example. Explain when to use the direct binding, how to pair
  glyph callbacks, and which errors arise before submission. Include the
  import and function rename for existing clients.
- [x] Update the [docrender overview](../../docrender/README.md),
  [documentation index](../../docrender/doc/README.md),
  [API dependency table](../../docrender/doc/API.md#current-package-dependencies),
  [paint guide](../../docrender/doc/PAINT.md), [PDF guide](../../docrender/pdf/README.md),
  [PDF package comment](../../docrender/pdf/doc.go) and adapter comment
  in [go.mod](../../docrender/go.mod).
- [x] Show the two callback choices in the
  [layout-to-output diagram](../../docrender/doc/diagrams/layout-to-output.dot).
  Check the [print delivery diagram](../../docrender/doc/diagrams/print-delivery.dot)
  for consistency. Regenerate changed SVGs from their Graphviz sources.
  Distinguish runtime delivery arrows from Go imports.
- [x] Correct the [TySE design](../../tyse/doc/DESIGN.md),
  [page painting guide](../../pagelayout/paint/typography/README.md)
  and its [package comment](../../pagelayout/paint/typography/paint.go), and
  the [typography render guide](../../typography/render/README.md).
  These are caller references. The engines acquire no new imports.
- [x] Check local links and examples across sibling checkouts. Update
  [migration step 6](API-REFACTORING.md#migration-status) and
  [the custom box follow-up](CUSTOM-BOXES.md#subsequent-work). Record
  measured results separately from the original experiment.

**Exit check passed.** Direct PDF painting, neutral submission to PDF and
unchanged capture and replay produced matching drawing instructions on
both reference pages. The error matrix, publication and dependency tests
passed. The [production measurements](API-REFACTORING.md#production-measurements-after-the-pdf-split)
confirm that the neutral adapter and shared converter reach neither PDF
nor Folio.

With Go 1.27.4 and `GOWORK=off`, `docrender` and `tyse` each passed
build, vet, ordinary and race tests. The TySE API integration tests and
the page paint bridge and typography render tests passed. Both adapter
examples ran, 14 Go snippets from the package guides compiled and local
links resolved. The two [demo commands](../../docrender/README.md)
produced the two-page document and the three-page recolored list.

## Verification

Run from the `tyse-api` root with Go 1.27.4 or newer and the sibling
checkouts used by each module. Use `GOWORK=off` to check local replacements
independently. The first group also works before extraction once the
step 1 module check is complete.

```sh
export GOWORK=off
(cd ../docrender && go test -mod=readonly ./adapter/... ./pdf ./print -count=1)
(cd ../tyse && go test -mod=readonly ./internal/typeset -run 'Test(Render|Project)' -count=1)
```

After the move, check that the named tests actually run in their new packages.

```sh
(cd ../docrender && go test -mod=readonly ./adapter/... ./print -count=1 -v \
  -run '^(ExampleDecorations|TestPDFTargetMatchesDirectTwoPageTraversal|TestTwoFrozenPagesWithTypographyBridge|TestCapturedTwoPagesMatchNeutralTraversal|TestDependencyBoundaries|TestDependencyBoundary|TestProductionDependencyBoundary)$')
(cd ../tyse && go test -mod=readonly ./internal/typeset -count=1 -v \
  -run '^Test(RenderDecorationFailure|RenderSelectedPages|RenderFailuresPublishNothing|ProjectFailuresPreserveOutput)$')
```

Count nonstandard production packages, excluding the package itself.
Compare the results with the [import baseline](#import-baseline). The
[experiment](API-REFACTORING.md#what-the-experiments-established)
measured 37 for the separated neutral adapter and 83 for the PDF adapter.
Use these numbers for comparison. The import rules are the regression
criteria.

```sh
(
  cd ../docrender || exit 1
  for pkg in ./adapter/pagelayout ./adapter/pagelayoutpdf ./adapter/internal/decoration ./adapter/typography ./pdf ./print; do
    deps=$(go list -mod=readonly -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' "$pkg") || exit 1
    printf '%s\n' "$deps" | awk -v pkg="$pkg" 'NF { n++ } END { print pkg, n-1 }'
  done
)
```

Finish with full module checks and the existing TySE API integration proofs.

```sh
(
  set -e
  export GOWORK=off
  for module in ../docrender ../tyse; do
    (cd "$module" && go build -mod=readonly ./... && go vet -mod=readonly ./... &&
      go test -mod=readonly ./... -count=1 && go test -mod=readonly -race ./... -count=1)
  done
  go test -mod=readonly ./internal/integration -count=1
)
```

## Completion boundary

Stage A ends with one converter, two public bindings and a migrated direct
caller. Extension selection in TySE, a printer-friendly output policy,
`tyse-api/output`, new drawing primitives, layout changes and scripting
remain separate decisions.
