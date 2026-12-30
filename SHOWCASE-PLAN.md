# Keep the three Go showcases inside tyse-api

**All four stages complete.** See the [stage 4 results](#stage-4-results)
and [coverage map](SHOWCASE-COVERAGE.md). The baseline and earlier
stage results describe the shipment at the time of each comparison.

There is one TySE. Its maintainers write and ship its official Go
extensions. Independent Go authors build their own
typesetters using the public packages in `tyse-api`. Each application
decides which extensions it offers and how its input invokes them.

The three showcases are teaching examples and regression cases. This plan supersedes
the [C3 decision](archive/C3-PLAN.md) to compile them into TySE. Keep
the [TySE CLI](../tyse/internal/cli/cli.go), [renderer](../tyse/internal/typeset/render.go)
and [definition list](../tyse/internal/extensions/definitions.go) private.
This work adds no public TySE library, plugin interface, alternate TySE
command or cross-module showcase runner.

| Step | Question to settle | Evidence |
| --- | --- | --- |
| [1. Establish API expressiveness](#1-establish-api-expressiveness) | Can these policies be written with public Go operations? | The three showcases and their combination pass inside `tyse-api`. |
| [2. Prove independent use](#2-prove-independent-use) | Can another author implement a different policy? | An unrelated Go module runs its own layout without TySE or the showcase code. |
| [3. Preserve application integration](#3-preserve-application-integration) | Does TySE correctly handle an extension through the whole job? | Private test callbacks exercise the actual renderer, CLI and publication paths. |
| [4. Remove the production copies](#4-remove-the-production-copies) | Does the official shipment contain only the intended features? | No showcase is available in TySE. Ordinary output matches the baseline. |

## Before moving code

The planning run with Go 1.27.4 passed 205 top-level tests and 13
executable examples in `tyse-api`, and 106 tests and 4 examples in
`tyse`. Of the latter, 78 tests start with `TestExtension` across
`internal/extensions` (39), `internal/typeset` (33) and `internal/cli` (6).
Use these counts to find omissions. Review behaviour when cases move,
split or merge.

- [x] Run both suites with the [pinned fonts](internal/integration/README.md#font-fixtures)
  and proof-writing variables unset. Save the JSON logs outside the
  checkouts. Record package, test, subtest and example names and outcomes.

  ```sh
  set -eu
  export GOWORK=off
  work=$(mktemp -d)
  go test -mod=readonly -count=1 -json ./... > "$work/api-before.json"
  go -C ../tyse test -mod=readonly -count=1 -json ./... > "$work/tyse-before.json"
  go -C ../tyse build -mod=readonly -o "$work/before" ./cmd/tyse
  ```

- [x] Use the original walkthrough (now [API fixtures](internal/integration/testdata/showcases/README.md))
  to stage both Gentium faces, the template and all six HTML inputs.
  Keep the original binary and inputs together through step 4. Record
  unselected output for every input, then enable the appropriate names
  for each marked input. Capture manual and equivalent version 1 project
  results, help, exit codes, diagnostics, summaries and PDF bytes.
- [x] Map each existing assertion to a retained or successor test using
  [the coverage table](#3-preserve-application-integration). Include tests
  outside files named after an extension, especially capture, cleanup
  and combined scenarios. Retain independent expected values throughout.

The stage 1 run retained each original test, subtest and example under
its original package and name. The baseline and stage 1 JSON logs,
`test-map.tsv`, `showcase-files.tsv`, reference executable and manual and
project controls are stored together outside both checkouts. The reference
build used TySE commit `da76942` with `-buildvcs=false`. All 11 manual
and project PDF pairs matched. TySE's assertions stay in their current
tests until the comparison with private probes in stage 3.

### Measured baseline

The planning run used the two Gentium faces, `content.css` and `pages.html`.
Manual and project PDFs matched byte for byte in each case. With no names
selected, a temporary build omitting the implementations and definitions
also matched all six PDFs in both modes. That build still exposed an
unusable `--extension` flag and an empty “Choose from” diagnostic.

| Input | Enabled names | Pages in both runs | Ordinary glyphs | Extended glyphs |
| --- | --- | ---: | ---: | ---: |
| `ordinary.html` | None | 1 | 225 | — |
| `admonition.html` | `admonition` | 1 | 196 | 210 |
| `columns.html` | `columns` | 1 | 246 | 246 |
| `combined.html` | `admonition`, `columns` | 1 | 274 | 288 |
| `article.html` | `admonition`, `columns` | 2 | 360 | 387 |
| `labelled.html` | `labelled` | 1 | 204 | 204 |

Both `columns` and `labelled` changed the PDF while preserving the glyph
count. Retain the placement checks in step 3 to catch a silent fallback
to ordinary flow.

## 1. Establish API expressiveness

Work in `tyse-api` first. Leave TySE unchanged as a reference until the
new checks are in place. The [integration suite](internal/integration/README.md)
already implements all three examples in `*_test.go` files. Keep those
as the canonical implementations. With a single test client there is
no need to create an importable showcase package.

| Showcase | Policy to retain and verify |
| --- | --- |
| Admonition | [Declare the heading](internal/integration/admonition_prefix_test.go) before preparation and [keep it with the first paragraph](internal/integration/admonition_sequence_test.go). Cover one or more paragraphs as in the former TySE producer. Move the exact three-paragraph assumption into its fixture. Preserve decoded text, inherited style, weight 700 and continuation in later paragraphs. |
| Two columns | [TwoColumns](internal/integration/columns_formatter_test.go) assigns two equal tracks after the gap. Preserve the former TySE arithmetic and [width checks](internal/integration/columns_equal_test.go). Check directed rounding, exact host width, overflow and whole-row retry. Retain the adaptive alternative as a contrasting client policy. |
| Labelled box | [LabelledBlock](internal/integration/labelled_formatter_test.go) measures both children on every offer. Preserve the one-third threshold, description minimum, both gap directions and the [boundary cases](internal/integration/labelled_policy_test.go). Check that a different font weight alone can change the arrangement. |
| Admonition inside columns | [Produce the sequence child](internal/integration/columns_warning_example_test.go) once in either or both direct slots. Check prefix parentage, exact slot identity, a single panel binding and the difference between independent and enclosed breaks. |

- [x] Compare the two sets of tests before merging cases. Bring across
  missing host, title, gap, child-count, nesting and failure checks from
  TySE's former declarations in the [API tests](internal/integration/showcase_declarations_test.go).
  Treat the sample HTML vocabulary as a choice made by this example client.
- [x] Keep the [public Go examples](compose/README.md#run-a-go-example)
  short and runnable. Retain independent expected measurements, authored
  comparison paragraphs, selected-page paint checks and SVG proofs.
  Account for the 46 showcase integration files, including the 11
  `columns_warning*` files, and the shared authored and wrapped-article tests.
- [x] Keep `compose` and `flow` independent. Preserve whole-child identity,
  indivisible arrangements and the [prefix keep](compose/sequence.go)
  also enforced by [pagelayout](../pagelayout/content/interior.go) and
  [CSS layout](../css-box-layout/layout/fit_keep.go). Review any proposed
  change to those semantics separately.

**Exit check.** The API suite runs with the existing engine and font
fixtures, without a TySE checkout. The [dependency check](internal/integration/dependencies_test.go)
passes. No showcase policy or registration enters the public packages.

### Stage 1 results

All 46 original showcase files remain in place. These comprise four for
admonitions, 31 for columns (including 11 with warnings) and 11 for labelled
boxes. The six shared authored files and two wrapped-article files retain
their controls. Two new test files cover declarations and slot placement.

| Comparison with TySE | Evidence in the API suite |
| --- | --- |
| Host, marker, title, gap, child count and nesting | [Declaration tests](internal/integration/showcase_declarations_test.go) validate the participating source elements before preparing any heading. [Argument tests](internal/integration/authored_arguments_test.go) check the normalized blocks. [Gap tests](internal/integration/columns_binding_test.go) cover decimal syntax, precision and range. |
| Paragraph count and breaks | [Admonition tests](internal/integration/admonition_sequence_test.go) cover one, two and four paragraphs and an empty first paragraph. The [three-paragraph delivery fixture](internal/integration/admonition_delivery_test.go) still checks exact continuations and paint. |
| Widths, overflow and errors | [Equal columns](internal/integration/columns_equal_test.go) check zero and tiny gaps, impossible bounds, invalid offers and the packed width. [Child failures](internal/integration/columns_failures_test.go) preserve the cause and identify the failing child for both formatters. [Labelled controls](internal/integration/labelled_example_test.go) retain the weight-only switch at 220 px. |
| One panel with one or two producers | [Slot tests](internal/integration/columns_warning_slots_test.go) reject swapped, raw and partial inputs, retry after cancellation, and verify the selected text and x positions after closing the session. [Mixed](internal/integration/columns_warning_mixed_test.go) and [wrapped](internal/integration/wrapped_article_layout_test.go) cases retain separate standalone and enclosed behaviour. |

With Go 1.27.4, 211 top-level tests, 468 subtests and 13 examples passed,
including all nine SVG proofs and the production dependency check. This
adds six tests and 40 subtests. The race detector reported no races.
The same suite and `go vet` passed in a separate directory containing the
API packages, the local Go module replacements and the pinned fonts,
with no TySE checkout. The test dependency list contained no TySE package.
Only test files and documentation changed.

## 2. Prove independent use

Exercise the public API from the position of a Go author. Use a small
client in a temporary module such as `example.org/book` so Go enforces
the same access rules as it would for an external user.

- [x] Keep the client source under `tyse-api` test data. From an automated
  test, copy it into a temporary directory, supply its module requirements
  and local replacements, and run it with `GOWORK=off`. Replacements in
  [go.mod](go.mod) are local to the main module. Include the required
  sibling checkouts explicitly. No permanent nested module is needed.
- [x] Let the client choose its own markup, for example
  `<section data-inset="12">` with three blocks. Have it prepare the
  document, extract the direct children, supply its own formatter through
  [ExecutionConfig](compose/execution.go) and [bind the interior](compose/interior.go).
  Measure and stack the blocks at the offered width less the inset.
  Check all three positions, the exact host width, a narrower retry and
  a useful error for a malformed inset.
- [x] Exercise an authored producer without a generated title. Use
  [the sequence example](compose/sequence_example_test.go) as a guide.
  Keep the first two paragraphs together, move them past a receiver
  that fits only one, and allow a break before the third.
- [x] Inspect the client's imports. Allow the public packages in
  `tyse-api` and the public layout and typography services it needs.
  Exclude the TySE application and direct imports of `tyse-api/internal`
  or any other module's internal packages.
  Document which work the author supplies, including source recognition,
  preparation, callback binding and choosing how to deliver the pages.

**Exit check.** The author can change the policy in the client alone.
Record any missing public operation with a minimal failing example before
proposing an API change. This proof requires no TySE executable, CLI
conventions, project format or PDF backend.

### Stage 2 results

[Run the independent Go client](internal/integration/README.md#run-the-independent-go-client).
[The integration test](internal/integration/independent_client_test.go)
stages `example.org/book` outside the checkout with `GOWORK=off` and
`GOPROXY=off`. The client imports `tyse-api/compose` and public engine
packages. Its dependency tree contains no TySE application package and
its source and tests import no private packages.

The [client policies](internal/integration/testdata/book/book.go) and
[layout tests](internal/integration/testdata/book/book_test.go) exercise
two separate jobs with Gentium Plus Regular.

- The formatter measures the three blocks and preserves the host width.
  The tests check each child's identity, width and position. A 300 × 60 px frame
  accepts no part of the stack. Retrying at 120 × 120 px fits all three.
  At a fixed 152 px, changing the left inset from 4 to 12 px wraps the
  middle paragraph. The stack grows from 87.890625 to 117.1875 px.
  An inset of `12px` produces a diagnostic with the section path and
  offending value.
- The chapter producer keeps the first two paragraphs together. Three
  frames that ordinarily receive `[1 2 0]` paragraphs receive `[0 2 1]`
  with the keep. The client inspects the original paragraph texts after
  the session closes.

In a temporary copy, moving the inset to the right broke the left-position
checks as expected. Changing only the client's position expectations made
the tests pass again. The Go module dependencies and API were unchanged.
No public operation was missing for either policy.

The API suite passed 212 top-level tests, 468 subtests and 13 examples,
including the independent client check. The same results held under
`-race` and in a copy without a TySE checkout. The client also passed
its own three tests against a copy of `tyse-api` containing only `go.mod`,
`go.sum` and the 21 production Go files in `compose` and `flow`.
Both the API suite and the separate client passed `go vet` and race checks.

## 3. Preserve application integration

Go prevents TySE from importing `tyse-api/internal`, and the showcase
implementations are test files. Keep each suite responsible for what it
can observe. The API tests follow actual showcase policies through
pagination and frozen paint. TySE tests verify how its own pipeline treats
producer and formatter results, including the final PDF.

- [x] Start with the existing private [selection helper](../tyse/internal/extensions/selection.go)
  and [dispatch tests](../tyse/internal/extensions/probe_test.go).
  Use small test-only definitions with distinct names. A producer can
  keep a fixed generated heading with a paragraph. A formatter can place
  complete children at prescribed offsets and record width offers.
  Exercise a checked producer child and a rejected trial. Keep the
  callbacks independent of the three algorithms.
- [x] Pass the test definitions privately to the existing job path where
  needed. Keep normal entry points tied to the official list. Use
  per-test values, preserve isolation under parallel runs and avoid
  mutable package globals. Do not copy the render pipeline or introduce
  an external way to supply code.
- [x] Run successor tests alongside the originals. Record the destination
  of each existing assertion. For cases specific to the old user interface,
  record the replacement expectation and the reason it changed.

| Existing checks | Permanent home and evidence |
| --- | --- |
| [Admonition](internal/integration/admonition_delivery_test.go), [columns](internal/integration/columns_delivery_test.go), [labelled](internal/integration/labelled_delivery_test.go) and [combined delivery](internal/integration/columns_warning_delivery_test.go) | In `tyse-api`, retain the actual layouts, font-sensitive decisions, exact remainders, wrapper geometry, rejected trials, selected glyphs and replay after closure. Transfer missing expectations from the old extended PDF controls. |
| [Argument extraction](../tyse/internal/extensions/arguments_test.go) and [binding](../tyse/internal/extensions/binding_test.go) | In TySE, check routing, wrapper ancestry, direct slots, preparation identity, repeated occurrences, whole-batch failure and source-aware diagnostics with private probes. |
| [Capture](../tyse/internal/typeset/extension_capture_test.go) and [cleanup](../tyse/internal/typeset/pagination_test.go) | In TySE, preserve captured bytes, generation, replay, cancellation, release counts and joined errors. Close producer services before search and formatter execution before the preparation session. Delivery uses frozen pages. |
| [PDF comparison](../tyse/internal/typeset/probe_pdf_test.go), [labelled controls](internal/integration/labelled_example_test.go) and [wrapped projects](../tyse/internal/typeset/extension_capture_test.go) | In TySE, use known probe placements and independent plain HTML controls. Compare manual and project output, embedded faces, glyph IDs, line starts, positions, paint, borders and page counts. Verify a rejected trial leaves no ink. |
| [CLI](../tyse/internal/cli/extension_test.go), [errors](../tyse/internal/typeset/probe_failure_test.go), [isolation](../tyse/internal/typeset/probe_isolation_test.go) and [publication](../tyse/internal/typeset/extension_publication_test.go) | In TySE, retain input validation order, selection for available definitions, located failures, concurrent jobs, alias protection and destination preservation. Exercise the official command separately with its real list. |

**Exit check.** Both suites pass before the old policies are deleted.
For each former end-to-end showcase test, identify where its layout
decision and its delivery assertions are now checked. The old enabled
PDFs provide migration evidence. Once the showcases are removed, the
official command can no longer produce those PDFs from the old flags.
Document that intentional change in coverage.

### Stage 3 results

The [coverage map](SHOWCASE-COVERAGE.md) accounts for all 78 original
TySE extension tests. It separates the layout decisions from the PDF,
CLI and publication checks, and records the expectations that
changed with the shipment in stage 4.

TySE's [private callbacks](../tyse/internal/testcontent/probe.go) keep
an entire group together (`stamp`) and stack whole children at fixed
indents (`steps`). The [test helpers](../tyse/internal/typeset/probe_export_test.go)
provide definitions per job. The [command](../tyse/internal/cli/cli.go)
continues to use the official list and renderer. The command dependency
graph excludes the test helpers. No new public API or plugin mechanism
was added.

The [PDF comparison](../tyse/internal/typeset/probe_pdf_test.go) checks
the 260 px result against independently authored HTML after a rejected
400 px trial. It checks glyph identities and coordinates, embedded
faces, wrapping, paint and borders. Separate project checks exercise
both forced and continuous pages. Moving each formatter child by one
CSS pixel in a temporary build failed the plain HTML comparison.
The unchanged code passed again.

All 23 new TySE tests also passed with a temporary Go overlay returning
an empty official list. The resulting renderer test binary contained
the probe callbacks and no symbols for the three showcase algorithms
or their shared layout helper. Stage 4 removed the old source files and
argument rules.

Two additional API tests preserve the
[standalone page cuts](internal/integration/admonition_delivery_test.go)
and [wrapped continuations](internal/integration/wrapped_article_layout_test.go)
from the extended PDF controls. They inspect selected glyphs and exact
paragraph remainders after the preparation session has closed.

| Module | Top-level tests | Subtests | Examples |
| --- | ---: | ---: | ---: |
| `tyse-api` | 214 | 471 | 13 |
| `tyse` | 129 | 586 | 4 |

Both suites passed with all earlier tests, subtests and examples
retained under their original names. Both modules passed `go vet`.
The API race run passed. TySE's full race run timed out at 900 seconds
in `TestExtensionWrappedControls`. Separate race runs covered the
remaining groups. Matching the logs by package and test name confirmed
a passing race result for all 719 TySE tests, subtests and examples.

All 26 saved command checks matched, including help, exit codes,
diagnostics and summaries. All 22 PDFs matched byte for byte across
the six ordinary and five enabled inputs in both modes.

## 4. Remove the production copies

- [x] Remove the three entries and names from
  [compiledDefinitions](../tyse/internal/extensions/definitions.go),
  their implementations and the shared pair helper. Remove assumptions
  about `titledParagraphs`, `twoBlocks`, `data-title`, `data-gap`, bold
  weight and permitted names from the shared code, including
  [production](../tyse/internal/extensions/production.go),
  [binding](../tyse/internal/extensions/binding.go) and
  [diagnostics](../tyse/internal/extensions/errors.go). Keep only the
  private machinery TySE uses to run its own extensions. Avoid designing
  a general registration or argument schema for hypothetical features.
- [x] The TySE maintainers own the list of shipped Go extensions.
  A job may select from that list. With the current three removed the
  list is empty. In that case omit `--extension` from help and parsing,
  reject its use with exit 2 before file access, and give a clear error
  for a nonempty internal selection. When official extensions ship, help
  and selection should reflect only those definitions.
- [x] Confirm that with no selection, old marked HTML continues through
  ordinary HTML and CSS. Compare all six unselected PDFs byte for byte
  against the original binary in both input modes. Check output safety
  on failure. Verify that no implementation, fixture or registration
  for the showcases is reachable from `cmd/tyse`.
- [x] Move useful HTML, CSS and template examples from
  TySE's walkthrough to [API test data](internal/integration/testdata/showcases/README.md).
  Retire obsolete command examples and duplicate fixtures. Update
  [the API guide](README.md), [compose recipes](compose/README.md),
  [architecture](doc/ARCHITECTURE.md), [extension integration](doc/EXTENSION-INTEGRATION.md),
  [fragmentation](doc/FRAGMENTATION.md) and diagrams. Explain how to
  build an independent client and run the showcases with Go tests.
- [x] Update TySE's CLI, renderer, project and design guides to describe
  the official shipment. Fix live links to the old Go examples in the
  Starlark materials. Keep historical plans labelled as historical.
  Leave the publication schema, Starlark runtime and output hooks unchanged.

### Stage 4 results

The [official definitions](../tyse/internal/extensions/definitions.go)
are empty. The command no longer accepts `--extension`. The dependency and symbol
checks found no showcase implementation, private test callback or API
integration package in the command. The publication schema, Starlark
runtime and output hooks are unchanged.

All six unselected inputs in the [baseline](#measured-baseline) produced
byte-identical PDFs and matching summaries in manual and project mode
(12 comparisons). Help omitted the flag. All 13 saved invocations using
it returned exit 2, including formerly valid selections. Existing output
files were preserved. The old enabled PDFs document the earlier shipment.

[The six inputs](internal/integration/showcase_inputs_test.go) now run
through the API client's declaration and planning checks. TySE kept
eight of the 78 original extension test names and retired 70. All other
top-level tests from stage 3 still pass. The [coverage map](SHOWCASE-COVERAGE.md)
identifies the successors and the five new TySE checks.

| Module | Top-level tests | Subtests | Examples |
| --- | ---: | ---: | ---: |
| `tyse-api` | 215 | 477 | 13 |
| `tyse` | 64 | 235 | 4 |

Both ordinary suites and `go vet` passed. Stage 4 limited race testing
to `TestProbeDispatch` and `TestProbeIsolationConcurrent`. Both passed.

## Complete check

Run from the `tyse-api` root. The API suite includes the independent
client. Check the test mapping and the actual command help and output
alongside these commands.

```sh
set -eu
export GOWORK=off
work=$(mktemp -d)
for dir in . ../tyse
do
    name=$(basename "$(cd "$dir" && pwd)")
    go -C "$dir" test -mod=readonly -count=1 -json ./... > "$work/$name-after.json"
    go -C "$dir" vet -mod=readonly ./...
done
go -C ../tyse test -race -mod=readonly -count=1 \
    -run '^TestProbe(IsolationConcurrent|Dispatch)$' ./internal/extensions ./internal/typeset
go -C ../tyse build -mod=readonly -o "$work/tyse" ./cmd/tyse
"$work/tyse" --help
go list -mod=readonly -deps ./compose ./flow
go -C ../tyse list -mod=readonly -deps ./cmd/tyse
```
