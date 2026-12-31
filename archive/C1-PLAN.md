# C1 — Format a labelled block using the measured content

**Implementation plan · all six steps complete.** The [experiment after B1.9](B1.9-PLAN.md#after-b19)
tested a third extension as an ordinary Go client. Given two prepared
blocks, the formatter can choose an arrangement from their measured
typography and make that decision again when the frame changes.
Try the [runnable example](../compose/README.md#arrange-a-label-and-description)
or read the [API assessment](#6-publish-the-example-and-assess-the-api).
The [C2 walkthrough](../../tyse/examples/extensions/README.md#compare-two-labels)
shows the separate implementation now available in TySE.

The decisive example uses **the same 360 px offer and the same description**.
“Requires” fits alongside the description. “Operating system” goes above
it. A width-only breakpoint such as the one in
[`AdaptiveColumns`](B1.5-PLAN.md#expected-arrangements) cannot distinguish
these two cases.

| Step | Result to review |
| --- | --- |
| [1. Controls](#1-establish-the-authored-controls) | Real child measurements and line layouts independent of the formatter |
| [2. Policy](#2-decide-between-a-row-and-a-stack) | A testable decision with explicit boundaries and intrinsic widths |
| [3. Formatter](#3-compose-the-two-prepared-blocks) | One client implementation using the public measurement and layout services |
| [4. Fit](#4-test-indivisible-fit-and-retry) | Whole-block selection, overflow, failure recovery and independent occurrences |
| [5. Document](#5-paginate-and-replay-a-wrapped-article) | The same formatter under ordinary wrappers, including a narrower retry and frozen delivery |
| [6. Review](#6-publish-the-example-and-assess-the-api) | A runnable Go example and evidence for the application integration decision |

## Boundaries

Keep the formatter, example adapter and tests in package `integration_test`
in [internal/integration](../internal/integration/). Use exported APIs,
including [compose](../compose/README.md#scoped-producers-and-formatters),
the existing public layout types and the document preparation and paint
adapters. The formatter itself should need only the two supplied
`compose.Content` values, its gap and the services of the current
callback. Keep marker interpretation, fixtures and tracing separate.

- **C1** tests the current Go contract. Use test-only Go files and the
  package guide. Start without production changes. If an operation
  proves impossible, isolate it in a small public-client test and
  record the missing capability before proposing any API change.
- **[C2](C2-PLAN.md)** measured the work of adding the extension to
  TySE. During C1, `labelled` belonged only to this fixture. C1 left
  TySE, publication input and PDF delivery unchanged.
- **C3** will use that evidence to review registration and invocation.
  Avoid designing a registry or argument schema during this exercise.

Both arrangements are indivisible. Keep top alignment, original order
and one independent decision per occurrence. Defer shared label widths
across a list, baseline alignment, generated labels, nested extension
calls, fragmented descriptions, Flexbox and scripting.

## Reference material

Use [`authoredPrefix`](../internal/integration/authored_arguments_test.go)
and close the body after this indented fragment.

```html
<div data-tyse="labelled" data-gap="12">
  <div class="label" style="font-weight:700"><p>Requires</p></div>
  <div class="description"><p>A working installation of Go and access to the application's configuration directory.</p></div>
</div>
```

The two arguments are the **inner divs** in source order. The first is
the label and the second is the description. Their classes are styling
hooks. Give them automatic widths, zero margins and edges, normal
whitespace, 20 px text and no hyphenation. Use the existing
[Gentium Plus fixture](../internal/integration/fixtures_test.go) with the
regular face from `opentype` and weight 700 from `tytui`. A separate
fixture adds ordinary ancestors and surrounding paragraphs.

### Direct measurements

[`TestLabelledControls`](../internal/integration/labelled_test.go) reproduced
the planning measurements with the pinned fonts. It calls
`LayoutService.Intrinsic` and `LayoutService.Layout` on the original
blocks without a formatter. All values are CSS pixels. One line takes
29.296875 px.

| Material | Weight | MinContent | MaxContent |
| --- | ---: | ---: | ---: |
| Requires | 700 | 76.640625 | 76.640625 |
| Requires | 400 | 71.357421875 | 71.357421875 |
| Operating system | 700 | 87.34375 | 152.6171875 |
| Original description | 400 | 112.12890625 | 681.982421875 |
| DocumentationConfiguration | 400 | 241.162109375 | 241.162109375 |

The last row supplies a separate one-word description to exercise the
description's minimum width. The measurements are specific to these
files and styles. No implementation may use these numbers to choose
the arrangement.

## Formatter policy

Let `W` be the width supplied for this request, `G` the gap, `L` the
label's measured maximum width and `D` the description's intrinsic
bounds. Measure both children with the same containing width `W`.
The label uses its natural width in a row. It may wrap in a stack.

```text
remaining = W - L - G
row       = L > 0 and 3*L <= W and remaining > 0 and remaining >= D.MinContent
```

Choose the stack otherwise. Equality at either limit admits the row.
The one-third rule is an initial typographic preference of this
formatter. It does not impose a new CSS rule. Height plays no part in
the decision. The fitter decides whether the complete result fits.

| Choice | Label width | Description width | Description origin | Result height |
| --- | ---: | ---: | --- | --- |
| Row | L | remaining | (L + G, 0) | Larger child height |
| Stack | W | W | (0, label height + G) | Both heights plus G |

The label starts at (0, 0). Both results have allocation width `W`.
Use the following [active-mode convention](B1.5-PLAN.md#intrinsic-measurement)
for `Intrinsic`. Each endpoint describes the content requirements of
the arrangement chosen for this request.

| Choice | Minimum | Maximum |
| --- | --- | --- |
| Row | `L + G + D.MinContent` | `L + G + D.MaxContent` |
| Stack | `max(label.MinContent, D.MinContent)` | `max(L, D.MaxContent)` |

The row reserves the label's whole natural width even at its minimum.
The one-third limit chooses the mode. It contributes no extra material
to the row. The stack's vertical gap contributes no width. These bounds
do not predict which mode a subsequent request will select or guarantee
physical fit.

**Measure and compose independently.** [`MeasureRequest.Width`](../compose/hooks.go)
supplies a containing width. `ComposeRequest.ContentWidth` supplies the
resolved content width of the host. They can differ under article
padding and borders. Use the same rule for equal inputs, measure afresh
in each callback and never save a mode, service or box for another trial.

### Expected trials

These predictions combine the rule with the direct child layouts above.
They are acceptance targets for the new formatter. Use a 12 px gap,
the original description and a bold label except where indicated.

| W | Label | Choice | Description width | Lines, label / description | Height |
| ---: | --- | --- | ---: | ---: | ---: |
| 360 | Requires | Row | 271.359375 | 1 / 3 | 87.890625 |
| 360 | Operating system | Stack | 360 | 1 / 2 | 99.890625 |
| 540 | Operating system | Row | 375.3828125 | 1 / 2 | 58.59375 |
| 220 | Requires, regular | Row | 136.642578125 | 1 / 6 | 175.78125 |
| 220 | Requires, bold | Stack | 220 | 1 / 4 | 158.484375 |
| 144 | Operating system | Stack | 144 | 2 / 6 | 246.375 |

At 360 px the unbound host also measures 87.890625 px high with
“Requires”. It places two full-width blocks one above the other.
Check actual positions, widths and lines. Height alone would accept
the wrong result. At 144 px the description must start at y = 70.59375 px,
after both lines of the label and the gap.

## Implementation sequence

### 1. Establish the authored controls

[`TestLabelledControls`](../internal/integration/labelled_test.go) shares
the two-block preparation and unbound host checks with the
[columns controls](../internal/integration/columns_test.go).

- [x] Load the [reference material](#reference-material) and variants
  through `observeAuthored`. Record the host and decline replacement.
  Plan the source, then prepare the whole document once per variant.
  Confirm one preflight, two authored groups and no generated group.
- [x] Extract the whole host and both child handles. Use the existing
  `authoredHost.arguments` checks for source, preparation, ordinal and
  whole-block identity. Check the original texts, resolved weight and
  selected faces. Collapsible indentation supplies no argument.
- [x] With an idle session and a borrowing `compose.NewLayoutService`,
  measure both children directly at the offers in the table. Lay out
  the label at its natural width and both children at the predicted
  track or stack widths. Record actual line texts, sizes, bounds and
  origins. Measure the unbound host independently at full width.
- [x] Include the one-word description at 320 px. It fits at full
  width but exceeds the 231.359375 px left beside the bold short label.
  Check the retained overflow on a direct layout at that smaller width.
  Repeating a control must leave the parent and both inputs whole.

**Exit check passed.** All four variants reproduced the [intrinsic
widths](#direct-measurements). Each used one preflight and two authored
paragraphs. The glyphs retained the expected Gentium Plus faces. All
three original handles produced the same complete layouts on retry.

The unbound host places both blocks at x = 0 and ignores `data-gap`.
The label starts at y = 0. These measurements give the ordinary HTML
reference for the [formatter trials](#expected-trials).

| Offer (px) | Label | Lines, label / description | Description y (px) | Host height (px) |
| ---: | --- | ---: | ---: | ---: |
| 360 | Requires or Operating system | 1 / 2 | 29.296875 | 87.890625 |
| 540 | Operating system | 1 / 2 | 29.296875 | 87.890625 |
| 220 | Requires, regular or bold | 1 / 4 | 29.296875 | 146.484375 |
| 144 | Operating system | 2 / 6 | 58.59375 | 234.375 |
| 320 | Requires, one-word description | 1 / 1 | 29.296875 | 58.59375 |

At 360 px the unbound description starts below “Requires” and takes
two lines. At 271.359375 px the same description alone takes three
lines, exactly the height of the whole unbound host. The test checks
the words on each line and the paragraph origins to distinguish these
layouts.

`DocumentationConfiguration` fits at 320 px. When offered 231.359375 px
it remains on one line and retains 241.162109375 px in both allocation
and content bounds. `layout.BoxFits` rejects the 9.802734375 px overflow.

The [baseline tests](#verification), full module tests and `go vet`
passed. The focused run of `TestLabelledControls` also passed with
`-race`.

### 2. Decide between a row and a stack

[`LabelledBlock`](../internal/integration/labelled_formatter_test.go)
validates the offer before child measurement. Given the two measured
bounds, `labelledOffer.decide` returns the arrangement, both child
widths and the intrinsic bounds for this request.
[`TestLabelledPolicy`](../internal/integration/labelled_policy_test.go)
exercises the decision independently of the HTML fixture.

- [x] Define a Go formatter value such as `LabelledBlock{Gap: 12}`.
  Give it one private calculation taking the current offer and the
  two measured bounds. Return the mode, both layout widths and the
  intrinsic bounds of that mode. Use the [policy above](#formatter-policy)
  for both callbacks in step 3.
- [x] Exercise each predicate independently. With the original description
  and bold “Requires”, the one-third boundary is 229.921875 px. With
  `DocumentationConfiguration`, the description boundary is
  329.802734375 px. Test immediately below, at and above each boundary
  using adjacent `float32` values. Include zero gap and a gap that
  leaves no horizontal room but permits a stack.
- [x] Check the two intrinsic endpoints independently, including a
  stacked case where different children determine the minimum and
  maximum. Use simple synthetic bounds for arithmetic tests as well
  as the measured inputs. Compute expectations independently of the
  formatter helper.
- [x] Keep widths finite and ordered. Use sufficiently precise comparisons
  at the cutoffs, round intrinsic bounds outward where needed and
  reject unrepresentable results. A zero containing width is valid for
  [intrinsic measurement](../compose/intrinsic.go). Require a positive
  content width for this formatter's layout. Reject negative or
  non-finite gaps before requesting child work.

**Exit check passed.** At 360 px the policy chose a row for bold
“Requires” and a stack for “Operating system”. At 220 px it chose a
row for regular “Requires” and a stack for bold “Requires”. With
70 px remaining, increasing only the description minimum from 70 px
to the next `float32` changed a row to a stack.

Both measured cutoffs admitted a row at equality and at the next
larger width. The immediately smaller width selected a stack. The
one-third rule first permits the bold “Requires” row at 229.921875 px.
Its intrinsic minimum of 200.76953125 px is the sum of the label's
natural width, the gap and the original description's minimum width.

The policy compares three times the label width in `float64`. It rounds
the remaining space down to an available `float32` and each complete
intrinsic sum up. This keeps even a tiny positive gap in the decision.
An unrepresentable row maximum returns `compose.ErrInvalidExtensionOutput`.
[Step 3](#3-compose-the-two-prepared-blocks) connects the decision to both
callbacks and checks the actual packed width.

All 28 policy subtests, the full module tests and `go vet` passed.
The controls and policy tests also passed with `-race`. A temporary
Go test outside the module compared row sums and available widths
against 320-bit arithmetic for 100,000 input triples. All agreed.

### 3. Compose the two prepared blocks

The [sample application](../internal/integration/labelled_binding_test.go)
checks each marker and declares a container. It shares gap parsing, child
validation and batch binding with the [columns example](../internal/integration/columns_binding_test.go).
The [formatter](../internal/integration/labelled_formatter_test.go) uses
the [scoped services](../compose/hooks.go) supplied by each callback.

- [x] Accept an observed `div` marked `labelled` with exactly two
  participating direct `div` children. Reuse the B1.5 gap convention
  of unsigned decimal whole CSS pixels exactly representable in
  `float32`, including zero. Keep marker checks separate from gap
  parsing. Report bad arity, mixed direct text, wrong child shapes
  and invalid gaps at the source. Check malformed second occurrences
  before publishing the batch.
- [x] Create a fresh `compose.NewContainer("labelled", label, body)`
  per occurrence using the original handles. Pair it with a
  `compose.FormatterBinding`. For caller-managed trials, open a
  `compose.Execution` with the borrowing document service and the
  collected bindings. Declaration performs no measurement or layout.
- [x] Implement `compose.IntrinsicFormatter` and `compose.ContainerFormatter`.
  Check arity and parameters in both callbacks. Call
  `r.Services.Intrinsic` once for each supplied item in order, at the
  width of this request. `Intrinsic` returns the calculated bounds
  without laying out a child. `Compose` calls `r.Services.Layout` once
  per child at the chosen width. Return errors with the original cause
  and the failing slot.
- [x] Pack the two intact boxes with `HBox` and `HSpace` or `VBox`
  and `VSpace`. Preserve the exact offered allocation and all descendant
  overflow. Follow the [columns allocation checks](../internal/integration/columns_formatter_test.go)
  when an unbreakable word widens a child. Never clip, silently resize
  the host, or declare a cut between the blocks.
- [x] In `TestLabelledFormatter`, compare each trial with the direct
  controls. Check child source coverage, line text, styles, local
  origins, gap and both intrinsic endpoints. Trace child requests
  inside **both** callbacks. The shared [layout trace](../internal/integration/columns_trials_test.go)
  records `Intrinsic` as well as `Layout` on the layout service.

**Exit check passed.** The [formatter trials](../internal/integration/labelled_trials_test.go)
reproduced all six [expected arrangements](#expected-trials) and two
one-word cases. Each ran in fresh executions with and without a prior
`Execution.Intrinsic`. Measurement made two child measurements and
no layouts. Composition measured both children again at the current
offer, then laid each out once at its chosen width. Each source kept
one preflight and two original paragraph preparations.

At 360 px the description beside “Requires” began at (88.640625, 0)
and occupied three lines. At 144 px it began at (0, 70.59375) below
both lines of “Operating system”. At 220 px the one-word description
retained its 241.162109375 px width inside the 220 px stack. Neither
arrangement declared a cut.

The [failure tests](../internal/integration/labelled_failures_test.go)
verified that invalid parameters fail before child work. A child
failure preserves the original cause, operation, slot and capability.
For a fractional Go gap that made `HBox` round a 400 px row one step
wider, composition returned `compose.ErrInvalidExtensionOutput` and
no box.

For [step 5](#5-paginate-and-replay-a-wrapped-article), retain the
exact host handle used to extract the pair. Looking up the same
source again gives a fresh scope. The tests compare source identities
across lookups and verify `BindInterior` on the original handle.

All four [step 3 tests](#verification), the full module tests and
`go vet` passed. A focused race run covered all labelled tests and
the columns declaration, gap, control, equal and adaptive tests.

### 4. Test indivisible fit and retry

[`TestLabelledFit`](../internal/integration/labelled_fit_test.go) uses the
same eight trials as step 3. [`TestLabelledIsolation`](../internal/integration/labelled_isolation_test.go)
checks independent occurrences and recovery. Both reuse the columns
[panel checks](../internal/integration/columns_fit_test.go) and
[failure checks](../internal/integration/columns_failures_test.go).

- [x] Use `compose.NewContainerContent` with zero edges for the
  standalone `Execution.Fill` tests. At each mode's exact height expect
  a complete selection with exhausted rest. Just below that height
  expect a valid selection with no progress and unchanged rest.
  Include a frame that could hold only the stacked label.
- [x] First retain a successful wide result for “Operating system”.
  Then offer 540 × 58 px. Retry the exact remainder
  at 360 × 100 px. The row should defer and the stack should fit.
  Compare against a fresh narrow trial, then repeat the wide offer
  with sufficient height. Verify the original wide result survives.
- [x] At 320 px the one-word description should force a stack even
  though the label satisfies the one-third limit. At 220 px that word
  exceeds the whole offer. Complete layout retains the overflow and
  `layout.BoxFits` rejects it. Finite fit consumes nothing.
- [x] Try two occurrences with independent gaps and capabilities in
  alternating order. Reject foreign handles and expired services.
  Check cancellation and a work limit below the measured successful
  cost. A failed operation yields no partial selection. A subsequent
  valid request still succeeds with the original inputs. Use
  `errors.Is` and `errors.As` to check the cause and the offending
  capability where the operation supplies one.

**Exit check passed.** Seven arrangements fit exactly at their measured
heights and deferred at the preceding `float32`. A frame tall enough
for just the stacked label always left both children pending. The
eighth case retained the 241.162109375 px word throughout the 220 px
wrapper. Even doubling its height left the exact input unconsumed.

| Frame (px) | “Operating system” result |
| --- | --- |
| 540 × 58.59375 | The complete row fit. The test retained its frozen output. |
| 540 × 58 | The row deferred with the original handle as its remainder. |
| 360 × 100 | Retrying that handle produced a 99.890625 px stack. Positions and glyphs matched a fresh execution. |
| 540 × 58.59375 | The repeated row and the retained first row both matched the original geometry and glyphs. |

Two occurrences of the same one-word example alternated at 330 px.
A 12 px gap gave a row and a 20 px gap gave a stack. The execution
rejected an unbound capability, a sibling's description, expired
services and a box from an earlier trial. Cancelling after the label
also returned no selection. The original inputs remained usable.

The wide fit consumed 36 work units in this run. Limits of 18 and 35
interrupted the formatter and the enclosing fit respectively. Both
failed without a selection and both retries at the measured cost
reproduced the row. The test measures that cost on each run.

The [step 4 tests](#verification), full module tests and `go vet` passed.
A focused race run also passed for all labelled tests and the columns
fit, failure, document retry and replay tests.

### 5. Paginate and replay a wrapped article

[`TestLabelledArticle` and `TestLabelledRetry`](../internal/integration/labelled_document_test.go)
combine the [B1.9 extraction](../internal/integration/wrapped_article_test.go)
and [width trials](../internal/integration/wrapped_article_layout_test.go)
with the existing [page search](../internal/integration/columns_search_test.go)
and [paint checks](../internal/integration/columns_delivery_proof_test.go).
The [delivery controls](../internal/integration/labelled_delivery_test.go)
derive page positions from the CSS and direct child layouts.

Place the “Operating system” host between ordinary paragraphs A and B
inside `main > article`. Give `main` 2 px padding and `article` 3 px
padding plus a 1 px border. Keep host and child edges zero. This removes
6 px per side from the receiver. Use fixed frames at (13, 23) on a
large enough page, for example with `loadColumnSheetsAtSize`.

- [x] Plan and prepare the original document once. Follow
  `Content.Items` and `Item.Content` from the residual root through the
  actual wrappers. Match the observed source. Extract the two whole
  arguments from that exact host. Call `Container.BindInterior(host)`.
  Install only that binding in `PaginationConfig.Interiors`. The
  original host supplies its CSS box. Omit the standalone wrapper.
- [x] Create a fresh formatter execution for document trials and pass
  it in `Containers`. Leave `ExecutionConfig.Services` empty. The
  parent fitter already reserves the session and lends the callback
  its child services. Verify measurement **during** composition under
  this reservation. Compare with the standalone result at the same
  content width.
- [x] Check the two different offers explicitly. With a containing
  width of 460 px, the expected measurement mode is a row. The
  resolved host width is 448 px, below the label threshold of
  457.8515625 px. Composition must stack. Trace the actual request
  widths and compare runs with and without prior intrinsic measurement.
- [x] Force the following page order using the test eligibility helper.
  Trace a rejected wide row and the selected narrow stack. Search
  may explore extra alternatives. Check the exact pending state,
  original source order and the selected host's interior.

| Receiver | Host width | Expected result |
| --- | ---: | --- |
| First page, 552 × 93 px | 540 | Opening edges and A fit. Adding the 58.59375 px row would require 93.890625 px. |
| Second page, 372 × 136 px | 360 | The 99.890625 px stack, B and closing edges require 135.1875 px. |

- [x] Use a tall first frame as a positive row control. Also try a
  continuation frame too short for the stack. It must leave the
  original host retryable. Keep the unbound article available for
  comparison. Confirm all dimensions against the actual selected
  fragments and record any difference from these predictions.
- [x] Close formatter execution before the preparation session. Keep
  borrowed fonts live. Replay the selected sequence twice with
  `Shipout` and `paint.WalkPage`. Compare A, label, description and B
  by group identity, text ranges, glyph positions, weight and page.
  Verify the wrapper edges, one occurrence of each paragraph per walk,
  no rejected row in the output and no new formatter or backend calls.

**Exit check passed.** All dimensions matched the predictions. At
460 px the fitter measured a row. After the wrapper insets, composition
measured both children again at 448 px and stacked them. With or
without prior measurement, the article occupied 170.484375 px. The
placements and glyphs matched standalone composition at 448 px.

The 552 × 93 px frame took just the opening edges and A, using
35.296875 px. A 372 × 99 px continuation returned `NoFit` and left
the checkpoint immediately before the original host. Retrying that
checkpoint in 372 × 136 px took the whole stack, B and the closing
edges in 135.1875 px. In a 552 × 220 px frame the complete article
used 129.1875 px with the row and 158.484375 px without the binding.

Page search independently rejected the 540 px row and selected the
360 px stack. After the execution and session closed, both shipouts
painted A once on page one and the bold label, regular description
and B once each on page two. The blue border opened on page one and
closed on page two. Both walks preserved the original groups, ranges,
fonts and glyph positions without calling the formatter or backend.

The [step 5 tests](#verification), full module tests, `go vet` and
full race run passed. After tightening the checks on the short frame
and preparation counts, both new tests also passed three consecutive
runs under the race detector.

### 6. Publish the example and assess the API

- [x] Add [`TestLabelledExample`](../internal/integration/labelled_example_test.go), following
  the [Go example convention](../internal/integration/columns_example_test.go).
  Show declaration, measurement, a same-width comparison and a
  changed-width retry. Log measured label width, description minimum,
  mode, allocations, origins and final height. Keep the example
  runnable without the TySE application.
- [x] Add a concise example to the [compose guide](../compose/README.md#arrange-a-label-and-description)
  and link it from [extension integration](EXTENSION-INTEGRATION.md#c1--arrange-a-label-and-description).
  Include the original HTML, font prerequisites, the rule and
  observed results. Explain why a taller row can still be the chosen
  arrangement and why an undersized frame defers the whole block.
- [x] Review the client code in three parts. Identify the formatter's
  actual typography policy, the host and argument adapter, and the
  infrastructure reused from the earlier examples. Record any copied
  validation, awkward service access, precision workarounds or reliance
  on fixture knowledge. Distinguish client code needed for C2 from test
  scaffolding such as traces and controlled page eligibility.
- [x] Run the [verification commands](#verification), check links and
  snippets, and record results and deviations under the relevant
  steps. Confirm the production dependency boundary. Keep temporary
  probes, generated output and font copies outside the module.

**Exit check passed.** The existing Go API sufficed. One preparation
served three markers in the example. The two 360 px offers produced
different arrangements. At 220 px, changing only the weight of
“Requires” switched a 175.78125 px row to a 158.484375 px stack.
The 540 × 58 px miss returned the exact input. At 360 × 100 px it
produced the same stack as direct composition. All five direct trials
matched the [predictions](#expected-trials).

#### What the Go client had to supply

1. **Typography policy.** [`LabelledBlock`](../internal/integration/labelled_formatter_test.go)
   owns the one-third preference, the description minimum check,
   the active arrangement's intrinsic bounds and the direction of
   the gap. It lays out each child once per composition. Both callbacks
   can use the same measurement helper through `MeasurementServices`.
   The formatter never needs the HTML, a font handle or the page height.

   Validating two items, a finite gap and the packed width repeats work
   from [columns](../internal/integration/columns_formatter_test.go).
   Unequal widths need extra care. The formatter compares the one-third
   limit in `float64`, rounds the remainder down and intrinsic sums up,
   then checks the actual `HBox` width. A fractional Go gap can still
   cause a one-step mismatch. [Step 3](#3-compose-the-two-prepared-blocks)
   records the explicit error. Keep these checks when adapting the code.

2. **Host and arguments.** [`declareLabelled`](../internal/integration/labelled_binding_test.go)
   checks the marker, assigns the label and description by position
   and pairs a fresh container with its formatter. The [columns adapter](../internal/integration/columns_binding_test.go)
   already parses the integer gap, checks two participating divs and
   binds a batch. Those checks include the source and preparation.
   `BindInterior` also needs the exact host used for extraction.
   The [article test](../internal/integration/labelled_document_test.go)
   knows the host's slot. TySE must find it by source using its existing
   [wrapper traversal](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/arguments.go).

3. **Shared infrastructure.** The example reuses preparation,
   [layout with visible overflow](../internal/integration/columns_formatter_test.go),
   finite fit, page search and paint inspection. The main setup trap
   is session ownership. Standalone `Fill` uses a separate panel and
   an execution borrowing a layout service. In document flow the HTML
   host supplies the box and the parent fitter supplies child services.
   Register only the formatter in that execution. The extra measurements
   printed by the example, pinned fonts, expected line breaks, request
   traces and forced page order are test controls. TySE needs none of
   them to choose an arrangement.

#### What remains for TySE

**Recommendation at the end of C1.** Put the formatter in
[TySE's internal extensions package](../../tyse/internal/extensions/README.md).
The Go example lives in test files. Use the existing document path and
keep the first application example to two ordinary divs.

- Teach [selection](../../tyse/internal/extensions/selection.go) and
  [marker resolution](../../tyse/internal/extensions/markers.go) the
  compiled name. Update CLI help. Reuse the [gap and child checks](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/declarations.go)
  while preserving the existing nesting rule for warnings in columns.
- [Stage the arguments](../../tyse/internal/extensions/admonition.go)
  as a formatter call. Before C2 only `columns` took that branch and
  [binding](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/binding.go) assigned
  `equalColumns` to every panel. Choose the callback per declaration,
  retain source locations for [forced breaks](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/errors.go)
  and keep the existing capability-based trial errors.
- Exercise an enabled, disabled and malformed occurrence, then a
  wrapped article with a width change through TySE. Compare manual
  and prepared publication inputs. Record which checks and dispatch
  decisions repeat across extensions.

**C3 should review registration with that evidence.** Can a single
definition associate a name with its call kind and callback? Which
argument checks are shared, and who declares permitted nesting?
Keep these questions separate from the proven measurement and layout
contract. C1 added no production API or TySE option.

#### Verification results

All [commands below](#verification) passed with Go 1.27.4 and
`GOWORK=off`. The focused runs covered all ten baseline tests and
eleven labelled tests. The full suite passed 206 top-level tests and
examples across three packages. `go vet` and the full race run passed.
The [dependency checks](../internal/integration/dependencies_test.go)
and `go list` confirmed that `compose` and `flow` remain independent of
TySE, the paginator, preparation and paint adapters, and PDF delivery.

The three updated documents passed local link, Go syntax and shell
syntax checks. The guide and this plan reproduce the fixture's HTML.
All five guide rows and the retry matched the verbose example output.
There were no changes to the planned scope.

## Verification

Run from the `tyse-api` root with the sibling checkouts in place.
Check the verbose output for the intended tests. A successful command
that matches no tests supplies no evidence.

**Baseline.** Both commands passed while drafting this plan using
Go 1.27.4. They cover four public API tests and six integration tests.

```sh
GOWORK=off go test -mod=readonly ./compose -run '^Test(ArrangementBinding|ArrangementExecution|ArrangementExecutionScope|IntrinsicExactScopesAndSourceSizing)$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(ColumnsControls|ColumnsExample|ColumnsDocumentExample|WrappedArticleHandles|WrappedArticleLayout|ProductionDependencies)$' -count=1 -v
```

**C1 tests.** Each command covers one step. The final example includes
both the same-width comparisons and the changed-width retry.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestLabelledControls$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestLabelledPolicy$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestLabelled(Declaration|Formatter.*)$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestLabelled(Fit|Isolation)$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestLabelled(Article|Retry)$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestLabelledExample$' -count=1 -v
```

**Final checks.** Compare imports with
[`TestProductionDependencies`](../internal/integration/dependencies_test.go).
The integration tests may depend on the preparation and paint adapters.
Neither production package should acquire an application dependency.

```sh
GOWORK=off go test -mod=readonly ./... -count=1 -v
GOWORK=off go vet -mod=readonly ./...
GOWORK=off go test -race -mod=readonly ./... -count=1 -timeout=900s
GOWORK=off go list -mod=readonly -deps ./compose ./flow
```
