# C2 — Integrate the labelled block into TySE

**Implementation plan · all six steps complete.** [C1](C1-PLAN.md#6-publish-the-example-and-assess-the-api)
showed that the Go extension API can arrange a label and description
from their measured widths. C2 added `labelled` as the third compiled
extension in [TySE](../../tyse/README.md). [Compare two labels](../../tyse/examples/extensions/README.md#compare-two-labels)
or see the [change inventory](#change-inventory) and
[recommendation for C3](#recommendation-for-c3).

**Acceptance example.** Enable `labelled` for one job. In a 360 px
frame “Requires” sits beside the description. Change only the label
to “Operating system” and it sits above the description. In a wrapped
article the same long label can start as a wide row, miss the available
height and move with its description to a narrower frame as a stack.
Both manual and verified publication inputs must produce that result.

| Step | Result to review |
| --- | --- |
| [1. Controls](#1-establish-the-tyse-controls) | Ordinary TySE output and independent glyph positions for the same material |
| [2. Formatter](#2-implement-the-measured-formatter) | A private Go callback with the C1 policy and real child services |
| [3. Selection and binding](#3-enable-one-complete-call) | One working opt-in call from job selection through the original host |
| [4. Document trials](#4-test-mixed-calls-and-frame-retry) | Correct dispatch in a mixed job, fresh decisions, retry and located errors |
| [5. Application output](#5-verify-rendering-publication-and-cli-behaviour) | Verified PDF geometry, equivalent inputs and safe failure at the public entry points |
| [6. Review](#6-publish-the-example-and-assess-the-integration) | A runnable TySE example and an inventory of work for C3 |

## Scope and ownership

- **`tyse`** owns the new implementation. Keep the formatter, marker
  interpretation, argument checks and callback selection in
  [`internal/extensions`](../../tyse/internal/extensions/README.md).
  The CLI and renderer already accept a list of names. Preserve their
  input, output and lifetime contracts.
- **`tyse-api`** supplies [`compose`](../compose/README.md#arrange-a-label-and-description)
  and the independent [C1 implementation](../internal/integration/labelled_formatter_test.go)
  in test files. Keep the standalone Go example runnable without TySE.
  Use its cases to check parity. Production code cannot import the
  example. Keep the dependency direction from TySE to `tyse-api`.
- **Engines.** Use the existing CSS sizing, preparation, fitting,
  pagination, paint and PDF paths. No new layout primitive, document
  format, template rule, font option or renderer hook is anticipated.
  If a public operation proves insufficient, isolate it in a small
  failing client case and record the precise missing capability here.
- **Later work.** Leave a registry, argument schemas, user-installed
  extensions and Starlark to subsequent decisions. Keep labels local
  to one occurrence. Shared tracks, baseline alignment, generated
  labels, nested calls involving `labelled`, fragmentation, Markdown
  conversion and output extensions are outside C2.

Unless a link says otherwise, implementation paths below are relative
to the sibling `tyse` module. The only C2 changes planned in `tyse-api`
are documentation and the record of results.

## Author contract

Use `--extension labelled` once, or include `"labelled"` once in
[`typeset.Options.Extensions`](../../tyse/internal/typeset/render.go).
The same selection applies to every participating occurrence in the
job. One invocation may also enable `admonition` and `columns`.

```html
<div data-tyse="labelled" data-gap="12">
  <div class="label" style="font-weight:700"><p>Requires</p></div>
  <div class="description"><p>A working installation of Go and access to the application's configuration directory.</p></div>
</div>
```

The host is a `div` in the main flow. Its first participating direct
`div` supplies the label and the second supplies the description.
Classes and weight are author styling. Each argument is a whole
prepared block. The example uses one paragraph per argument, but
there is no paragraph-count rule. Keep the existing restrictions on
[blocks and paths](../../tyse/internal/extensions/README.md#placement-and-visibility).

| Situation | Required behaviour |
| --- | --- |
| No names selected | Leave all markers inert, including malformed ones. Ordinary HTML/CSS layout applies. |
| A nonempty selection | Resolve every observed marker. A known, disabled name is a document error. Unused enabled names are allowed. |
| `data-gap` | Required unsigned decimal whole CSS pixels, exactly representable in `float32`. Accept zero. Reject signs, units, whitespace, fractions and loss of precision. |
| Ordinary ancestors | Follow the same static main-flow paths as B1.9. Keep the original host box and its CSS edges. |
| Participating children | Use source order after routing and suppression. Collapsed indentation is harmless. Reject extra visible direct text, wrong elements and missing or extra arguments. |
| Other calls | Siblings may mix freely. The only supported nesting remains an admonition in a direct slot of `columns`. A labelled host can neither contain nor be a nested call. |

A labelled block generates no text and contributes no paragraph prefix.
The formatter receives the two original `compose.Content` values, the
gap and the current callback services. It has no need for the marker,
CSS classes, font handles or a page number.

## Acceptance measurements

Use [`testcontent.Prefix` and `Fonts`](../../tyse/internal/testcontent/controls.go)
with the existing Gentium Plus [regular](../../opentype/testdata/fonts/GentiumPlus-R.ttf)
and [bold](../../tytui/demo/testdata/tables/fonts/GentiumPlus-Bold.ttf)
files. Map weight 700 to bold. Use 20 px text, zero margins and edges
on the two arguments, automatic widths, normal whitespace and
`hyphens:none`. One line takes 29.296875 CSS px. Keep these numbers
in tests and examples only.

### What changes with the selection

The following targets come from [C1](C1-PLAN.md#expected-trials).
The offer is the host's resolved **content width**. Positions are
relative to the host content origin. The label starts at (0, 0).
Use the original description and a 12 px gap throughout.

| Offer | Label and weight | Mode | Label width | Description width | Description origin | Height |
| ---: | --- | --- | ---: | ---: | --- | ---: |
| 360 | Requires 700 | Row | 76.640625 | 271.359375 | (88.640625, 0) | 87.890625 |
| 360 | Operating system 700 | Stack | 360 | 360 | (0, 41.296875) | 99.890625 |
| 540 | Operating system 700 | Row | 152.6171875 | 375.3828125 | (164.6171875, 0) | 58.59375 |
| 220 | Requires 400 | Row | 71.357421875 | 136.642578125 | (83.357421875, 0) | 175.78125 |
| 220 | Requires 700 | Stack | 220 | 220 | (0, 41.296875) | 158.484375 |

At 360 px the unbound “Requires” block and the enabled row are
**equally high**. In the unbound case the description starts at
(0, 29.296875). At 220 px the regular label leaves a narrow track
and the description takes six lines. The bold label triggers a stack
with four full-width description lines. Height alone cannot establish
the formatter's choice.

### What the current renderer already paints

[`TestExtensionLabelledControls`](../../tyse/internal/typeset/extension_labelled_controls_test.go)
reproduced the planning measurements **without selection**. For each
case the manual and prepared publication summaries and PDF bytes
agreed, both with the marker present and with just that attribute
removed. [Step 5](#5-verify-rendering-publication-and-cli-behaviour)
checked the enabled PDF geometry across both input modes.

| Input | Painted glyphs | Observation |
| --- | ---: | --- |
| Requires, 360 px | 81 | 8 bold glyphs and 73 regular glyphs |
| Operating system, 360 px | 88 | 15 bold glyphs and 73 regular glyphs |
| Requires, 220 px, weights 400 and 700 | 81 each | Both labels fit on one line. The four description lines start at glyphs 0, 22, 38 and 51 of the description. |
| Wrapped Operating system with A and B | 90 | Both the tall frame and the two-frame sheet below took one page |

The description contains 74 non-space characters but paints 73 glyphs.
Use an ordinary paragraph set at each target width as the reference.
The observed zero-based glyph indices at the starts of its lines were
`[0, 27, 51]` at 271.359375 px, `[0, 35]` at 360 px and `[0, 38]`
at 375.3828125 px. These distinguish different two-line layouts.
[`checkLines`](../../tyse/internal/typeset/extension_paint_test.go)
assumes one glyph per non-space character in its existing examples.
Use the shaped reference for this description.

### A whole block changes frames

Use the [C1 article](../internal/integration/labelled_document_test.go)
with the long label. Surround the host with paragraphs A and B in
`main > article`. Give `main` 2 px padding and `article` 3 px padding
and a 1 px solid blue border. Set A and B to `#315958`. The two
ancestors consume 6 px on each side.

Use a 900 × 720 px sheet and the existing [`controlPage`](../../tyse/internal/typeset/extension_fixture_test.go)
helper. Give one template two sequential `main` frames. This exercises
the width change in the real renderer without adding a template
eligibility option. It is **one PDF page**. C1's separate two-page
search remains an independent check of continuation across pages.

| Receiver in CSS px | Host width | Expected with `labelled` |
| --- | ---: | --- |
| Tall control at (13, 23), 552 × 220 | 540 | The entire article fits in 129.1875 px, including a 58.59375 px row. |
| First at (13, 23), 552 × 93 | 540 | Opening edges and A take 35.296875 px. Adding the row would require 93.890625 px. |
| Next at (13, 140), 372 × 136 | 360 | The 99.890625 px stack, B and closing edges take 135.1875 px. |

On the two-frame sheet the unbound control left A **and the label**
in the first frame. The description began the second frame. With the
formatter, expect A at (19, 29), the label at (19, 140), the
description at (19, 181.296875) and B at (19, 239.890625). These
are line box origins before PDF conversion.

## Implementation sequence

### 1. Establish the TySE controls

The [input builders](../../tyse/internal/testcontent/controls.go) supply
the HTML. The [PDF controls](../../tyse/internal/typeset/extension_labelled_controls_test.go)
keep their expected geometry separate. These checks must still pass
after the new name is enabled.

- [x] Run the [baseline](#baseline) and start the [change record](#record-for-c3).
  Read the actual call path from [`Render`](../../tyse/internal/typeset/render.go)
  through [`selectPages`](../../tyse/internal/typeset/pagination.go).
  Record the two existing callbacks and where TySE chooses them.
- [x] Add small shared input builders beside [the existing fixtures](../../tyse/internal/testcontent/controls.go).
  Reproduce the fragment above, allow label and weight changes and
  provide the wrapped article. Keep raw input construction separate
  from expected measurements. Extend [`unmarked`](../../tyse/internal/typeset/extension_fixture_test.go)
  to remove just this marker while preserving the gap, styles and text.
- [x] In `internal/typeset/extension_labelled_controls_test.go` add
  `TestExtensionLabelledControls`. Use `controlProject`, `controlInputs`
  and `renderPDF` to check the original and stripped inputs with an
  empty selection. Compare the summary and bytes across both input
  modes. Include the same-width cases, tall article and chained frames.
- [x] Build independent paragraph controls for the selected widths.
  A `div` with an explicit CSS width inside a wider integer frame can
  supply a fractional measure. Retain the actual lines, glyph IDs,
  faces, ink and positions using `inspectControl`. Follow the
  [authored warning comparison](../../tyse/internal/typeset/extension_paint_test.go)
  for translating glyphs. Derive line starts from baseline changes
  and check the measured cases above. Keep the pinned fonts alive
  through inspection.

**Exit check passed.** The four bare cases and both article cases
matched the independent paragraph controls. At all seven description
widths the same 73 glyphs appeared in order. The tests retain the
line starts and compare every glyph's face, size, ink and translated
position. No check depends on whether TySE recognizes the name.

On the tall sheet the label began at (19, 58.296875), the description
at (19, 87.59375) and B at (19, 146.1875). On the chained sheet the
label stayed in the first frame. The description moved to (19, 140)
and B to (19, 198.59375). The article painted four border rectangles
in the tall frame and three in each of the chained frames.

All 26 [baseline checks](#baseline), the focused controls, TySE's
full test suite and `go vet` passed. The new test also passed under
the race detector. `go list -deps ./cmd/tyse` confirmed that neither
`internal/testcontent` nor `internal/testproject` enters the command.

### 2. Implement the measured formatter

The private [`labelledBlock`](../../tyse/internal/extensions/labelled.go)
stores only the gap. It implements `compose.IntrinsicFormatter` and
`compose.ContainerFormatter` independently of marker selection.

- [x] Adapt the [C1 decision and callbacks](../internal/integration/labelled_formatter_test.go).
  Before any child work, require two items and check that the gap
  and width are finite and nonnegative. Measurement accepts zero
  width. Composition requires a positive width. Let `L` be the
  label's maximum, `D` the description's intrinsic bounds, `G` the
  gap and `W` the current offer.

  ```text
  remaining = W - L - G
  row = L > 0 and 3*L <= W and remaining > 0 and remaining >= D.MinContent
  ```

- [x] Measure both children at `MeasureRequest.Width` in `Intrinsic`
  and again at `ComposeRequest.ContentWidth` in `Compose`. Use the
  same helper accepting `compose.MeasurementServices`. Report the
  [active arrangement's bounds](C1-PLAN.md#formatter-policy). For a
  row add `L + G` to each description endpoint. For a stack take the
  larger child value at each endpoint. Keep the one-third threshold
  out of the reported minimum.
- [x] Lay out each original child once per composition. Pack a row
  with `HSpace` and `HBox` or a stack with `VSpace` and `VBox`.
  Share the existing [columns](../../tyse/internal/extensions/columns.go)
  operation that preserves a wider child inside the assigned width.
  Keep the policies distinct in the two callers of [`layoutPair`](../../tyse/internal/extensions/pair.go).
  Preserve overflow in the bounds, check the final allocation width
  and declare no internal breaks.
- [x] Preserve C1's comparison in `float64`, inward rounding of the
  remainder and outward rounding of the intrinsic sums. Keep errors
  inspectable with `errors.Is` and include the failing child index.
  Cover [equality and adjacent widths](../internal/integration/labelled_policy_test.go),
  zero gap, invalid requests, invalid bounds and the
  [400 px packing discrepancy](../internal/integration/labelled_failures_test.go).
  The fractional gap in that last test is a Go input only.
- [x] Add `TestExtensionLabelledPolicy` and `TestExtensionLabelledFormatter`
  in [`labelled_test.go`](../../tyse/internal/extensions/labelled_test.go). Use ordinary prepared
  children, a local container and a test execution borrowing a
  `LayoutService` for direct trials. The existing [`prepareControl`](../../tyse/internal/extensions/admonition_fit_test.go)
  can prepare two **unmarked** divs. Compare the five measured cases
  with and without a preceding intrinsic call. Check a wrapping label
  at 144 px and the [one-word overflow](C1-PLAN.md#4-test-indivisible-fit-and-retry)
  at 220 px. Close the execution and service before session cleanup.

**Exit check passed.** All five [measured cases](#what-changes-with-the-selection)
matched C1's intrinsic widths, placements and heights with and without
a preceding measurement. Each composition measured the two original
inputs again at the current width and laid each out once. At 144 px
the label wrapped to two lines and the description began at (0, 70.59375).
At 220 px the one-word description retained its 241.162109375 px width
inside a 220 px allocation. `BoxFits` rejected the overflow.

The policy tests cover both cutoffs, rounding, invalid inputs and
child errors. The fractional gap produced a 400.00003 px row at a
400 px offer. The formatter returned `ErrInvalidExtensionOutput` and
no box. All three columns tests passed. At the end of step 2 the CLI
still offered only `admonition` and `columns`.

TySE's full test suite and `go vet` passed. The extensions package
also passed under the race detector. The C1 labelled tests and the
production dependency check passed in `tyse-api`.

### 3. Enable one complete call

Introduce the name and its working document path together. An
accepted `labelled` occurrence must never reach the warning producer
or silently fall back to equal columns. Keep explicit decisions in
the existing application package so C3 can assess their cost.

- [x] Extend [`selection.go`](../../tyse/internal/extensions/selection.go)
  with the third compiled name of kind `formatter`, membership,
  definition validation, exact option handling and ordered diagnostics.
  Keep selections immutable per job. Update the [CLI help](../../tyse/internal/cli/cli.go)
  and [Go option comment](../../tyse/internal/typeset/render.go).
  Continue accepting one exact name per flag in any order.
- [x] In [`markers.go`](../../tyse/internal/extensions/markers.go)
  resolve the enabled name, require a `div` and reuse the strict
  [gap parser](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/declarations.go).
  Give the parser a shared name. Require two participating direct
  divs for `labelled`. Keep the existing source-order diagnostics for
  marked children. Reject calls inside a labelled host and labelled
  calls inside another extension, including indirect nesting.
  Preserve both warning slots in columns.
- [x] Reuse [`Declarations.extract`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/arguments.go).
  Match the full source and the actual normalized parent. Check both
  arguments before production. Preserve the exact host and whole
  handles from that traversal. Leave the special child substitution
  in `columns` alone. A labelled call has a zero extension parent and
  adds no prefix, even under ordinary wrappers.
- [x] In [`produceWarnings`](../../tyse/internal/extensions/admonition.go)
  stage both formatter kinds with their original host and ordered
  inputs. Only the warning calls the producer. Keep the original batch
  indices until all substitutions succeed. In [`stageBindings`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/binding.go)
  choose `equalColumns` or `labelledBlock` from the declaration.
  Reject an unexpected name explicitly. For each formatter occurrence
  call `NewContainer` and `BindInterior` and record its capability and
  source together.
- [x] Open a single formatter execution per document with just the
  formatter bindings. The original host supplies the box. The parent
  fitter supplies child services. Keep the standalone panel and
  borrowing service from step 2 out of this path. Publish only a
  complete batch. Close the execution before the preparation session
  as `selectPages` does today, including on failure.
- [x] Extend [`SetupError`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/errors.go)
  to locate forced breaks inside either indivisible formatter.
  Retain `Bindings.TrialError` for exact capability failures. Check
  `TestExtensionLabelledSelection`, `TestExtensionLabelledMarkers`
  and `TestExtensionLabelledBindings` alongside existing selection,
  declaration, nesting and help tests. Let the [preparation helpers](../../tyse/internal/extensions/admonition_fit_test.go)
  accept an explicit selection while preserving the original two-name
  fixtures. Include a successful 360 px fit through `Declarations.Bind`.

Exercise the following cases at the earliest applicable phase. Put a
valid call before an invalid one to detect partial publication.

| Phase | Cases to cover |
| --- | --- |
| Selection | One, two and all three names in different orders, repeated name, wrong kind in a compiled definition, unused name, independent jobs |
| Declaration | Zero and missing gaps, `1px`, `1.5`, `16777217`, wrong host, wrong arity, wrong child element, marked descendants in both nesting directions |
| Extraction | Collapsed indentation, suppressed and routed siblings, surviving text, two ordinary divs without classes, a multi-paragraph description, a foreign preparation |
| Binding | One container per host, no generated heading, exact child order and no fallback to equal tracks |

**Exit check passed.** The [bound document](../../tyse/internal/extensions/labelled_binding_test.go)
matched the direct trial. At 360 px the fitted host kept its source
and contained one indivisible row. “Requires” took 76.640625 px,
the gap took 12 px and the description took 271.359375 px.
The row was 87.890625 px high. The document fitter also reported
the expected intrinsic range of 200.76953125–770.623046875 px.

A manual CLI check with the same input produced one page and 81
glyphs. Enabling all three names in either of two orders gave the
same PDF bytes as enabling only `labelled`. With no selection the
bytes matched the unmarked control. Enabling only `columns` located
the disabled marker at `div[1]@data-tyse` and wrote no PDF.

TySE's full suite and `go vet` passed. The extensions package and
the focused renderer and CLI tests also passed under the race
detector. The production dependency checks found no new dependency
on the paginator, typography adapter or PDF adapter in `internal/extensions`.

### 4. Test mixed calls and frame retry

Use `internal/extensions` tests to inspect the actual declarations,
trial boxes and selected fragments before comparing rendered pages.
Keep instrumented callbacks local to tests, as in the
[bindings tests](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/binding_test.go).

- [x] In [`TestExtensionLabelledDispatch`](../../tyse/internal/extensions/labelled_dispatch_test.go)
  put a columns panel between two labelled blocks in one article.
  Give the panel a direct admonition. Expect three document interiors
  and three distinct formatter capabilities. The warning contributes one heading and
  stays inside its panel. Reverse option order and check source order,
  child identity, generated groups and capability ownership again.
- [x] Check independent decisions for [identical text with two gaps](../internal/integration/labelled_isolation_test.go).
  At 330 px, bold “Requires” with “DocumentationConfiguration” fits
  in a row at gap 12 and stacks at gap 20. The columns panel still
  uses equal tracks. Test the labelled siblings separately if the
  warning needs a wider frame.
- [x] In [`TestExtensionLabelledRetry`](../../tyse/internal/extensions/labelled_retry_test.go)
  use the long label in the [wrapped article](#a-whole-block-changes-frames).
  Measure at 460 px, then fit at that same outer width. The 12 px total inset
  leaves 448 px, below the 457.8515625 px row threshold. Verify
  both children are measured again at 448 px and the stack matches
  a fresh fit. Check one layout per child per successful composition.
- [x] Trace real pagination with the tall control and the chained
  receivers. Identify the rejected 540 px row and the selected
  360 px stack by capability, offer and finished box. Allow additional
  search trials. Confirm the first fragment contains only A, the next
  contains the original host with one whole interior followed by B,
  and the document is exhausted. For an explicit retry use separate
  page attempts with a 372 × 99 px miss before the 372 × 136 px
  success. Check `NoFit` and reuse the exact pending state before
  the host, as in [C1](../internal/integration/labelled_document_test.go).
  Use the test catalog for separate attempts. Keep the end-to-end
  renderer test on the two-frame sheet.
- [x] In [`TestExtensionLabelledErrors`](../../tyse/internal/extensions/labelled_dispatch_test.go)
  make a second occurrence fail after the first binds. Verify the
  source path, child index where available, wrapped cause and operation.
  Inject a child failure
  through a test callback to check `TrialError` maps the exact
  capability. A wide gap can cause stacking and is a poor substitute
  for a callback failure. Verify expired services, no partial result
  and a successful subsequent job. Keep cancellation distinguishable.

**Exit check passed.** The 330 px article held all three hosts together.
The first label sat beside its description, the middle panel used two
159 px tracks with one warning heading, and the final label stacked
above the same text. Reversing the option order and registering the
callbacks in reverse source order preserved all three assignments.

At 460 px the initial measurement chose a row. The fitter measured both
arguments again at 448 px and produced the same 99.890625 px stack as
a fresh fit. The tall and chained receivers matched the [predicted
extents](#a-whole-block-changes-frames). The chained search rejected
the 540 px row, left only A in the first frame and selected the whole
360 px stack followed by B in the second. In the separate page trials,
the 99 px miss preserved the checkpoint immediately before the host.
Retrying that exact state at 136 px exhausted the document.

Both binding and composition failures identified the second host and
its description. Failed trials released their services and returned
no partial layout. Cancellation remained distinguishable, and a fresh
job laid out both occurrences.

TySE's full suite and `go vet` passed. The extensions package passed
under the race detector. The three new tests passed five repeated
runs with shuffling enabled. The five corresponding C1 tests for
the article, retry, child errors, fit and isolation also passed.

### 5. Verify rendering, publication and CLI behaviour

Use TySE's normal entry points with local temporary inputs. Keep the
[manual and project fixtures](../../tyse/internal/typeset/extension_fixture_test.go)
equivalent. Run the enabled cases without replacing the paginator or
injecting test formatters.

- [x] In [`extension_labelled_pdf_test.go`](../../tyse/internal/typeset/extension_labelled_pdf_test.go) add
  `TestExtensionLabelledPDF`. Check both 360 px cases, the tall
  article and the chained frames. Compare the summary and PDF bytes
  between input modes for the same selection. Use [`inspectControl`](../../tyse/internal/typeset/extension_controls_test.go)
  to compare original glyphs, fonts, ink, line starts and translated
  positions against step 1. Check the 12 px gap changes direction.
  In the chain, only the opening fragment paints the top article
  border and only the closing fragment paints the bottom. Side borders
  remain visible on both. No glyph from the rejected row can appear.
- [x] Check PDF coordinates with [`baselineBP` and `nearBP`](../../tyse/internal/typeset/extension_paint_test.go).
  Convert CSS pixels to big points once. At 20 px the font size is
  15 bp. Allow the writer's existing precision. Keep the expected
  CSS geometry independent of the selected boxes. The article has
  no background, so compare just the border fills.
- [x] Add `TestExtensionLabelledPublication` using the
  [ordered stylesheet approach](../../tyse/internal/typeset/extension_article_project_test.go)
  with the [two-face control project](../../tyse/internal/typeset/extension_fixture_test.go).
  At 220 px remove the inline weight on “Requires” and let two
  equally specific rules set the label to 400 and 700. Keep the
  text size at 20 px in both runs. Reverse the rules' order in the
  descriptor and in the equivalent manual cascade. Refresh the
  fixture inventory. Verify that the winning face changes the mode
  and line count as predicted. Compare equivalent runs within each
  order. Leave the version 1 descriptor and font selection unchanged.
- [x] In `TestExtensionLabelledCLI` exercise `cli.Run` with manual
  and publication input, `--extension labelled` alone and a mixed
  selection in different orders. Match the bytes from `typeset.Render`
  using the existing [CLI checks](../../tyse/internal/typeset/extension_pdf_test.go).
  Check nil selection, disabled markers and usage failures separately.
  Extend the [job isolation tests](../../tyse/internal/typeset/extension_isolation_test.go)
  with different gaps or selections in concurrent jobs.
- [x] In [`TestExtensionLabelledFailure`](../../tyse/internal/typeset/extension_labelled_failure_test.go)
  use [`jobFailure`](../../tyse/internal/typeset/extension_failure_test.go)
  and the [CLI failure helpers](../../tyse/internal/cli/extension_test.go)
  for representative failures below. Check the first offending
  occurrence and preserve the error chain. In project mode check
  the generation on post-load failures. Failed renders return no
  bytes and a zero summary. A failed file job leaves an absent
  destination absent and an existing destination unchanged.

| Input | Expected diagnostic | CLI status |
| --- | --- | ---: |
| Duplicate, padded, comma-separated or unknown option | `ExtensionSelectionError` with request index before reading inputs | 2 |
| Only `columns` selected on a labelled host | `declare`, host path, `data-tyse` and enablement hint | 1 |
| Invalid gap on a second occurrence | `declare`, second host, `data-gap` and parse cause | 1 |
| Visible direct text between children | Normalized argument mismatch at extraction | 1 |
| Unsupported mixed content within the second div | Binding failure with child location, as in [columns](../../tyse/internal/typeset/extension_render_test.go) | 1 |
| Forced break before the description inside the host | `validate`, host and slot 1, underlying unsupported fit | 1 |
| Only a 360 × 99 px receiver for the bare long label | No feasible whole placement, incomplete pagination | 1 |

**Exit check passed.** Equivalent manual and verified publication
inputs produced identical summaries and PDF bytes. The two 360 px
cases matched the [paragraph controls](../../tyse/internal/typeset/extension_labelled_controls_test.go)
for every glyph, face, size, colour and position. Both article layouts
painted 90 glyphs on one page. The tall article painted four border
rectangles. The chain painted three in each frame, with only A in
the first frame. The label started at (19, 140), the description at
(19, 181.296875) and B at (19, 239.890625) in CSS pixels. The
description's second line started at glyph 38 in the row and 35 in
the stack.

At 220 px, reversing the stylesheets changed the winning weight from
700 to 400. The four-line, full-width description became six lines
beside the label at 136.642578125 px. The CLI matched `Render` for
the inert and enabled controls, the chain and both flag orders in a
mixed document. Six concurrent jobs preserved the three expected
placements at 330 px with a 12 px gap, a 20 px gap or no selection.

All failure cases above produced the expected diagnostics. Usage
errors preceded input access. Processing errors in project mode
retained the generation. The [destination checks](../../tyse/internal/typeset/extension_publication_test.go)
found no partial files or changes to existing output.

All 18 focused tests, TySE's full test suite and `go vet` passed.
The six new tests and the existing concurrent isolation test also
passed under the race detector.

### 6. Publish the example and assess the integration

- [x] Add [`examples/extensions/labelled.html`](../../tyse/examples/extensions/labelled.html) and a short walkthrough
  in the [TySE examples](../../tyse/examples/extensions/README.md).
  Show both labels with the same description in a 360 px content
  area. One option is 132 px of padding on each side inside the
  existing [624 px receiver](../../tyse/examples/extensions/pages.html).
  The [example CSS](../../tyse/examples/extensions/content.css) already
  uses `.label` for a 16 px caption with a bottom margin. Omit that
  class or style the new example explicitly to keep the 20 px
  comparison. Leave the other examples intact.
- [x] Document a run with and without the flag. Use the existing
  two-face mapping and a temporary output directory. Explain the
  width rule, required gap, indivisibility, supported nesting and
  how a different font can change the decision. Build and run the
  example. Check both layouts in the resulting PDFs.
- [x] Update the [application guide](../../tyse/README.md),
  [command guide](../../tyse/cmd/tyse/README.md),
  [design](../../tyse/doc/DESIGN.md#authoring-policy-and-execution-lifetime)
  and affected package guides for [extensions](../../tyse/internal/extensions/README.md),
  [typeset](../../tyse/internal/typeset/README.md) and
  [CLI](../../tyse/internal/cli/README.md). Check comments and diagnostics
  that still assume two names. Keep examples intentionally using a
  subset. Update [extension integration](EXTENSION-INTEGRATION.md#c2--enable-labelled-blocks-in-tyse)
  and the [compose guide](../compose/README.md#arrange-a-label-and-description)
  to distinguish the C1 client from the shipped C2 implementation.
- [x] Run the [final checks](#final-checks), verify links and snippets,
  and fill in the [record for C3](#record-for-c3). Note any change in
  a prediction, its cause and the test that now protects it. Keep
  generated files, binaries and font copies outside the modules.

**Example results.** The [standalone walkthrough](../../tyse/examples/extensions/README.md#compare-two-labels)
uses 132 px of padding on either side of `main`. The two entries
have the same description, a 12 px gap and 20 px Gentium Plus text.
The `.term` rule sets the label's weight and colour without taking
the existing caption style. Both runs painted the same 204 glyphs
on one 540 × 390 bp page, including the guide heading.

| Selection | Label | Description offset in CSS px | Line starts by glyph index |
| --- | --- | --- | --- |
| None | Either | (0, 29.296875) | 0, 35 |
| `labelled` | Requires | (88.640625, 0) | 0, 27, 51 |
| `labelled` | Operating system | (0, 41.296875) | 0, 35 |

The offsets are relative to the label. Visual inspection and the
PDF glyph coordinates agreed with the [independent controls](#what-the-current-renderer-already-paints).
The first entry kept the same total height. Only the line positions
and wrapping revealed the row. The second gained exactly 12 px.
The verified project produced the same bytes as the manual command
for each selection. No layout prediction changed.

**Exit check passed.** The walkthrough ran from the TySE root in a
fresh temporary directory. The `cli.Run` and `typeset.Render` guide
variants also reproduced the enabled result. The [inventory](#change-inventory)
separates the layout algorithm from the work of adding a compiled name.

With Go 1.27.4 and `GOWORK=off`, TySE built successfully. All 104
top-level tests and examples, `go vet` and the full race suite passed.
The race run took 1,058 seconds for `internal/typeset`. The eleven
C1 tests and `TestProductionDependencies` passed in `tyse-api`.
The local links, shell syntax and Go snippet syntax passed review.

Using the [original counting convention](API-REFACTORING.md#import-graph-before-extraction),
`go list -deps` found 28 packages reachable from `internal/extensions`
and 122 from `cmd/tyse`, unchanged from [B1.8](API-REFACTORING.md#tyse-application-dependencies).
The command reaches the paginator, typography and PDF through the
renderer. It excludes the test helpers. The extensions package reaches
`compose` and `pagelayout/content` without those renderer dependencies.
`compose` and `flow` reach 27 packages each and remain independent
of TySE and of each other.

## Record for C3

### Starting point before enabling the third name

Step 1 changed only test inputs, PDF checks and this plan. At the end
of step 2 the third callback existed in TySE, but only the direct tests
bound it. The following describes the application before step 3.

1. [`Render`](../../tyse/internal/typeset/render.go) calls
   `renderDocument`. [`loadInputs`](../../tyse/internal/typeset/inputs.go)
   calls [`extensions.Select`](../../tyse/internal/extensions/selection.go)
   before opening inputs. In `renderLoaded`, `Selection.Load` observes
   participating markers only for a nonempty selection. After planning,
   [`Observations.Declare`](../../tyse/internal/extensions/markers.go)
   resolves the calls before font preparation.
2. [`selectPages`](../../tyse/internal/typeset/pagination.go) prepares
   the original document with any heading prefixes. For a nonempty
   batch, `Declarations.Bind` first extracts all whole arguments.
   [`Declarations.produce`](../../tyse/internal/extensions/admonition.go)
   supplies `composeAdmonition` to `produceWarnings`. Only `columns`
   bypasses this producer and stages its inputs for formatting.
3. [`stageBindings`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/binding.go) retains
   the completed warning interiors and assigns [`equalColumns`](../../tyse/internal/extensions/columns.go)
   to every remaining panel. `selectPages` installs the interiors and executor,
   paginates, then closes the bindings before the session. `renderLoaded`
   ships the frozen pages to PDF.

### Change inventory

Production code changed in nine files in `internal/extensions`
and in the CLI help text. Three files implement the layout work.
Six handle selection, declaration, production, binding and errors.
The public API, engines, renderer, publication format and PDF adapter
needed no functional changes.

**Typography in step 2.** [`labelled.go`](../../tyse/internal/extensions/labelled.go)
adds `Intrinsic` and `Compose`. Both call `plan`, which uses `offer`
to check the request, measures the children and calls `decide`.
The one-third test, inward rounding in `remaining` and outward sums
in `labelledRowWidth` stay local to this policy.
[`equalColumns.Compose`](../../tyse/internal/extensions/columns.go)
now delegates its child loop to [`layoutPair`](../../tyse/internal/extensions/pair.go).
That helper knows the two assigned widths and preserves each issued
box. It knows neither marker names nor how the widths were chosen.
The [direct trials](../../tyse/internal/extensions/labelled_test.go)
use a test-owned execution.

**Where a fourth name would go today.** For another formatter with
the same two ordinary arguments, count each place that explicitly
mentions the name or its own selection field. There are eleven,
excluding the formatter implementation, tests and comments.

| Count | Place | What C2 added | Checks |
| ---: | --- | --- | --- |
| 2 | [`selection.go`](../../tyse/internal/extensions/selection.go) | Define `labelledName` and list the name and kind in `Select`. | [Order and invalid definitions](../../tyse/internal/extensions/selection_test.go) |
| 3 | `selection.go` | Store a field in `Selection`, read it in `Enabled` and set it in `selectFrom`. | [Independent selections](../../tyse/internal/extensions/selection_test.go) |
| 1 | `selection.go` | Include the name in `isPairFormatter`. | [Formatter bindings](../../tyse/internal/extensions/labelled_binding_test.go) |
| 2 | [`markers.go`](../../tyse/internal/extensions/markers.go) | Recognize the name in `resolve` before checking enablement. Choose the `div` host and gap parser in a second switch. | [Host, parameters and nesting](../../tyse/internal/extensions/labelled_markers_test.go) |
| 1 | [`declarations.go`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/declarations.go) | Require ordinary direct divs in `collectChildren`. Marked children get separate checks in source order. | [Wrong children](../../tyse/internal/extensions/labelled_markers_test.go) |
| 1 | [`binding.go`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/binding.go) | Construct `labelledBlock` with this occurrence's gap in `stageBindings`. | [Mixed calls and located errors](../../tyse/internal/extensions/labelled_dispatch_test.go) |
| 1 | [`cli.go`](../../tyse/internal/cli/cli.go) | List the name separately in the `Run` flag help. | [Help and usage](../../tyse/internal/cli/extension_test.go) |

**Four decisions already shared.** Four callers consult the same
`isPairFormatter` predicate. Another member of this family would
inherit all four behaviours. A formatter taking three blocks would
still need the formatter kind, staging and error handling.

| Caller | Decision |
| --- | --- |
| `checkedNames` | The compiled definition must have kind `formatter`. |
| `collectChildren` | Exactly two participating blocks are required. |
| [`produceWarnings`](../../tyse/internal/extensions/admonition.go) | Stage the original `host` and ordered inputs for formatting. Only an admonition enters production. |
| [`SetupError`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/errors.go) | A forced break inside either indivisible host identifies its slot in the [renderer diagnostic](../../tyse/internal/typeset/extension_render_test.go). |

Both formatters use the renamed `formatterGap` parser. Unexpected
names fail in production and binding. `bindingError` reports the
original slot and path for either formatter. The special handling
in [`Declarations.extract`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/arguments.go)
still applies only to `columns`. A direct warning receives the exact
handle from its panel. A labelled block never substitutes a warning.
`bindingPlan.open`, `Bindings.TrialError` and `selectPages` stayed unchanged.

### Tests, example and documentation

Fifteen top-level TySE tests focus on `labelled`. Eight cover
the extension package, six cover the renderer and one covers CLI usage.
The [test inputs](../../tyse/internal/testcontent/controls.go) and
[paragraph controls](../../tyse/internal/typeset/extension_labelled_controls_test.go)
stay outside production. Existing tests also cover the original pair
of extensions and the shared failure paths.

**Evidence from step 4.** Only tests changed in TySE. The mixed
article uses one compiled definition for both labelled calls, but
each occurrence needs its own gap, prepared arguments, capability
and source. A failure from another capability named `labelled` kept
its original error. The retry tests also show why each composition
must use its current width even when an earlier measurement succeeded.

**Evidence from step 5.** Only tests changed in TySE. The stylesheet
order test changed the arrangement through ordinary font selection.
The [concurrent jobs](../../tyse/internal/typeset/extension_isolation_test.go)
used the same input paths for enabled and inert runs. Both results
retained their own placements. These cases support keeping the job's
selection and the measured layout of each occurrence separate from
any shared definition of a formatter.

**Author and developer guides.** The [new HTML](../../tyse/examples/extensions/labelled.html)
uses the original template, CSS and font mapping. The [step 6 guides](#6-publish-the-example-and-assess-the-integration)
and [publication guide](../../tyse/doc/PREPARED-PROJECT.md#enable-extensions-for-a-job)
show how to opt in. Changes to [CLI package comments](../../tyse/internal/cli/doc.go),
[renderer comments](../../tyse/internal/typeset/doc.go) and
[`Options.Extensions`](../../tyse/internal/typeset/render.go) describe
the three names. The [C1 example](../internal/integration/labelled_example_test.go)
continues to run without importing TySE.

### Recommendation for C3

Start with **one private, ordered set of compiled definitions in
`tyse/internal/extensions`**. Try it with the three existing calls.
The first useful test is whether the CLI help, selection diagnostics
and marker lookup can all derive the same names in the same order.
Keep the enabled subset local to each job. Preserve the difference
between an unknown marker and a known but disabled one.

Then let each definition supply its call kind, argument checks and
the function that creates its callback. Reuse the gap parser and the
two-block check where they apply. Keep nesting explicit. A warning
is valid in either column slot and invalid in either labelled slot.
Deriving permission from arity would silently broaden the language.

The definition can be shared. The source, gap, resolved styles,
prepared handles and capability belong to one occurrence. The row
or stack decision belongs to one trial. Use the mixed article,
narrower retry and concurrent jobs above to catch accidental sharing.
Keep C3 inside TySE until another client demonstrates a need for a
public registration API.

## Verification

Run from the named module root with the sibling checkouts in place.
Use `-v` to check that each filter actually ran the intended tests.
Keep temporary controls, PDFs and font copies in temporary directories.

### Baseline

These commands passed during planning with Go 1.27.4. The first
ran eleven labelled tests and the production dependency check.
The other two ran eight extension tests and six renderer and CLI
tests in TySE. All 26 passed again at the start of step 1. The
[ordinary-output controls](#what-the-current-renderer-already-paints)
now run under normal test discovery.

**`tyse-api`**

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(Labelled.*|ProductionDependencies)$' -count=1 -v
```

**`tyse`**

```sh
GOWORK=off go test -mod=readonly ./internal/extensions -run '^TestExtension(Selection|Markers|WrappedNesting|Columns.*|Bindings|BindingsSiblings)$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/typeset ./internal/cli -run '^TestExtension(RenderSelection|WrappedRender|WrappedPublication|CLIHelp|CLIUsage|WrappedCLI)$' -count=1 -v
```

### Focused checks during implementation

All commands here run in `tyse`. The labelled test names are targets
for the corresponding steps. Rerun earlier steps as the application
path opens up.

```sh
# 1. Ordinary controls
GOWORK=off go test -mod=readonly ./internal/typeset -run '^TestExtensionLabelledControls$' -count=1 -v

# 2. Callback policy, real services and shared layout helper
GOWORK=off go test -mod=readonly ./internal/extensions -run '^TestExtension(Labelled(Policy|Formatter)|Columns.*)$' -count=1 -v

# 3. Selection through binding, including the original extensions
GOWORK=off go test -mod=readonly ./internal/extensions -run '^TestExtension(Labelled(Selection|Markers|Bindings)|Selection|Markers.*|Prefixes|Arguments.*|Wrapped.*|Bindings.*|Admonition.*)$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/typeset ./internal/cli -run '^TestExtension(RenderSelection|RenderErrors|CLIHelp|CLIUsage)$' -count=1 -v

# 4. Trial dispatch, continued content and recovery
GOWORK=off go test -mod=readonly ./internal/extensions -run '^TestExtensionLabelled(Dispatch|Retry|Errors)$' -count=1 -v

# 5. PDF, equivalent inputs, CLI and job isolation
GOWORK=off go test -mod=readonly ./internal/typeset ./internal/cli -run '^TestExtension(Labelled.*|Isolation.*|Wrapped.*)$' -count=1 -v
```

### Final checks

Run the following in **`tyse`**. Allow extra time for the race
detector. [B1.9](B1.9-PLAN.md#10-review-and-publish-the-contract)
measured 844 seconds for `internal/typeset` before the C2 cases.

```sh
GOWORK=off go build -mod=readonly ./...
GOWORK=off go test -mod=readonly ./... -count=1 -v
GOWORK=off go vet -mod=readonly ./...
GOWORK=off go test -race -mod=readonly ./... -count=1 -timeout=1800s
GOWORK=off go list -mod=readonly -deps ./internal/extensions
GOWORK=off go list -mod=readonly -deps ./cmd/tyse
```

In **`tyse-api`**, rerun its baseline and check the production packages.

```sh
GOWORK=off go list -mod=readonly -deps ./compose ./flow
```

Compare the lists with the planning baseline. The application
extension package uses `compose` and `pagelayout/content`. The
paginator, typography preparation and PDF adapters enter through
the renderer. Keep test helpers out of the command, and keep TySE
out of both API packages. Record the observed results below the
corresponding steps as implementation proceeds.
