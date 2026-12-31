# Implementing extension calls with named content slots

**All seven implementation stages and the
[consolidation stage](#8-consolidate-the-design-proofs) are complete.** The
[extension call design](EXT-CALL-DESIGN.md) supports both use cases
through one binding service. An independent Go typesetter supplies its
own markup and callbacks. A Go application can also supply a trusted
Starlark formatter to arrange the same prepared children.

| Stage | Change | Evidence needed to proceed |
| --- | --- | --- |
| [1](#1-bind-role-names-to-positions) | Add `tyse-api/signature`. | One declaration binds several child counts without document state. |
| [2](#2-declare-occurrences-before-preparation) | Add the declaration half of `tyse-api/extensions`. | Source errors are located before preparation and prefixes are ready for a single pass. |
| [3](#3-bind-the-prepared-document) | Move extraction, production and binding into the service. | All arguments are checked before production and failures leave no partial bindings. |
| [4](#4-prove-the-public-go-api) | Use the service from the independent book client. | A separate Go module needs only public operations. |
| [5](#5-switch-tyse-to-the-service) | Switch TySE and remove the private runner's duplicate work. | Renderer, CLI and publication behaviour survive the move. |
| [6](#6-implement-the-starlark-formatter-bridge) | Implement `Module.BlockFormatter()` and `r.args`. | Multiple signatures work through one adapter and existing scripts still pass. |
| [7](#7-prove-scripted-layout-on-authored-content) | Run preselected scripts through the public service. | Native and scripted layouts agree on real prepared content across retries. |
| [8](#8-consolidate-the-design-proofs) | Check the limits of the five proofs. | Each glossary rule is tested independently, incompatible slots fail, different formatters share a document and a later span can fail without page delivery. |

The private TySE runner served as the reference through stage 4. TySE
now uses the same service as the independent client. The bridge can be
tested independently of TySE. Keep each module buildable at every stage.

**Scope.** The application already knows which definition to use. Tests
supply trusted script bytes and a diagnostic filename directly to the
runtime. Leave discovery, installation, CLI changes and script loading
policy for later. Keep the official Go list empty and the three showcases
in API tests. This work adds no value parameter system, scripted producers
or new layout kinds. HTML and CSS carry authored text and style.

## 1. Bind role names to positions

Before moving code, record the three module revisions and ordinary test
results using the [verification commands](#verification). Keep the test
and subtest names, skips and failures. As tests move, record their
successors and the assertions they preserve. The private
[runner tests and their successors](#stage-5-results) inspect
several intermediate states that a final page alone cannot verify.

- [x] Implement the [signature rules](EXT-CALL-DESIGN.md#the-signature)
  in a package that imports only the standard library. Copy and validate
  declarations in `signature.New`. Support `One`, `Optional`, `OneOrMore`
  and `ZeroOrMore`. Reject empty declarations, invalid or duplicate names,
  and any optional or repeated role outside the last position.
- [x] Implement `Spec.Bind(count)`, `Slots.Count()` and `Slots.Range(name)`.
  Keep the mapping immutable. Report a missing role or the first surplus
  position so the service can attach a source location. A range records
  positions only. It must never retain inputs from a layout trial.
- [x] Turn the design's heading and entries example into a Go example.
  Bind four children, then two, then reject a lone heading. Test exact
  coverage in source order, negative counts, absent optional roles, empty
  tails, unknown names and reuse of the first mapping after another bind.

**Exit check.** `go test ./signature` passes independently. The package
knows nothing about source nodes, prepared blocks or script values.
`compose` and `flow` retain their existing imports and request types.

### Stage 1 results

The [implementation](../signature/signature.go) shares an immutable
name index between bindings. Only the end of the last role depends on
the input count. A missing input produces an `*ArityError` with its role
and slot. A surplus input reports the first extra slot. An optional or
zero-or-more role alone can bind zero inputs. Stage 2 applies the
nonempty host rule to authored arrangements.

The [executable example](../signature/example_test.go) and
[package tests](../signature/signature_test.go) passed with Go 1.27.4,
including a focused race run and a separate offline module containing
only `signature` and a minimal `go.mod`. Statement coverage was 100%.
The direct imports of `compose` and `flow` matched the baseline.

| Module before stage 1 | Revision | Tests | Subtests | Examples |
| --- | --- | ---: | ---: | ---: |
| `tyse-api` | `ba21b001fbb8` | 215 | 477 | 13 |
| `tyse` | `8a55cd2a7d34` | 65 | 235 | 4 |
| `tyse-starlark` | `5f89cfde706e` | 98 | 103 | 6 |

All three ordinary suites and `go vet` passed with `GOWORK=off`. The
baseline JSON logs and a sorted inventory of package, test name and
outcome were saved outside the checkouts. All 1,216 named cases passed,
including the typography fixtures. The three package-level skips in
TySE were packages without tests. After stage 1, the API suite and
`go vet` passed again. Every prior API case kept its name and outcome.
The new package added six tests, 20 subtests and one example.

## 2. Declare occurrences before preparation

Create `tyse-api/extensions` alongside the working TySE implementation.
Use small local test callbacks. Keep the application-specific probes in
TySE and avoid importing its internal packages.

- [x] Define the [formatter factory](EXT-CALL-DESIGN.md#the-service-and-the-formatter-factory)
  and a way to supply an existing Go producer with its optional prefix.
  Accept observations tied to one document, in source order, with the
  host reference, selected definition and any application-supplied
  attribute location. The application resolves names and parses its
  attributes. The service validates the kind, callbacks and permitted
  direct producer relationship. Allow the application to submit each
  observation as it resolves it so an earlier structural error takes
  precedence over a later name error. Publish only the completed batch.
- [x] Extract the reusable checks from `markers.go`, `definitions.go` and
  `declarations.go` following the [responsibility split](EXT-CALL-DESIGN.md#module-boundaries).
  Check document identity, main-flow membership, duplicate hosts, ordinary
  wrappers and nesting. Use source identities for ancestry. Collect
  participating direct elements, excluding suppressed and routed ones.
  Reject an empty authored arrangement even for a sole `ZeroOrMore` role.
  Call `spec.Bind` with the filtered count and retain the source references
  beside the ranges. Defer `NewFormatter` until all producers succeed.
- [x] Return the complete `Declarations` or an error. Support `Empty` and
  `Prefixes` for the caller's single preparation pass. Preserve the parent
  of a nested prefix and keep generated text outside the authored slots.
  Introduce source-aware errors with operation, name, host, optional
  attribute or slot and the original cause. Carry preparation errors back
  to the right occurrence even for two identical prefixes.

**Exit check.** Exercise two hosts of one definition with different
counts, a foreign load of identical HTML, invalid nesting and a malformed
later host. Verify that declaration failure yields no prefixes, producer
calls or formatter instances. An authored empty paragraph counts as one.
Visible text between elements still needs the checks in stage 3.

### Stage 2 results

The [public declaration service](../extensions/README.md) accepts an
ordered list of host references qualified by the document's source ID.
`Observations.Declare` asks the application to resolve one host at a time.
The [example](../extensions/example_test.go) uses the same factory for
two sections. Only `Signature` runs during declaration. The stored
child references and slot ranges remain private for stage 3.

| Existing TySE coverage | Corresponding public service checks |
| --- | --- |
| Marker load scope and wrapped hosts | [Declaration tests](../extensions/declarations_test.go) reject foreign loads, forged references, duplicate or reversed hosts, excluded sources and illegal nesting. They check filtered counts, shared wrappers, cancellation and source-order failures. |
| Definition and argument checks | The same tests reject missing or conflicting callbacks, invalid signatures and empty arrangements. A bad later occurrence discards earlier prefixes and preserves the underlying arity error. |
| Generated headings | [Prefix tests](../extensions/prefix_test.go) verify the original parent, copied requests and separate occurrences. A real preparation pass fails at the second identical prefix, preserves the cause and source attribute, then succeeds on retry. |

All 732 prior API cases retained their names and outcomes. The full
ordinary API suite passed with 231 tests, 518 subtests and 15 examples.
`go vet` passed, as did a focused race run on `./extensions`. The new
package had 93.3% statement coverage. Its production dependencies exclude
TySE, Starlark, concrete typography and PDF code. The private runner and
its tests remained in place for comparison at this stage.

## 3. Bind the prepared document

Implement `Declarations.Bind(ctx, snapshot, session, fitter)` using the
existing [native contracts](../compose/hooks.go). Port the private tests
for each operation as it moves. Keep intermediate state private.

| Current TySE code | Work in `tyse-api/extensions` | Cases to exercise |
| --- | --- | --- |
| `arguments.go` | Walk ordinary parents from the residual root. Extract each whole child once per bind. Check preparation, tree, source, ordinal and count for **all** occurrences before running a producer. | Foreign load, anonymous text, inline or missing children, nested child identity and failure in a later wrapper. |
| `production.go` | Run Go producers once per bind. Use `ProduceInterior` for document hosts and `ProduceSequenceChild` for permitted direct children. Replace the exact parent slot, preserving prefix and keeps. | A later producer fails or is cancelled. Close temporary execution and services, leave the session usable and retry. |
| `binding.go` | After production, create a container for each formatter host and call `NewFormatter(slots)`. Bind the exact host and final children. Register callbacks by capability. Return interiors in source order, an optional executor and `Close`. | Swapped, raw or partial children, unsupported mixed content in a later binding, empty job and producer-only job. |
| `errors.go` and `Bindings.TrialError` | Locate setup errors by ancestry and trial failures by the exact capability. Preserve `errors.Is` and `errors.As` across wrapping and cleanup. | Forced break inside a slot, repeated names and a failure in the second formatter after registration order changes. |

Keep [native admission checks](../compose/interior.go) in place. The
formatter borrows the parent fitter's services during each call. It must
never reserve the document session a second time. Return no partial
bindings on error. Test that a failed trial can be retried on a live
binding and that closing the binding leaves the caller's session open.

**Exit check.** Run the new package tests and the existing API integration
suite. Compare with the original argument and probe tests while
both implementations are available. See the [mapping](#stage-5-results).
Verify the order of extraction, producer calls and construction with counters.
Cover cancellation and expiry under the race detector in the new package.

### Stage 3 results

[`Declarations.Bind`](../extensions/binding.go) now checks the session
and snapshot, extracts all arguments, runs Go producers and returns the
document interiors and optional formatter execution. A child producer
keeps its parent's original slot. Each factory gets the ranges saved
during declaration. The service admits **all** interiors before calling
the first constructor. A bad later interior therefore leaves the
constructor count at zero.

| Private runner coverage | Corresponding public service checks |
| --- | --- |
| Argument identity, wrapped extraction, partial batches and `TestProbeArguments` | [Argument tests](../extensions/arguments_test.go) check shared wrapper paths, foreign loads and preparations, changed prefixes, ambiguous and missing blocks, and rejection before production. [Produced slots](../extensions/production_test.go) checks the exact handles, capabilities and original positions. |
| `TestProbeBatch` and `TestProbeUnprefixedGroup` | [Production tests](../extensions/production_test.go) exercise a last-slot failure and cancellation, invocation expiry and a fresh bind on the same session. A heading stays with its first paragraph. [Binding tests](../extensions/binding_test.go) also fit an unprefixed three-block group. |
| `TestProbeBindings` | The same tests reject swapped, raw and partially consumed slots, a late mixed subtree and invalid callbacks. Empty and producer-only batches have no executor. Reversing registration still locates the second of two identically named formatters. A trial can succeed after a failure on the same bindings. |
| `TestProbeDispatch` and pagination setup | [Formatter tests](../extensions/binding_test.go) measure and fit at multiple widths with the parent session, check callback expiry and close the execution before the session. A real pagination setup rejects a forced break inside a nested sequence and identifies the enclosing formatter and slot. |

With `GOWORK=off`, the ordinary API suite passed with 246 tests, 536
subtests and 15 examples. All 764 prior cases kept their names and
outcomes. Stage 3 added 15 tests and 18 subtests. The 76 named cases in
`tyse/internal/extensions` also matched the baseline. No cases were
skipped. API `go vet` and `go test -race -mod=readonly -count=1 -timeout=5m ./extensions`
passed. The service had 91.8% statement coverage.

The service's production dependencies and the direct imports of
`compose` and `flow` are unchanged. At this stage TySE still used the
private runner. The [binding guide](../extensions/README.md#bind-the-prepared-document)
shows the lifecycle exercised by the independent client in stage 4.

## 4. Prove the public Go API

- [x] Extend the [independent client](../internal/integration/independent_client_test.go)
  in its temporary `example.org/book` module. Exercise its
  [inset formatter and chapter producer](../internal/integration/testdata/book/book.go)
  through the public service. Keep the client's HTML recognition, inset
  parsing, fonts and page choices. Replace its manual child extraction,
  execution setup and staging on this path. Preserve the existing
  low-level `compose` checks as independent controls.
- [x] Verify actual positions, width changes, refusal of a partial stack
  and the chapter keep. Add a second occurrence and locate a bad child
  by host and slot. Check that the client test harness requires the new
  tests to run and checks imports of the public service.
- [x] Extend the [dependency test](../internal/integration/dependencies_test.go)
  with separate allowed imports for the two new packages. Permit the
  service to use `signature`, `compose` and the content and layout
  contracts. Keep TySE, Starlark, concrete typography and PDF code out
  of both packages. Preserve the existing checks on `compose` and `flow`.

**Exit check.** Run `TestIndependentClient` and `TestProductionDependencies`
with `GOWORK=off`. Confirm the client can use the service without TySE,
private imports or a copied runner. Resolve missing public operations
here before switching the application.

### Stage 4 results

The [independent client](../internal/integration/README.md#run-the-independent-go-client)
now uses the public service from `example.org/book`. The client still
interprets its three-paragraph sections and `data-inset` values. It
selects the font, shaper and frames. The service supplies the checked
paragraphs, runs the chapter producer and binds the inset formatters.
The [direct compose controls](../internal/integration/testdata/book/controls_test.go)
retain the original extraction and execution code in a separate test file.

| [Client checks](../internal/integration/testdata/book/book_test.go) | Observed result |
| --- | --- |
| `TestInset` and `TestServiceInset` | Both paths agree with the plain text's intrinsic widths plus the inset. They preserve paragraph identities, widths and positions. A 300 × 60 px frame accepts no partial stack. A retry at 120 × 120 px fits all three paragraphs. |
| `TestRepeatedInset` and `TestInsetRetry` | Two occurrences at 152 px produced heights of 117.1875 and 87.890625 px for 12 and 4 px insets. A separate 120 px inset failed in a 120 px frame. The error identified its host and the same binding succeeded at 300 px. |
| `TestMalformedInset`, `TestSectionMarkup` and `TestBadInsetChild` | Declaration rejects malformed attributes or section markup. An inline middle paragraph in the second section fails extraction at slot 1. The error preserves its native cause. The batch returns no bindings and the session stays open. |
| `TestChapterOpening` and `TestServiceChapterOpening` | The keep changes frame counts from `[1 2 0]` to `[0 2 1]`. Both paths preserve the original texts after session closure. |

Both exit tests passed with `GOWORK=off`. The client harness verifies all
nine tests and four subtests, the public imports and the absence of TySE
and private client imports. A separate offline run omitting the control
file passed all seven service tests, both subtests and `go vet`.
The dependency test now checks the standard-library boundary of
`signature`, the four permitted external imports of `extensions` and the
production dependency trees of both packages. The existing `compose`,
`flow` and CSS checks still pass.

The ordinary API suite passed with 246 tests, 538 subtests and 15 examples.
All 797 prior cases kept their names and outcomes. The two additions are
dependency subtests. The client runs inside `TestIndependentClient` and
its cases are counted separately. No checks were skipped. API `go vet`
passed. This stage required no public API changes. TySE retained its
private runner through this stage.

## 5. Switch TySE to the service

- [x] Retain the official definitions, job selection, marker observation
  and application diagnostics in [TySE](../../tyse/internal/extensions/README.md).
  Preserve the empty-selection path and any existing box resolver.
  Resolve observations after planning and before font work. Preserve
  source-order errors when a bad early occurrence precedes a later
  unknown marker.
- [x] Adapt the private [test probes](../../tyse/internal/testcontent/probe.go).
  `stamp` remains a Go producer. Give `steps` a nonempty repeated role
  and keep its parsed offset in its Go factory. Preserve its ability to
  implement composition alone. Keep both out of the shipped command.
- [x] Connect [rendering](../../tyse/internal/typeset/render.go) and
  [pagination](../../tyse/internal/typeset/pagination.go) to the public
  declarations and bindings. The renderer prepares once, passes interiors
  and executor to pagination, closes the bindings before its session
  and publishes only after successful cleanup.
- [x] Match each private assertion to its new home. Keep marker, selection,
  diagnostics, capture, isolation, cleanup and publication tests in TySE.
  Remove the superseded extraction, staging, binding and error mapping
  code and corresponding private tests in the same change. Update links
  to retired files and the two modules' architecture and package guides.

**Exit check.** Compare TySE's ordinary and private-probe runs with the
baseline. Check selected glyph positions, manual and project inputs,
error causes and locations, unchanged destinations on failure, and
the absence of extensions in official help. Reuse the
[existing PDF controls](../../tyse/doc/PDF-TEST-PLAN.md) for publication.
Check `go list -deps ./cmd/tyse` in TySE for test fixtures and Starlark.
Neither should appear. If a mismatch remains, keep the old runner active
until there is a failing regression test and a fix in the owning module.

### Stage 5 results

The [TySE adapter](../../tyse/internal/extensions/markers.go) keeps
selection, marker observation and application diagnostics. It preserves
the existing box resolver. The [renderer](../../tyse/internal/typeset/render.go)
plans the document before declaration and prepares fonts afterwards.
[Pagination](../../tyse/internal/typeset/pagination.go) uses the public
declarations and bindings. It prepares once, closes bindings before the
session and withholds all pages if either close fails.

Two existing nesting tests failed on the first migration attempt. A bad
tag or missing attribute hid an illegal nested call. The resolver now
returns [`AttributeError`](../extensions/errors.go) for malformed attributes
of known definitions. [`TestDeclarationErrorOrder`](../extensions/declarations_test.go)
checks that lookup errors win first, nesting errors come next and a
permitted child preserves its attribute and original cause. TySE also
checks an empty `steps` occurrence before a later unknown marker.

The following table maps the eight retired private tests and their 19
subtests to the checks in the owning packages.

| Former test in `tyse/internal/extensions` | Successor and assertions |
| --- | --- |
| `TestExtensionArgumentsRejectPartialBatch`, `TestExtensionWrappedLateFailure` | [`TestExtractBeforeProduction`](../extensions/arguments_test.go) checks split ancestors, anonymous and trailing text, inline and collapsed children, the last source and slot, zero producer calls and a live session. |
| `TestProbeArgumentIdentity` | [`TestArgumentIdentity`, `TestWrappedExtraction` and `TestBindPreparation`](../extensions/arguments_test.go) check foreign loads and preparations, corrupt definitions and slots, cancellation, retry, shared indexes and ambiguous sources. |
| `TestProbeArguments` | [`TestProducedSlots`](../extensions/production_test.go) checks excluded siblings, parent and ordinal, original handles, generated headings, distinct capabilities, source order and expiry. [`TestPrefixes`](../extensions/prefix_test.go) and [TySE marker tests](../../tyse/internal/extensions/markers_test.go) check shared wrappers, parents and routing. |
| `TestProbeBatch` | [`TestProducerRetry`](../extensions/production_test.go), `TestExtractBeforeProduction` and [`TestLateBindingFailure`](../extensions/binding_test.go) check cancellation and typed failures at the last slot, no partial results, callback order and a fresh bind on the same session. |
| `TestProbeBindings` | [`TestWholeSlots`](../extensions/production_test.go) rejects raw, swapped and partial children. [`TestNoFormatter`, `TestInvalidFormatter` and `TestTrialError`](../extensions/binding_test.go) cover empty and producer-only jobs, cancelled opening, missing and duplicate registrations, reversed order, foreign capabilities, omitted or repeated content and retry. |
| `TestProbeUnprefixedGroup` | [`TestUnprefixedGroup`](../extensions/binding_test.go) fits an unprefixed three-paragraph producer in the middle of a three-slot formatter. |
| `TestProbeDispatch` | [`TestFormatterDispatch` and `TestTrialError`](../extensions/binding_test.go) check distinct producers, construction after production, intrinsic measurement, whole items, repeated widths, expiry, failure recovery and closing before session release. [TySE PDF tests](../../tyse/internal/typeset/probe_pdf_test.go) exercise the composition-only formatter with real fonts. |

[`TestProbeDefinitions`](../../tyse/internal/extensions/definitions_test.go)
stays in TySE with the selection and marker tests. Capture, cleanup,
isolation, CLI and publication tests remain in the application. The
[showcase coverage inventory](../SHOWCASE-COVERAGE.md) links to the
current tests.

**Verification.** With `GOWORK=off`, the ordinary TySE run passed 57
tests, 218 subtests and four examples. Relative to the 304-case baseline,
27 cases moved to API coverage and two marker subtests were added.
The three package skips were packages without tests. The project alias
test chooses a font from a map, so its filename can differ across runs.
Repeated checks covered direct paths, hard links and symlinks for all
three fonts.

All 90 renderer probe cases matched the baseline with `-pdf-parity`.
They checked selected glyphs against plain HTML, manual and project
capture, causes and locations, cleanup and unchanged destinations on
failure. The built command's help omits `--extension`. Its production
dependencies include the API service and exclude test fixtures and
Starlark. The official definition list remains empty.

All 799 prior API cases and the four new declaration-order cases passed.
Both modules passed `go vet`. Focused race checks passed for the API
service, TySE selection and markers, and renderer isolation and cleanup.

## 6. Implement the Starlark formatter bridge

Work in `tyse-starlark`. Keep the existing
[`TwoBlockFormatter()`](../../tyse-starlark/formatter.go) entry point,
gap validation, request attributes and scripts unchanged.

- [x] Add the four `blocks` constructors to the
  [environment](../../tyse-starlark/environment.go). Have
  `Module.BlockFormatter()` read a frozen `inputs` tuple and check that
  `intrinsic` and `compose_box` are callable. Reject malformed descriptors
  and Starlark keywords used as role names.
  Delegate role and count rules to `signature`. Keep the role order and
  cardinalities so a single repeated item still appears as a tuple.
- [x] Implement `extensions.FormatterFactory`. The service binds the count
  once. `NewFormatter(slots)` retains the frozen module and mapping for
  that occurrence. Share the existing measurement, layout and result
  conversion code. Keep `r.params.gap` exclusive to the existing adapter.
- [x] On every call validate the item count, open a fresh
  [scope](../../tyse-starlark/internal/formatter/scope.go) and build a
  read-only `r.args` over the same handles as `r.items`. Cover single
  handles, absent optionals (`None`), empty tuples and actual empty
  blocks. Expire the view and service methods on every exit. Retained
  tuples cannot give a later invocation access to earlier handles.
- [x] Use the caller's context and a fresh thread for each script call.
  Configure a positive `MaxSteps` before evaluation. Test how the new
  factory enforces a finite budget when given a module with the
  [runtime's unlimited zero setting](../../tyse-starlark/runtime.go).
  Preserve existing runtime defaults, native work limits, the first
  service failure, the Go cause and the script traceback.

**Exit check.** Run the old and new formatter suites together. Test
missing exports, invalid declarations, unknown roles, forbidden layout
during measurement, foreign handles, cancellation, exhaustion, bad widths
and omitted, duplicated or stale results. Share one frozen module across
concurrent independent executions under the race detector.

### Stage 6 results

[`Module.BlockFormatter()`](../../tyse-starlark/blocks.go) returns an
`extensions.FormatterFactory`. The [role declarations](../../tyse-starlark/internal/formatter/blocks.go)
use the shared signature rules and the Starlark parser's attribute syntax.
Each formatter keeps the slots supplied by its caller. The two entry
points share [callback execution](../../tyse-starlark/formatter.go).
The named entry point requires a positive `Config.MaxSteps` before
`Runtime.Eval` and rejects a module evaluated without a limit. The runtime
default and `TwoBlockFormatter()` behaviour are unchanged.

The [declaration and request tests](../../tyse-starlark/blocks_test.go)
check all four role forms and both views of the handles. The
[execution tests](../../tyse-starlark/blocks_execution_test.go) distinguish
an absent note from an empty paragraph that still requires layout.
They reject omitted, duplicated and stale results, check that saved
methods and handles expire on success and failure, and recover native
causes and script tracebacks. Two concurrent executions share one frozen
module with different input counts and widths.

The ordinary and race suites in `tyse-starlark` passed the same 233
named cases with no skips, including the typography fixtures. All 207
baseline names and outcomes were preserved. The bridge added 12 tests
and 14 subtests. `go vet` passed in `tyse-starlark`, as did the ordinary
API tests for `signature`, `extensions` and `compose`. These checks bind
the factory directly. Stage 7 exercises it through the public
service on authored HTML.

## 7. Prove scripted layout on authored content

Keep the integration tests in `tyse-starlark`, which already depends on
`tyse-api`. Use the real public service with a test application that
selects the factory directly. No TySE dependency is needed.

- [x] Run the [glossary script](EXT-CALL-DESIGN.md#the-starlark-bridge)
  unchanged with styled HTML. Compare intrinsic bounds, exact host width,
  row or stack placement and selected glyph positions against an
  independent native reference. Compose before measuring, alternate wide,
  narrow and wide offers, and inspect retained output after cleanup.
- [x] Supply a second script with a repeated role and two hosts of
  different lengths. Exercise an optional note in a further signature.
  Include a checked Go producer child. Assert that the named and ordered
  views identify the same inputs and the prefix appears exactly once.
  Changing the signature must require no new adapter or HTML parser.
- [x] Fail a later host during declaration, extraction and a layout trial
  in separate cases. Check the stage, source and underlying cause. Withhold
  the failed batch or page candidate. Add an executable example and
  document the new and compatibility entry points.

**Exit check.** Record the results against all five
[design proofs](EXT-CALL-DESIGN.md#what-would-demonstrate-the-design).
Run the final checks below. Stop at an explicitly supplied factory.

### Stage 7 results

The [stage 7 tests](../../tyse-starlark/authored_test.go) use the same
factory for every `section` in each document. They use `Observations.Declare`,
`PrepareWithPrefixes` and `Declarations.Bind` before making page attempts.
The [executable example](../../tyse-starlark/example_blocks_test.go)
shows the same service with a small line fitter that needs no font files.
The [entry point guide](../../tyse-starlark/README.md#named-block-formatters)
explains when to use each factory.

| Design proof | Evidence |
| --- | --- |
| 1. Shared signatures | [Go ranges and arity errors](../signature/signature_test.go) and [Starlark declarations and requests](../../tyse-starlark/blocks_test.go) cover pairs, optional and repeated roles. Ambiguous roles and duplicates fail at definition time. A missing glossary definition fails before preparation at slot 1. |
| 2. Occurrences and failure boundaries | [`TestAuthoredRoles` and `TestAuthoredLaterFailure`](../../tyse-starlark/authored_test.go) exercise different counts in one document, suppression, an empty paragraph, anonymous text and a direct Go producer. The second section is identified at all three failure stages below. |
| 3. Geometry, glyphs and lifetime | [`TestAuthoredGlossary`](../../tyse-starlark/glossary_test.go) matches the standalone native layout of the prepared paragraphs. [Execution tests](../../tyse-starlark/blocks_execution_test.go) reject foreign handles and omitted, duplicate or stale results. |
| 4. Compatibility and reuse | The [two-block scripts](../../tyse-starlark/example_test.go) and all their previous checks pass. The [glossary](../../tyse-starlark/testdata/glossary.star), [entries](../../tyse-starlark/testdata/entries.star) and [optional note](../../tyse-starlark/testdata/note.star) run through one adapter and the same HTML selection code. |
| 5. Independent Go application | [`TestIndependentClient`](../internal/integration/independent_client_test.go) runs the book client with its own markup and native controls. [Dependency checks](../internal/integration/dependencies_test.go) and the [TySE tests](#stage-5-results) preserve the service boundary, marker selection, diagnostics and renderer coverage. |

**Glossary.** The script matches the [design text](EXT-CALL-DESIGN.md#the-starlark-bridge)
byte for byte. Each trial starts at the same cursor and requests a page
before measuring. The native control uses the same prepared paragraphs,
explicit tracks and manual placement. All widths are in CSS pixels.

| Host width | Placement | Minimum | Maximum |
| ---: | --- | ---: | ---: |
| 360 | Row with 3 mm gutter | 165.43039 | 437.00266 |
| 160 | Stack | 85.05859 | 356.63086 |
| 360 | Row with 3 mm gutter | 165.43039 | 437.00266 |

After closing the native service, bindings and preparation session,
the test replays each selected page. Host width, height, child positions
and all 45 glyphs per page matched the control exactly, including face,
scale, colour and page coordinates. The second wide trial reproduced
the first. The narrow trial changed the positions.

**Role mapping.** The entries script receives one block and then three.
The middle entry in the second section is a checked sequence. Its Go
producer runs once per binding, and each trial selects its generated
heading exactly once before the paragraph. The note script sees `None`
when a paragraph is suppressed and a real second handle when it is empty.
Both scripts check named handles against `r.items` in both callbacks.

**Failure boundaries.** All three cases locate `section[2]` in
`sections.html`. The two sections use the same formatter name.

| Operation | Preserved cause | Result withheld |
| --- | --- | --- |
| `declare` | `*signature.ArityError` for `definition` at slot 1 | No declarations or prefixes |
| `extract` | `layout.ErrUnsupportedCapability` for direct text at slot 1 | No producer calls, interiors or executor |
| `compose` | `compose.ErrInvalidRequest` for a zero child width and the Starlark traceback | No page candidate at 160 px. Retrying at 360 px selects both sections. |

The application still supplies the script and factory explicitly. The
TySE command has no Starlark dependency and the bridge tests have no
TySE dependency. Discovery and scripted producers remain outside this plan.

### Stage 7 verification

Go 1.27.4 with `GOWORK=off` passed all 1,324 named cases in the ordinary
suites and `go vet` in all three modules. All 1,050 named cases in the
planned race checks matched the ordinary results for the same packages.

| Module | Tests | Subtests | Examples | Ordinary total | Race total |
| --- | ---: | ---: | ---: | ---: | ---: |
| `tyse-api` | 247 | 541 | 15 | 803 | 529 |
| `tyse-starlark` | 113 | 122 | 7 | 242 | 242 |
| `tyse` | 57 | 218 | 4 | 279 | 279 |

The API race run covered `signature`, `extensions` and `internal/integration`.
Both other race runs covered every package. The full TySE race run took
4 min 3 s. Its slowest package, `internal/typeset`, took 239.3 s against
the five-minute per-package timeout.

All typography fixtures ran. No named case was skipped. TySE reported
three packages without tests. Compared with stages 5 and 6, the only
name variation was the project alias test's selected font filename.
The nine new Starlark cases comprise three tests, five subtests and
one example. The example uses a fixed line height. The authored page
tests use the Gentium Plus regular and bold faces.

## 8. Consolidate the design proofs

The [five design proofs](EXT-CALL-DESIGN.md#what-would-demonstrate-the-design)
remain the acceptance criteria. The review found two defects and three
gaps in the evidence. This stage keeps the existing module boundaries.

- [x] **Correct the glossary row width (proof 3).**
  [`TestGlossaryRoundedAdvance`](../../tyse-starlark/glossary_test.go)
  reproduced a 64.00001 px row for a 64 px offer with the term “on” and
  definition “A”. The [script](../../tyse-starlark/testdata/glossary.star)
  now rounds the definition's origin after the term and 3 mm gutter,
  just as `hbox` does. It uses that origin for both remaining space and
  intrinsic bounds. The row now fits exactly. The native control agrees
  on both tracks and all three glyphs after cleanup. The original
  360, 160 and 360 px trials still match the table above and all 45
  glyphs per page. The native width check and two-block scripts are unchanged.
- [x] **Isolate the two layout decisions (proof 3).**
  [`TestGlossaryBoundaries`](../../tyse-starlark/glossary_test.go) fixes
  the term at 21 px. A 10 px definition isolates the one-third cutoff at
  63 px. A 50 px definition isolates the minimum-width cutoff at
  82.338585 px. Each case checks intrinsic bounds, placement and track
  widths at the preceding `float32`, at equality and at the following
  `float32`. The expected sequence is stack, row, row. Removing either
  rule in a temporary copy failed only its own below-threshold case.
  Making either comparison strict failed its equality case.
- [x] **Reject incompatible mappings at the Starlark factory (proof 1).**
  A direct Go caller could supply an absent optional block for a required
  block or an empty tuple for a nonempty sequence.
  [`Slots.Matches`](../signature/signature.go) checks the ordered role names
  and cardinalities without binding again. Independently constructed
  equivalent signatures match. The [bridge](../../tyse-starlark/internal/formatter/blocks.go)
  checks once per occurrence. [Both callbacks](../../tyse-starlark/blocks_test.go)
  return `compose.ErrInvalidContent` before script execution for an
  incompatible mapping, even if the ranges happen to agree. The service
  still checks prepared child identity and order.
- [x] **Use different definitions in one document (proofs 2 and 4).**
  [`TestAuthoredMixedFormatters`](../../tyse-starlark/mixed_test.go) uses
  one resolver, preparation and binding for the glossary, a native Go
  formatter with a 12 px inset, the optional note and the repeated entries.
  At 360 and 160 px the glossary changes arrangement, the inset and
  stacks retain their geometry rules and all eight paragraphs remain
  in order. The resolver is part of the test application.
- [x] **Fail after a selected span (proof 2).**
  [`TestAuthoredLaterSpanFailure`](../../tyse-starlark/authored_test.go)
  forces a page break before the second section. At 160 px its script
  fails during composition. The error preserves the host, Go cause and
  script traceback. The [paginator](../../pagelayout/document.go) retains
  the first selected page, selects nothing for span 2 and returns a retry
  state at page 2. An explicit 360 px retry fits just the remaining text.
  The test application delivers zero pages on failure and both pages
  in order after a complete wide run and successful cleanup.

**Publication belongs to the application.** Declaration and binding each
return a complete batch or none. A failed page attempt supplies no candidate.
Selections are atomic per span. Earlier selections remain available to the
caller. [TySE](../../tyse/internal/typeset/pagination.go) waits for complete
pagination and successful cleanup before shipout. Its [publication tests](../../tyse/internal/typeset/probe_failure_test.go)
exercise an incomplete later span with manual and project inputs. The
[independent Go client](../internal/integration/independent_client_test.go)
and dependency tests continue to cover proof 5. This stage adds no TySE
definitions, script discovery or dependency on the bridge.

### Consolidation verification

Go 1.27.4 with `GOWORK=off` passed all 1,341 named cases and `go vet`
in all three modules. The 17 additional cases comprise one API test and
four Starlark tests with twelve subtests. No named case was skipped.
The only previous case names that varied included the project alias
test's selected font filename.

| Module | Tests | Subtests | Examples | Ordinary total | Race total |
| --- | ---: | ---: | ---: | ---: | ---: |
| `tyse-api` | 248 | 541 | 15 | 804 | 530 |
| `tyse-starlark` | 117 | 134 | 7 | 258 | 258 |
| `tyse` | 57 | 218 | 4 | 279 | Not run |

The 788 cases under the race detector matched the ordinary results for
the same packages. The [stage 7 TySE race measurement](#stage-7-verification)
remains the most recent full application run.

## Verification

Run from the `tyse-api` root with the sibling module replacements and
[font fixtures](../internal/integration/README.md#font-fixtures) available.
Use the ordinary tests for the baseline and repeat them at completion.
During each stage run the affected packages and their direct clients.
Check that the typography cases ran and record any skipped checks.

```sh
set -e
export GOWORK=off
for module in . ../tyse ../tyse-starlark
do
    go -C "$module" test -mod=readonly -count=1 -v ./...
    go -C "$module" vet -mod=readonly ./...
done
```

The consolidation race checks cover the API packages involved in the
proofs and the full Starlark bridge.

```sh
set -e
export GOWORK=off
go test -race -mod=readonly -count=1 ./signature ./extensions ./internal/integration
go -C ../tyse-starlark test -race -mod=readonly -count=1 ./...
```

Keep the full TySE race suite separate from routine stage checks.
When running it, use the
[five-minute timeout](../../tyse/doc/PDF-TEST-PLAN.md#full-race-suite).

```sh
GOWORK=off go -C ../tyse test -race -mod=readonly -count=1 -timeout=5m ./...
```
