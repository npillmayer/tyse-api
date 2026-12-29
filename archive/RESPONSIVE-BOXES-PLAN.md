# Implementation plan for responsive, indivisible interiors

**Completed · 15 December 2026.** A warning between two paragraphs
wraps to the available column width and stays together. The same loaded
document supports competing page templates. The formatter chooses how
to arrange the warning. The paginator chooses where it goes.

The [fixed-box implementation](CUSTOM-BOXES-PLAN.md) is the baseline.
This plan changes when the interior is built. It preserves the empty CSS
host, source order, ordinary page search and frozen page traversal.

## The first example

An application turns a Markdown admonition into an empty block and keeps
its heading and body as separate inputs. Start at the HTML boundary. The
attribute and lookup table belong to the example application.

```html
<style>
  .warning { padding: 6px; border: 1px solid #975510; background-color: #fff6df }
</style>
<body style="margin:0;hyphens:none">
  <p style="margin:0">Before updating the catalogue, check the following.</p>
  <div class="warning" data-tyse-box="backup"></div>
  <p style="margin:0">Continue when the copy is complete.</p>
</body>
```

The warning contains a bold heading **Keep a backup** and a regular-weight
paragraph “Save a copy of the original catalogue before you replace it.”
Prepare both strings once. For each
requested content width, lay out both complete inputs at that width and
return `compose.VBox(heading, gap, body)` with a 4 px `VSpace`. CSS owns the
outer background, border and padding. No formatter adds those edges again.

```text
Load HTML           main root → paragraph A, BoxCustom, paragraph B
                                        │
                          capability + child references
                                        │
Try a frame         CSS resolves wrapper content width
                                        │
                    borrowed executor → heading + gap + body
                                        │
Select a page       wrapper + one finished interior
                                        │
Shipout             WalkPage → A, heading, body, B
```

The frame width, available height and selected template can change from
trial to trial. Only **content width** enters the formatting decision.
Height is an outcome. A short frame may defer the entire warning, never
leave its heading behind or truncate the body. A new width can change the
layout of a still-pending warning. Once consumed, it cannot be formatted
again on that continuation.

## Responsibilities by module

| Layer | Reuse | Change in this stage |
| --- | --- | --- |
| `css-box-layout/layout` | [`FormattedBlock`](../../css-box-layout/layout/custom.go), [`ContainerExecutor`](../../css-box-layout/layout/extension.go), [custom fitting](../../css-box-layout/layout/fit_custom.go) and `CustomSelections()` | Exercise existing behavior. Keep the document's indivisibility rule outside the general CSS engine. |
| `tyse-api/compose` | [`Container`](../compose/hooks.go), [`Execution`](../compose/execution.go), scoped layout and [coverage checks](../compose/hook_run.go) | Expose the formatted declaration without constructing a separate flow entry. |
| `pagelayout/content` | [Source walk](../../pagelayout/content/resolve_box.go), [fitting relay and fragment freezing](../../pagelayout/content/fit.go) | Admit a declaration at load time and forward a borrowed executor only during fitting. Validate the returned box before CSS can split it. |
| `pagelayout` | [Frame enumeration](../../pagelayout/page_arrangements.go), exact cursors, page scoring and delivery | Bind and budget the executor for each page attempt. |
| `pagelayout/paint` | [Existing page traversal](../../pagelayout/paint/paint.go) and [glyph bridge](../../pagelayout/paint/typography/README.md) | Verify replay after closure. No new drawing callback. |

The [standalone panel](../internal/integration/paint_block_flow_test.go)
already formats the same inputs at two widths. The [bookshop page](../internal/integration/paint_custom_document_test.go)
already paints a finished assembly between HTML paragraphs. Combine these
two behaviors without creating a `BlockFlow` or importing `tyse-api` into
either engine.

## Go API boundary

Loading, direct fitting, intrinsic measurement and ordinary page search
now support responsive document hosts.

```go
// tyse-api/compose
func (c Container) FormattedBlock() (layout.CustomBlock, error)
func (c Container) DocumentBlock() (content.ContainerDeclaration, error)

// pagelayout/content.LoadOptions, alongside the existing ResolveBox
ResolveContainer func(SourceInfo) (ContainerDeclaration, bool, error)

// content.FitRequest, content.IntrinsicRequest and pagelayout.PaginationConfig
Containers layout.ContainerExecutor
```

**Declaration.** Standalone entries use `FormattedBlock`. For a document
host, [`DocumentBlock`](../compose/block.go) passes prepared inputs to
[`NewContainerDeclaration`](../../pagelayout/content/container.go).
Both paths build a CSS `layout.FormattedBlock`. The document declaration
also records each generated paragraph's owner identity and processed byte
length. It retains no preparation, formatter or service.

**Resolution.** Keep `ResolveBox` source-compatible. In the existing main
tree walk, offer each element to the fixed resolver first. On a decline
offer a fresh copy to `ResolveContainer`. A binding or error ends dispatch
for that element. Test this precedence explicitly. Accept only formatted
declarations on the new path. Both paths use the same host checks and
source locations. A document can contain both a fixed chart and a responsive
warning. A nil pair preserves ordinary loading.

**Execution.** The application binds the same `compose.Container` to a
formatter in `compose.NewExecution` and passes the execution as `Containers`
to `NewPagination`. Dispatch by capability identity, even when two names
match. Use the same execution and stable input bindings for the run,
including retries. The caller owns closure. Store it on the live run only,
outside shared state, documents, checkpoints, selections and paint data.

**Input lifetime.** Use a separate `compose.NewTextService` for the warning.
Prepare its inputs before pagination, either up front or during resolution
if `SourceInfo.TextStyle` is needed. Finish binding the execution after
loading. During a callback, use `request.Services.Layout` on the admitted
items. Keep services borrowing the document session out of the execution.
Every registered service is checked before dispatch. The active document
session fails this check with `content.ErrSessionBusy`. Serialize use,
avoid reentering the public execution and clean up partial setup on errors.
Close execution, borrowed services and document session after the final
trial, before drawing. Keep borrowed fonts valid through replay.

## Acceptance fixture

Use a deterministic backend first. Give A and B 10 px each. The warning
has a 12 px heading, 4 px gap and a body of two or four 10 px lines.
Use zero margins and a single main frame. All values below are CSS pixels.
The synthetic dimensions are test inputs, independent of real font metrics.

| Case | Frame W × H | Interior W × H | Expected selection |
| --- | --- | --- | --- |
| Wide | 214 × 70 | 200 × 36 | A, whole warning, B on one page |
| Narrow | 134 × 90 | 120 × 56 | Same order, taller warning on one page |
| Exact fit | 214 × 60 | 200 × 36 | A and warning, then B |
| One pixel short | 214 × 59 | 200 × 36 | A, then warning, then B on separate pages |
| Warning only | 134 × 70 | 120 × 56 | One page, including its 14 px of vertical edges |
| Too short everywhere | 134 × 69 | 120 × 56 | Warning alone cannot progress. No partial warning or blank page |
| Changed width | 134 × 79 then 214 × 60 | 120 × 56 then 200 × 36 | A in the first frame, warning and B in the second |

For the changed-width case, use two ordered main frames on one template
or force the template sequence. Explicitly inspect the continuation after
A. Test the reverse change too. For exact page counts fix eligibility and
use a simple positive page cost with other penalties zero. Separately test
normal competition with both templates eligible and a known lower-loss
winner. A fitting trial alone does not establish which page search selects.

Give the first frame a nonzero content origin of (13, 23). After A the
wrapper starts at (13, 33), the heading at (20, 40) and the body at
(20, 56). B starts at y = 83 in the wide case and 103 in the narrow case.
Check these as paragraph origins, independently of glyph baselines.

## Implementation sequence

### 1. Establish the acceptance tests

- [x] Add a synthetic formatter and a table-driven sibling of
  [`TestCustomBoxPaginationAndPaint`](../../pagelayout/paint/custom_box_test.go).
  Use the public loading, pagination and paint APIs. Start with one wide
  case and one narrow case. Record capability, operation and width.
- [x] Demonstrate the existing fixed path as a control. A fixed wide box
  keeps its width in the narrow frame. Capture the missing responsive
  behavior with a temporary test overlay or a local failing test. Leave
  no permanent skips or alternate implementation in the suite.
- [x] Exercise the same synthetic callback through the core fitter first.
  Confirm exact width, intact placement, retry and no-fit semantics before
  changing engine code.

#### Baseline results

The [core fitter test](../../pagelayout/content/responsive_fit_test.go)
and [fixed control](../../pagelayout/paint/responsive_box_test.go) use the
same [warning fixture](../../pagelayout/internal/warningtest/). Run both
from the `pagelayout` module root.

```sh
go test ./content ./paint -run '^Test(ResponsiveWarningCore|FixedWarningPaginationAndPaint)$' -count=1 -v
```

The core fitter requests 200 and 120 px from the same formatter. Each
warning fits at its exact height and yields no prefix one pixel below it.
The document controls preformat both widths before loading. Each paints
twice after closure at the expected paragraph origins. A wide warning
alone in the narrow frame gives `NoFit`.

A temporary Go overlay replaced the fixed binding with a formatted
declaration at the loader boundary. Both frame widths reached composition
and failed with `unsupported extension capability`. At that stage the document fitter
did not supply a container executor. Keep the fixed controls when
adding the live document cases in steps 4–6.

### 2. Declare and bind a responsive host

- [x] Implement the `compose.Container` conversion and reuse it for explicit
  block entries. Test invalid handles, child order, copied references and
  preservation of capability identity. No formatting occurs here.
- [x] Extend [`LoadOptions`](../../pagelayout/content/load.go) and the
  [resolver walk](../../pagelayout/content/resolve_box.go). Preserve main
  preorder, routing, copied facts and the empty static host rules. Reject
  whitespace children, suppressed or routed children, list items and
  unsupported ancestry. Keep ordinary CSS and source identity intact.
- [x] Reuse `box.resolve`, `box.host` and `box.interior` with a located
  `*content.LoadError`. Cover nil, decline, callback errors, invalid or
  fixed declarations, mixed documents and duplicate bindings. No partial
  document escapes.

The [conversion tests](../compose/block_test.go) check declarations without
an executor. The [loader tests](../../pagelayout/content/resolve_container_test.go)
check mixed bindings, copied facts and per-load capability uniqueness.
Two hosts may use capabilities with the same name but different identities.
Step 3 adds child-source reservations.

### 3. Protect source ownership during speculative trials

- [x] Define the first supported inputs as complete, independently prepared
  generated paragraphs with distinct source identities. Reserve each
  declaration's capability and child identities per host during loading.
  Reject shared children across hosts and conflicts with existing fixed
  claims in either source order. Keep the existing fixed-to-fixed rule for
  disjoint ranges. Defer partial or shared responsive inputs.
- [x] Verify which identities a generated paragraph exposes on its finished
  attachment using [`finished_box.go`](../../pagelayout/content/finished_box.go).
  Match declared paragraph identities against actual consumption, accounting
  for associated owner edges. Require complete, exactly-once coverage.
  Allow source-less spacers. Reject undeclared native material, foreign
  attachments, missing children and duplicate coverage. If references alone
  cannot prove completeness, carry the minimum immutable coverage facts in
  the content declaration before enabling this path. Never infer ownership
  from coordinates, names or counts alone.
- [x] Keep `compose.Execution`'s existing issued-result validation. Validate
  the neutral boundary independently with a deliberately faulty executor.
  Scope output checks to each result. Trying the same logical warning at
  two widths is legal and does not consume either input.

The [coverage tests](../../pagelayout/content/resolve_container_test.go)
exercise the neutral executor directly. A whole paragraph contributes a
range and completion (completion alone suffices for empty text). Fitting
the owner also contributes its opening and closing edges. Each trial
checks the original group and owner, zero start, final byte offset and
completion together. Two partial selections cannot substitute for a whole
paragraph. Run `go test ./content -run 'TestResolveContainer|TestContainer'`
in `pagelayout`. The document fitter calls this check during composition.

### 4. Connect the document fitter

- [x] In [`content/fit.go`](../../pagelayout/content/fit.go), implement
  `layout.ContainerExecutor` on the fitting relay or a small companion.
  Set `StructuralFitOptions.Containers` for both fresh and resumed fitters.
  Bind the borrowed executor during `Fit` and clear it on every exit,
  following the paragraph relay. Keep execution out of continuation data.
- [x] Forward the supplied context and containing width for intrinsic
  measurement. The warning's minimum and maximum widths are the respective
  maxima of the two child measurements. The vertical gap adds no width.
  Use `compose.IntrinsicFormatter` when measurement is requested. Never
  fabricate zero measurements or perform layout as a fallback.
- [x] Forward the CSS-resolved content width for composition. Require a
  valid box with that exact allocation width. Reject declared cuts before
  [split enumeration](../../css-box-layout/layout/fit_custom.go), even when
  the whole box would fit. Validate coverage from step 3. Keep descendant
  overflow and final frame containment checks in their existing layers.
- [x] Distinguish invalid output or missing execution from ordinary lack
  of space. Preserve causes and capability context. On error return no
  candidate set, even after an earlier prefix was found. Test retry from
  the untouched input and the complete-mode finite fitter.

The [document fitter tests](../../pagelayout/content/responsive_fit_test.go)
exercise exact fits, one-pixel misses, complete mode and retries from the
checkpoint after A. Run `go test ./content -run TestResponsiveWarning` in
`pagelayout`. The [Go API test](../compose/block_test.go) uses a separate
text service and a single execution for both widths. Run
`go test ./compose -run TestContainerDocumentBlockFit` in `tyse-api`.

### 5. Integrate with page search and continuation

- [x] Borrow `PaginationConfig.Containers` on [`Pagination`](../../pagelayout/state.go).
  Pass it through [ordinary frame trials](../../pagelayout/page_arrangements.go)
  with an attempt-local adapter. Charge measurement and composition against
  the page work budget as for [paragraph calls](../../pagelayout/page.go).
  Preserve outer cancellation and nested execution limits. A callback may
  run repeatedly at the same width. Require deterministic, repeatable output.
- [x] Audit [empty-span advancement](../../pagelayout/empty.go) and
  [content-height templates](../../pagelayout/page_constraints.go).
  Certified empty spans must not execute a formatter. A custom-only span
  must reach fitting. Keep the existing restricted dynamic template profile.
- [x] Exercise `PageAttempt` for both template IDs from the same initial
  state, in both orders. Then run `Paginate` with both eligible. Verify
  the losing trial has no effect on the winner. Test changed-width deferral,
  exact fits, impossible fits, cancellation, work exhaustion, closed and
  wrong bindings, and an error after an earlier successful trial.
- [x] Keep ordinary scoring, branch ownership, spans and exact checkpoints.
  Do not cache by capability alone or depend on a particular invocation
  count during search. Start without a new cache.

The [search tests](../../pagelayout/responsive_search_test.go)
check template competition in both orders. After A the retained position
is immediately before the custom host. Resuming at 214 × 60 or 134 × 80
fits the whole warning and B exactly. An impossible warning yields
`SearchInfeasible` with no selected pages. The empty-span fixture puts
forced breaks on ordinary sections, as required by the existing span planner.

Run `go test . ./paint -run 'TestResponsiveWarning|TestPageContainers|TestContentHeightRejectsResponsiveHost|TestCustomHostForcedBreak'`
in `pagelayout`. Run `go test ./compose -run 'TestDocumentExecutionServices|TestDocumentPaginationBindings'`
in `tyse-api` for session ownership, unsupported native scopes, closed
executions, incorrect bindings and work limits.

### 6. Verify selection, delivery and replay

- [x] Check that [`freezeFragment`](../../pagelayout/content/fit.go)
  retains the exact selected output, with matching wrapper, first and last
  edges and no remainder. A prefix before the warning has no interior.
  [`SelectedBox.Interior`](../../pagelayout/content/selected.go) must still
  return the chosen geometry after another trial and after closure.
- [x] Complete the acceptance matrix. Close all services and seal counters.
  Ship each selected sequence twice. Check one wrapper decoration, both
  generated paragraphs in order, translated positions and unchanged
  counters. Confirm a later paint failure retains its cause and does not
  invalidate the frozen selection. Reuse `WalkPage` without a second walk.

The [search and paint tests](../../pagelayout/paint/responsive_search_test.go)
exercise the acceptance matrix and competing templates. The
[replay tests](../../pagelayout/paint/responsive_replay_test.go)
compare the selected handle with the formatter's actual outputs and refit
the same document at the other width. After closing the document and
generated paragraph sessions, they ship the selection twice successfully.
Between those passes, the body paint callback fails deliberately. Delivery
reports the failing page and preserves the paragraph context and cause.
The final pass checks positions, line counts and decoration again, with
no further measurement, fitting or formatter calls.

Run `go test ./paint -run 'Test(ResponsiveWarning|FixedWarning)' -count=1`
in `pagelayout`. The fixture uses synthetic paragraphs. Step 7 covers
glyph output with real fonts.

### 7. Produce a real-font proof

- [x] Add `TestResponsiveDocumentProof` under [internal/integration](../internal/integration/).
  Reuse the pinned Gentium Plus faces, service counters and SVG helpers.
  Use a real `compose.Execution` with a formatter implementing composition
  and intrinsic measurement. Choose widths that demonstrably change the
  number of body lines. Keep the heading on one line in both.
- [x] Use the same prepared document and bindings for two template choices.
  Select each independently with controlled eligibility. Assert equal
  logical coverage, different line counts and heights, correct placement of
  B and stable glyphs on replay. Also let search choose freely and compare
  its winner with the corresponding isolated result.
- [x] Save both rendered pages side by side in
  `compose/testdata/proof/responsive-document.svg`. Translate whole pages
  only for the comparison. Use actual page callbacks for all content.
  Compare bytes on normal runs, provide explicit opt-in regeneration,
  rasterize and inspect for clipped text, duplicated borders and bad offsets.

The [Gentium Plus proof](../compose/testdata/proof/responsive-document.svg)
uses 460 px and 254 px frames. The heading stays on one line. The body
wraps to two and three lines respectively, increasing the wrapper height
from 125.89 px to 155.19 px. In both layouts the following paragraph
starts 20 px below the wrapper. Free search selected the wide page.
Raster inspection confirmed a single border and no clipped text.

Run the [integration test](../internal/integration/responsive_document_test.go)
from `tyse-api`. Only set the output path to replace the reference SVG
intentionally.

```sh
go test ./internal/integration -run '^TestResponsiveDocumentProof$' -count=1
TYSE_API_RESPONSIVE_DOCUMENT_PROOF="$PWD/compose/testdata/proof/responsive-document.svg" \
  go test ./internal/integration -run '^TestResponsiveDocumentProof$' -count=1
```

### 8. Publish the contract

- [x] Update the [composition guide](../compose/README.md), [custom-box
  design](CUSTOM-BOXES.md), [migration status](API-REFACTORING.md),
  [loader guide](../../pagelayout/content/README.md) and [extension design](../../pagelayout/doc/API.md).
  Include a runnable binding example, resource lifetimes, failure modes
  and a link to the comparison proof. Keep the fixed chart as the simpler
  alternative. Update sibling guides where they describe fixed-only loading.
- [x] Run the following from the `tyse-api` root with sibling checkouts.
  Check existing fixed-box proofs and package dependency tests unchanged.

```sh
(cd ../css-box-layout && go test ./... -count=1)
(cd ../pagelayout && go test ./... -count=1 && go vet ./...)
go test ./... -count=1
go vet ./...
go test -race ./internal/integration -run '^Test(ResponsiveDocumentProof|CustomDocumentProof)$' -count=1
(cd ../pagelayout && go test -race ./content ./paint/... . -count=1)
```

All commands above passed again after consolidation on 16 December 2026,
including the fixed and responsive SVG comparisons and production
dependency checks. The
[runnable binding example](../compose/document_example_test.go) also
passes independently with `go test ./compose -run '^ExampleContainer_DocumentBlock$' -count=1`.
See the [composition guide](../compose/README.md#reflow-a-warning-in-a-document)
for service lifetimes and error handling.

### Consolidation after review

The [shared validation](../../pagelayout/content/finished_box.go) binds
each native payload to the immutable box that owns its geometry. A
[faulty executor](../../pagelayout/internal/warningtest/warning.go) keeps
both paragraph payloads but strips their bounds and gives each a height
of one pixel. The fitter rejects the entire trial, including any earlier
prefix. From the same input a valid warning needs 50 px, so a 16 px frame
has no candidate and a 50 px frame fits exactly. The fixed loader also
[rejects a resized image](../../pagelayout/content/resolve_box_test.go).

The [service tests](../compose/document_pagination_test.go) cover the
document session guard and a successful retry using only the generated
text service. The [span tests](../../pagelayout/plan_custom_test.go)
check forced breaks on the host and on an enclosing section for both bindings.

## Completion boundary

The stage is complete when one declaration can yield two independently
verified layouts, page search can defer the whole warning and reflow it at
the next width, and the winner paints twice after closure with no further
formatting. The fixed resolver and independent `BlockFlow` remain usable.

Leave splitting, repeated headers in document bindings, extraction of
nonempty HTML children, responsive secondary flows, page-dependent text,
general continuous-layout APIs, new page policies, PDF changes and scripting
for separate decisions. For a warning that spans frames, the
[structured content plan](STRUCTURED-CONTENT-PLAN.md) preserves the
selected prefix and reflows the remaining paragraphs. The [runnable Go
example](../compose/structure_example_test.go) uses `ResolveStructure`.
The responsive formatter described here still delivers one complete box.
