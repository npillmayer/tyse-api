# Consolidate the TySE Go API

**Historical plan.** All six steps complete. The [showcase migration](SHOWCASE-PLAN.md)
supersedes the original TySE examples. See the [final results](#final-results)
for the behaviour changes and verification. The [package guides](README.md)
and [design index](doc/README.md) can be read independently of this plan.

**Goal.** A Go client should be able to choose the right package, run an
example and understand which content a callback can use or return. A
maintainer should be able to follow that contract through the code, tests
and design without reconstructing the order in which features were added.

| Step | Result to review |
| --- | --- |
| [1. Resolve the producer contract](#1-resolve-the-producer-contract) | A fixed box can pass through an ordinary producer. Failures are reported once and retain their causes. |
| [2. Document the contracts](#2-document-the-contracts) | Go documentation explains public operations. Source comments explain ownership and invariants. |
| [3. Organise the implementation](#3-organise-the-implementation) | Execution, callback lifetime and services have clear homes within `compose`. |
| [4. Simplify the tests](#4-simplify-the-tests) | The tests show the relevant trials and assertions directly. Repeated setup and painting have small shared helpers. |
| [5. Rewrite the package guides](#5-rewrite-the-package-guides) | Every package has a practical README. Users can run the examples without consulting a plan. |
| [6. Consolidate the design](#6-consolidate-the-design) | Six documents explain the current design. Historical material is preserved separately and incoming links still work. |

## Scope and baseline

- Keep [compose](compose/doc.go) and [flow](flow/doc.go) independent.
  Preserve exported signatures, interface method sets, zero values and
  production dependencies. Keep application policy in TySE. Starlark,
  new extension points and changes to the layout engines are out of scope.
- Confine intentional runtime changes to step 1. Separate file moves from
  logic changes so a reviewer can check each independently. Keep the
  existing examples, test names and reference SVGs usable throughout.
- Work in `tyse-api`. Step 6 also covers incoming documentation links
  in sibling modules. Review those changes separately in each checkout.
  Leave unrelated work in place.

The starting revision is `2f3ed45`. With Go 1.27.4, the following run
passed 195 top-level tests and 11 executable Go examples in three
packages. Go documentation listed 12 examples. Step 2 covers the one
missing from the run. Repeat this command before step 1 and after
each step. Compare names and outcomes when tests are added or reorganised.

```sh
GOWORK=off go test -mod=readonly ./... -count=1 -v
```

Commands in this plan run from the module root. Use the sibling checkouts
listed in [go.mod](go.mod) and the [font fixtures](internal/integration/README.md#font-fixtures).
Leave `TYSE_API_*_PROOF` variables unset for verification. A missing
fixture, skipped test or empty test selection needs investigation.
The [production dependency test](internal/integration/dependencies_test.go)
must continue to pass even though the integration tests use real
typography and painting services.

## 1. Resolve the producer contract

**Decision.** An ordinary producer may return
the exact, unexhausted fixed block it received. Production changes the
producer attribution on a copy. It does not lay out the block, create a
preparation session or consume the input. Preserve the existing rules
for native material, responsive declarations and authored sequences.

### Reproduce the two failures first

1. In [hooks_test.go](compose/hooks_test.go), add
   `TestHookProducerFixedInput` in the external test package. Create
   `EmptyBox(20, 10)`, admit it with `NewBoxContent` and pass it to
   `NewProducer("identity", ...)`. Bind only that producer. Return
   `r.Inputs[0]` and record that the callback ran. At the baseline the
   result failed with `ErrInvalidContent` after the callback returned.
2. In [hook_lifecycle_test.go](compose/hook_lifecycle_test.go), add
   `TestHookFailureReporting`. Return a distinctive sentinel error
   directly from a producer. Confirm that the diagnostic repeats the
   failure at the baseline. Keep this test independent of the fixed-box fix.
3. Run the new tests against the original implementation. Then use
   the cases below to pin down both successful and failing paths.

| Case | Expected result |
| --- | --- |
| Exact fixed input, no services | Valid result with the same block identity, geometry and paint. `Producer()` identifies the producer. The original stays unchanged. |
| Reuse and resumption | Two calls are independent. `FlowBlock` and a subsequent `Execution.Fill` work. Passing a fixed remainder through preserves the exact suffix and declared cuts. |
| Fixed table or fragmentable block | Preserve the existing declaration and identity. Any later split still requires its usual fragmenter binding. Reuse the [table fixture](compose/table_test.go). |
| Another block with identical dimensions, or a fresh wrapper around the same box | Reject the unadmitted handle with `ErrUnadmittedContent`. Mutating the callback's copy of the input slice grants no access. |
| Prepared input, extracted native child or newly prepared paragraph | Preserve the matching service and session checks. Foreign, closed or missing resources still fail. |
| Invalid, exhausted or intermediate sequence input | Preserve rejection at the existing boundary. A prepared empty paragraph remains distinct from exhaustion. |
| Responsive formatter declaration | Preserve the existing binding checks and result restriction. An identity producer must not execute a formatter or grant access to one. |
| Native `Execution.ProduceContent` request for a fixed box | Return no `content.PreparedInput`. Preserve the invalid-content cause and producer context. |
| `ProduceInterior` or `ProduceSequenceChild` | Continue to require the checked group of the supplied blocks, in order, with the prepared prefix when applicable. |

### Correct the implementation

- Trace `admitInputs` and `inputOrdinal` in [invocation.go](compose/invocation.go)
  and `produce` and `service` in
  [hook_run.go](compose/hook_run.go). Keep output admission and exhaustion
  checks ahead of any exception. Identify an already admitted fixed
  interior through the existing block representation in [block.go](compose/block.go).
  Skip preparation lookup only for this case. Retain the original block
  handle, including continuation state. Do not reconstruct it from a box.
- Check the ordinary, nested and native callers of `produce`. Keep the
  native restriction inside the transaction in [execution.go](compose/execution.go)
  so a rejected result rolls back any preparations made during the call.
  Test a nested producer returning a permitted fixed value and a failed
  native request after temporary text preparation.
- Trace error collection at callback return, `hookRun.fail`, `invoke`
  and rollback, including measurement, composition and fragmentation.
  Propagate a recorded error once when the caller already returned it.
  Preserve a failure ignored by a callback, nested capability context,
  cancellation and independent cleanup errors. Avoid comparing error
  strings or assuming every concrete error is comparable.
- Assert `errors.Is` for all distinct causes, `errors.As` for the
  correct `*layout.ExtensionError` and one occurrence of the sentinel
  in the displayed diagnostic. Check that two distinct failures with
  identical text survive. Reuse the existing rollback, cycle, expiry
  and cancellation tests. No failed call may publish a partial result.
- Update the relevant comments in [hooks.go](compose/hooks.go) and
  [execution.go](compose/execution.go) and the producer paragraph in
  [compose/README.md](compose/README.md) together with the fix.

```sh
GOWORK=off go test -mod=readonly ./compose -run '^Test(Hook|FixedContent|TableFragmenter|Sequence|Arrangement)' -count=1 -v
GOWORK=off go test -mod=readonly ./flow -run '^TestBlock' -count=1 -v
```

**Done when** the new tests demonstrate both fixes, the negative cases
still reject invalid material, and the documentation distinguishes
ordinary production, native production and authored grouping.

### Step 1 verification

Both regression tests failed on the original code and passed after the
fix. Nine new top-level tests cover fixed and prepared inputs, responsive
declarations, native rollback, table remainders and failure reporting.
The [table test](compose/table_test.go) passes the original and both
remaining suffixes through a producer without binding a fragmenter.
Each subsequent split still requires the declared binding.

The focused runs passed 45 tests in `compose` and seven in `flow`.
The full run passed 204 tests and 11 executable examples, with no
skips or losses from the baseline. Module-wide `go vet` and race
checks for `compose` and `flow` passed. Production dependencies,
reference SVGs and exported signatures are unchanged.

## 2. Document the contracts

Read the rendered package documentation as a new client would. Start
with the smallest useful operation, then explain the more specialised
document and callback paths. Use Go doc links for related declarations.

1. Review [compose/doc.go](compose/doc.go) and [flow/doc.go](flow/doc.go).
   Make the choice between document pagination and caller-supplied
   regions clear. Explain the progression from `Content` through a
   `Selection` to a finished `Box` and an exact remainder.
2. Review every exported declaration, including aliases, configuration
   fields, zero values and errors. Add individual comments to the 13
   declared methods of the seven callback and service interfaces in
   [hooks.go](compose/hooks.go) and [fragmentation.go](compose/fragmentation.go).
   Explain allowed inputs, return obligations, unsupported operations,
   callback lifetime and when enumeration must stop. Explain that
   `Check` consumes work and an ignored failure can abort the call.
3. Clarify `NewExecution`. Duplicate bindings are checked per kind.
   Copies of the same borrowed service share a reservation. Distinguish
   what the host closes, what the execution releases and what a finished
   result retains. Move the measurement-only comment from `layoutScope`
   to `measurementScope`.
4. Add short source comments at the following decisions. Prioritise the
   reason for a check and the invariant a maintainer must preserve.

| Location | Explain |
| --- | --- |
| [content.go](compose/content.go) and [items.go](compose/items.go) | Valid combinations of prepared root, custom block, temporary group, checked child and continuation. Why source identity alone cannot resume a fit. |
| [service.go](compose/service.go) and [execution.go](compose/execution.go) | Borrowed and owned preparations, shared state across copies, reservation, reentry and cache lifetime. |
| [hook_run.go](compose/hook_run.go) and [invocation.go](compose/invocation.go) | One run versus one callback, active capabilities, receipts for child boxes, work accounting, first failure, reverse rollback and expiry. |
| [sequence.go](compose/sequence.go) and [interior.go](compose/interior.go) | Exact handle admission, extraction order, prefix ownership, keep ranges and final coverage checks. |
| [layout.go](compose/layout.go) and [intrinsic.go](compose/intrinsic.go) | Why the execution permit exists, when validation precedes empty results and how complete layout differs from physical fit. |
| [block_flow.go](flow/block_flow.go) | Trial ownership, progress with a partial first entry and acceptance against the original queue version. |

5. Restore execution of `ExampleContent_Items` in
   [example_test.go](compose/example_test.go). Separate the explanatory
   comment about A, BCD and E from the `// Output:` block with a blank
   line. At the baseline Go treated them as one comment group and omitted
   the example from the test run. A temporary Go overlay verified that the
   existing expected ordinals and continuation flags pass unchanged.
6. Add a self-contained `ExampleExecution_Produce` using step 1's
   identity producer, with checked errors and deterministic output.
   Keep it free of private test helpers. For examples that teach real
   preparation or fitting, identify the fixture or backend and give a
   focused run command in the guide. Keep the existing examples executable.

```sh
GOWORK=off go doc -all ./compose
GOWORK=off go doc -all ./flow
GOWORK=off go test -mod=readonly ./compose ./flow -run '^Example' -count=1 -v
```

**Done when** all 13 examples run, including `ExampleContent_Items`
and `ExampleExecution_Produce`, the rendered documentation answers the
ownership and lifetime questions, and no public signature changed.
Use `go/doc` to check example association and that the introductory
example can stand alone. Compare its example names with the verbose
test output to catch any silently omitted examples.

### Step 2 verification

Reviewed the rendered documentation for both packages and checked the
13 method comments across the seven callback and service interfaces.
The [guide](compose/README.md#run-a-go-example) includes the four focused
commands for the standalone producer, fixed-cell examples and real-font
examples. All four commands passed.

The 13 examples associated with declarations by `go/doc` matched the
verbose test output by name. This includes the restored
[`ExampleContent_Items`](compose/example_test.go) and the new
[`ExampleExecution_Produce`](compose/hook_example_test.go). The latter
was associated with `(*Execution).Produce`. Running the standalone
program generated by `go/doc` reproduced its expected output exactly.

The full run passed 204 tests and 13 examples with no skips. Module-wide
`go vet` passed. Comparing the Go tokens in all 19 production files
before and after this step confirmed that only comments and formatting
changed. The exported API and runtime behaviour are unchanged.

## 3. Organise the implementation

Keep the package split. The starting inventory has 152 production
functions and methods, with a median length of seven lines. Only three
exceed 50 lines. Use length to locate mixed responsibilities.

1. Record public declarations and production imports before moving code.
   Use the step 2 documentation as the reference. Move declarations with
   their comments and keep changes to imports mechanical.
2. Split `hook_run.go` by responsibility. The destination files all
   belong to `compose`.

| File | Responsibility |
| --- | --- |
| [hooks.go](compose/hooks.go) | Public descriptors, requests, callback interfaces and bindings. |
| [execution.go](compose/execution.go) | Public execution operations, configuration, borrowed services and closure. |
| [hook_run.go](compose/hook_run.go) | Top-level invocation, shared failure and budget, reservation, rollback and callback dispatch. |
| [invocation.go](compose/invocation.go) | Callback entry, input admission, exact and descendant lookup, expiry and service-call guards. Keep `inputOrdinal` and `authoredOrdinal` together. |
| [hook_services.go](compose/hook_services.go) | Preparation, measurement and layout adapters. Keep their dynamic method sets separate. |
| [sequence.go](compose/sequence.go) and [interior.go](compose/interior.go) | Logical grouping, host extraction and binding checks. Keep the specialised sequence service beside its rules. |

3. Review the small `hookContainers` forwarding methods in `block.go`
   and `fragmentation.go` together. Place them beside their common
   adapter if this simplifies navigation. Keep actual split validation
   with the fragmenter. Preserve the separation between generic callback
   access and the borrowed child view for authored hosts.
4. Review `executeBound` (65 lines) and `intrinsicBound` (51) side by
   side. Cover invalid requests, cancellation, stale sessions, custom
   blocks and exhausted inputs before sharing any validation or fitter
   lookup. Preserve error precedence and operation names. Keep separate
   paths where ordering differs. Leave `sequenceScope.build` (52) intact
   if grouping and keep calculations still form one readable operation.
5. Compare the resulting declarations, dependency sets and method sets
   with the baseline. Verify in particular that a measurement service
   cannot acquire layout or preparation via type assertion and expired
   services drop execution and input references.

```sh
GOWORK=off go list -mod=readonly -deps ./compose ./flow
GOWORK=off go test -mod=readonly ./compose ./flow -count=1
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestProductionDependencies$' -count=1 -v
GOWORK=off go test -race -mod=readonly ./compose ./flow -count=1 -timeout=900s
```

**Done when** a reader can follow a producer from binding to expiry
without searching unrelated layout code, and the moves leave the
public API, dependencies, diagnostics and observable behaviour intact.

### Step 3 verification

The file moves preserved all 230 production declarations, including
their comments and bodies. The three `hookContainers` methods now sit
together in [block.go](compose/block.go). Split validation remains in
[fragmentation.go](compose/fragmentation.go). The grouping loop in
`sequenceScope.build` still computes keep offsets as it flattens leaves.

[TestServiceValidationOrder](compose/compose_test.go) checks which error
wins and whether it carries the expected operation and root for whole
and exhausted inputs. [Prepared requests](compose/service.go) share
ownership, request, cancellation and session checks, in that order.
Custom blocks check all sessions first. Each operation handles exhaustion
before looking up a fitter. The [measurement](compose/hooks_test.go) and
[expiry](compose/hook_retention_test.go) tests check for extra methods
and for references retained after a callback with a real input. All
three tests passed against both the step 2 and step 3 implementations.

The rendered Go documentation, production imports, transitive dependencies
and callback method sets match step 2. The full run passed 205 tests and
13 examples with no skips. All previous names were present. The production
dependency test, race tests for both public packages and module-wide
`go vet` passed.

## 4. Simplify the tests

The review found 17 test functions over 100 physical lines, 14 in
`internal/integration`. Start with the three longest proofs. Each covers
setup, several trials, service closure, painting and reference checks.

| Test | Lines before | Lines after | Keep visible in the test |
| --- | ---: | ---: | --- |
| [TestSplitFlowRetainedProof](internal/integration/paint_block_split_test.go) | 207 | 98 | Declared cuts, direct and queued trials, exact suffix, resumption and replay. |
| [TestCustomFlowRetainedProof](internal/integration/paint_block_flow_test.go) | 202 | 92 | Native and generated inputs, width changes, acceptance and formatter call counts. |
| [TestRepeatedTableHeaderProof](internal/integration/paint_table_test.go) | 201 | 97 | Row groups, repeated headers, occurrence identity and unchanged column geometry. |

1. Run the three tests unchanged. Read [fixtures_test.go](internal/integration/fixtures_test.go)
   and [svg_test.go](internal/integration/svg_test.go) before adding helpers.
   Reuse existing font and text setup where it has the same lifetime.
   Keep helpers private to the test package and use `t.Helper()` for
   failures attributed to a caller.
2. Extract reference-file comparison into a small helper accepting the
   expected filename, existing opt-in environment variable and generated
   bytes. Preserve the distinction between ordinary comparison and an
   explicit write to the requested path. Report the file and first
   difference without dumping the SVG.
3. Extract repeated drawing operations only where output is identical.
   Keep proof-specific placement and visual assertions close to the test.
   Preserve element order, coordinate conversions, glyph representation
   and number formatting. Compare the output byte for byte after each move.
4. Keep service closure, two independent paints, call-counter comparisons
   and the assertions about retained resources visible. A helper must
   never reopen a closed service or perform a fresh layout during replay.
5. Review the remaining long tests by responsibility. Group independent
   failure cases as named subtests with fresh state. Keep dependent trials
   in order when they prove reuse, exact identity or recovery. Include
   the sequence, table and flow tests outside the integration package.
   Recount function spans with Go's parser, including helpers. Record why
   any remaining long test is clearer as one scenario.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(SplitFlowRetainedProof|CustomFlowRetainedProof|RepeatedTableHeaderProof)$' -count=2 -v
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test.*Proof$' -count=1 -v
GOWORK=off go test -race -mod=readonly ./internal/integration -run '^Test(SplitFlowRetainedProof|CustomFlowRetainedProof|RepeatedTableHeaderProof)$' -shuffle=on -count=2 -timeout=900s
git diff --exit-code 2f3ed45 -- 'compose/testdata/proof/*.svg'
```

Exercise each changed write path separately with its variable pointing
inside a temporary directory. Compare that file with the tracked SVG
using `cmp`. Never refresh the reference files to make a refactor pass.

**Done when** all nine reference SVGs are unchanged, ordinary runs
write nothing, explicit regeneration still works and the test bodies
show the decisions and checks that distinguish each scenario.

### Step 4 verification

The [source and text fixtures](internal/integration/fixtures_test.go)
share setup. Each proof still closes its own services and paints twice
from retained boxes. The split proof checks the exact remaining child
from each trial. The table proof checks the original rows in order and
distinct occurrences of the same header.

[SVG comparison](internal/integration/svg_test.go) passed for all nine
references. Each opt-in variable was exercised separately and `cmp`
confirmed that every temporary output matched its tracked SVG. Ordinary
runs left the references untouched. Tests with a changed byte, a shorter
reference and a longer reference reported the filename, first differing
byte offset and both lengths at the calling test.

Independent failures now start with fresh state. Retries reuse the
failed trial's execution or checkpoint. The [sequence](compose/sequence_child_test.go),
[table](compose/table_test.go) and [flow](flow/block_split_test.go)
tests keep dependent trials in order. A `go/parser` count of all 712
function and method declarations in test files found none over 100
physical lines. The longest test spans 98 lines and the longest helper 88.

The full run passed 205 tests and 13 examples with no skips. All previous
test and subtest names remain, with five failure cases now reported
separately. The three priority proofs passed twice in ordinary and
shuffled race runs. Race checks also passed for both public packages,
all nine proofs and the other refactored integration scenarios.
Module-wide `go vet` passed. Production files and reference SVGs are
unchanged from step 3.

## 5. Rewrite the package guides

Give each reader a task, the required inputs, a working example and a
way to recognise success. Keep usage constraints beside the operation
they affect. Move the reasoning behind a constraint to step 6.

| Guide | Work |
| --- | --- |
| [README.md](README.md) | Keep the task index, package choice, prerequisites and commands. Replace the two plan links with runnable examples. Link to the integration guide. |
| [compose/README.md](compose/README.md) | Keep the decision table. Group recipes by preparation, measurement and fitting, callbacks, document bindings and custom flow. Shorten repeated setup by linking to executable examples. Remove milestone names, retrospective comparisons and the four links into plans. |
| [flow/README.md](flow/README.md) | Retain the queue example as the model for the other guides. Verify trial, partial progress, acceptance and retry instructions. |
| [internal/integration/README.md](internal/integration/README.md) | Add the missing guide for this test-only package. List the two fonts, module-root commands, a feature-to-test index and how to inspect a proof. No production Go file is needed. |
| [compose/testdata/README.md](compose/testdata/README.md) | Replace the BOX-EXT status ledger with the fixture format, units, expected results, limits and verification command. Keep fixture identifiers used by the checker. |
| [compose/testdata/proof/README.md](compose/testdata/proof/README.md) | List each SVG, what to look for, its test and how to reproduce it in a temporary directory. Include `custom-flow.svg` and its actual variable. Keep font paths and checksums. Remove dated inspection records. |

Use the [authored keep](compose/sequence_example_test.go),
[generated heading](compose/admonition_example_test.go),
[columns](internal/integration/columns_document_example_test.go),
[warning in a column](internal/integration/columns_warning_example_test.go)
and [labelled block](internal/integration/labelled_example_test.go)
as the main routes through the package. Distinguish Go examples from
integration tests in the commands. Keep the Go client's adaptive columns
example distinct from TySE's equal-column policy.

Check all existing inbound links before renaming headings. Use working
links to tests until the new design chapters exist. Wherever a snippet
expects variables from a host, identify them. Compile standalone snippets
or promote them to Go examples. Exercise partial snippets in their stated
context and run the documented shell commands from the stated directories.

```sh
GOWORK=off go test -mod=readonly ./compose ./flow -run '^Example' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(ColumnsExample|ColumnsDocumentExample|ColumnsWarningExample|LabelledExample)$' -count=1 -v
(cd ../css-box-layout && python3 layout/testdata/extension/verify.py --content-fixtures ../tyse-api/compose/testdata/box-ext-00.json)
GOWORK=off go list -mod=readonly -f '{{.Dir}}' ./...
```

**Done when** every listed package directory contains a README, all six
guides focus on use and examples, and every recipe is reachable without
a milestone number or historical document. Keep relative links portable
across sibling checkouts.

### Step 5 verification

All three directories reported by `go list` have guides. The six READMEs
link to runnable examples, tests and proofs. All guide commands ran from
the module root. The eight Go excerpts match the exercised example code.
The [integration guide](internal/integration/README.md#font-fixtures)
lists both Gentium Plus faces and the Noto Sans Hebrew fixture needed
for the right-to-left test.

The [remainder](doc/diagrams/fill-remainder.dot),
[warning in a column](doc/diagrams/warning-in-columns.dot) and
[queue trials](doc/diagrams/flow-trials.dot) diagrams include Graphviz
sources and rendered SVGs. Re-rendering with `dot -Tsvg` reproduced each
SVG. A separate trial confirmed the queue example at heights 40 and 50,
including retry, repeated acceptance and rejection of a stale version.
Relative links, images and heading targets passed checks in the guides
and incoming links from the workspace still resolve.

The fixture checker passed 40 core and 22 adapter records. The
[proof commands](compose/testdata/proof/README.md#reproduce-the-proofs)
reproduced all nine SVGs byte for byte in a temporary directory.
The full run passed the same 205 tests and 13 examples with no skips.
Go sources, module files and reference proofs are unchanged in this step.

## 6. Consolidate the design

Make `doc/` the description of the current system. Each concept has
one primary explanation. Link to the package guides for invocation
details and to focused tests for observable consequences.

### Destination and source material

| File in `doc/` | Content to retain or write |
| --- | --- |
| `README.md` | Reading order and a map from design questions to the chapters, package guides and examples. |
| `ARCHITECTURE.md` | Derive the current dependency diagram from imports and `API-REFACTORING.md`. Cover engine ownership, the two API packages, the TySE application, typography and the PDF adapter boundary. |
| `CONTENT-AND-BOXES.md` | Combine the current parts of `CUSTOM-BOXES.md` and `CONTENT-IN-CONTENT.md`. Explain prepared material, child scopes, logical sequences, custom blocks, responsive interiors, frozen geometry and source identity. |
| `EXECUTION.md` | Explain descriptors and bindings, service ownership, ordinary and authored callback capabilities, trial lifetime, work limits, cancellation, failure, rollback and retained results. Include the step 1 return rules. |
| `FRAGMENTATION.md` | Cover legal breaks, keeps, no fit, exact continuation, indivisible retries, declared cuts, table headers, document pagination and caller-managed `BlockFlow` acceptance. |
| `EXTENSION-INTEGRATION.md` | Rework the existing guide around selection, authored arguments, preparation, binding, page search and delivery. Keep admonition, columns, the nested warning and labelled block. Explain which combinations the Go API and TySE each support. |

### Migrate the live references first

1. Inventory all current Markdown targets and fragments, including
   links from sibling modules. The review counted 16 plans, six README
   links into plans and 35 such links from other design files. Recount
   after step 5. Map each still-useful target to a named section or test.
2. Write the new chapters alongside the old material. Replace the old
   conversational example with the actual admonition. Show
   `PrepareWithPrefixes` before production and the scoped `Prefix`,
   `Keep` and `Sequence` operations during `ProduceInterior`. Explain
   how a whole checked child reaches a formatter via `ProduceSequenceChild`.
   Remove hypothetical package-level grouping calls and machine-local links.
3. Retain the following worked comparisons with inputs, units and links
   to the running tests. State which results depend on fonts, frame
   size or scoring policy. Verify the numbers against the fixtures.

| Existing reference | Stable destination | Evidence |
| --- | --- | --- |
| B1.3, real warning | `FRAGMENTATION.md`, authored paragraph keeps | [Two frame sizes and two policies](internal/integration/authored_keep_pages_test.go) |
| B1.4, three frames | `FRAGMENTATION.md`, a generated heading | [Authored control](internal/integration/admonition_reference_test.go) and [generated heading](internal/integration/admonition_delivery_test.go). The same P2 suffix occupies three lines at 238 px and two at 378 px. |
| B1.6, narrower retry | `FRAGMENTATION.md`, retrying an indivisible panel | [Columns search](internal/integration/columns_search_test.go) and [search outcomes](internal/integration/columns_search_outcomes_test.go) |
| B1.7, nested warning and deferral | `EXTENSION-INTEGRATION.md`, a warning in a column | [Panel search](internal/integration/columns_warning_pages_test.go) and [the example](internal/integration/columns_warning_example_test.go) |
| C1–C3, labelled blocks and integration | `EXTENSION-INTEGRATION.md`, labelled blocks and application policy | [Independent formatter policy](internal/integration/labelled_policy_test.go) and [TySE's compiled definitions](../tyse/internal/extensions/definitions.go) |
| API refactoring, TySE application dependencies | `ARCHITECTURE.md`, TySE application dependencies | [Production imports](internal/integration/dependencies_test.go) and [TySE's design](../tyse/doc/DESIGN.md) |

4. Update the active guides and chapter links. Retarget the incoming
   links in [pagelayout/doc/API.md](../pagelayout/doc/API.md),
   [css-box-layout/doc/Fitting.md](../css-box-layout/doc/Fitting.md)
   and [tyse/doc/DESIGN.md](../tyse/doc/DESIGN.md). Check for further
   callers in the workspace. Publish destinations before retiring old
   paths so the changes can land across separate repositories.
5. Preserve the original material outside `doc/`. Use a root-level
   `archive/` at the same depth as `doc/` for the plans, superseded
   discussions, comparative Typst notes and deferred output proposal.
   Preserve the old integration guide with the related historical files
   if needed for their cross-references. Keep the original names within
   the archive and check relative links after moving. Carry forward
   relevant design decisions into the current chapters. Keep B2 clearly
   deferred. Do not copy progress logs or test-run diaries into the design.
6. Check all local Markdown links and heading fragments in the module
   and the changed sibling guides. Resolve relative paths from each
   source file, skip fenced examples and handle duplicate headings.
   Check for absolute workstation paths and active references into
   the archive. Keep this plan at the module root.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(AuthoredKeepPages|AdmonitionReference|AdmonitionDelivery|ColumnsDocumentSearch.*|ColumnsWarningSearch|LabelledPolicy|ProductionDependencies)$' -count=1 -v
rg -n 'tyse-api/(doc|compose|flow)/' ../pagelayout ../css-box-layout ../docrender ../tyse -g '*.md'
rg -n '(/Users/|file://|-PLAN\.md|archive/)' doc README.md compose flow internal -g '*.md'
```

Inspect the first search for inbound targets. Expect no matches from
the second search. Neither search replaces checking the destination
files and heading fragments.

**Done when** the six current documents agree with Go documentation
and executable examples, all known incoming links resolve, and readers
can understand composition, execution and page breaking without
consulting the archive.

### Step 6 verification

The [design index](doc/README.md) leads to five chapters. The production
import graph in [Architecture](doc/ARCHITECTURE.md) shows 18 selected
direct imports, checked against Go's package lists for the command and
the public API. [Content and boxes](doc/CONTENT-AND-BOXES.md) and
[Execution](doc/EXECUTION.md) distinguish source identity, callback
admission and the lifetime of a finished result.

The 12 focused tests passed. [Fragmentation](doc/FRAGMENTATION.md)
retains the two scoring policies, the continuation at P2 byte 88 and
the narrower panel retry. [Extension integration](doc/EXTENSION-INTEGRATION.md)
uses the application’s actual HTML and producer and covers both forms
of the warning, columns and labelled blocks. The 39 tests in TySE's
`internal/extensions` package also passed. All six DOT sources in the
module reproduced their SVGs, including the three new design diagrams.

The inventory after step 5 found 16 plans, no README links into plans
and 35 such links from other design files. The root-level archive keeps
all 23 original documents under their original names, including the
previous integration guide and deferred output proposal. Comparison
with the working copies before step 6 found only the two absolute links
in `CONTENT-IN-CONTENT.md` changed to relative paths.

Each sibling guide was compared separately with its starting copy.
Only link destinations changed, four in `pagelayout/doc/API.md`, one
in `css-box-layout/doc/Fitting.md` and one in `tyse/doc/DESIGN.md`.
All local Markdown paths and fragments resolved in the module, including
the archive, and in the three changed sibling guides. The workspace scan
also verified 125 incoming links, including 33 with heading fragments.
The active chapters and package guides contain no workstation paths,
links into the archive or references to implementation plans.

## Final verification

Run the full baseline again and complete the following checks after
step 6. Review any unexpected production import, changed example output,
missing test or difference in a retained proof before closing the plan.

```sh
gofmt -l compose flow internal
GOWORK=off go build -mod=readonly ./...
GOWORK=off go vet -mod=readonly ./...
GOWORK=off go test -race -mod=readonly ./... -count=1 -timeout=900s
GOWORK=off go list -mod=readonly -deps ./compose ./flow
git diff --exit-code 2f3ed45 -- go.mod go.sum 'compose/testdata/proof/*.svg'
git diff --check
git status --short
```

Check the documentation changes in each affected sibling separately.
Record the final test and example counts, remaining long functions with
their rationale, and the result of the link check here. Summarise the
intentional producer and diagnostic changes separately from the moves,
test refactoring and documentation work.

### Final results

**Intentional runtime changes.** Ordinary producers can forward an
exact fixed input, including a table suffix, without a layout service.
Native production still requires prepared material. Rewrapping an input
or returning a responsive declaration fails. Failure reporting keeps
the callback context and independent causes without adding the same
propagated error twice. The regression and rollback checks are in
[step 1](#step-1-verification).

**Organisation, tests and documentation.** The execution files now
separate binding, dispatch, invocation lifetime and scoped services.
Prepared operations share validation. Test fixtures share setup and
retained drawing checks while keeping dependent trials in order.
The guides cover usage and the six design documents cover the current
contracts. Step 6 changed only documentation, links and diagrams.

**Function lengths.** A final Go parser count found 155 production
functions and methods. Two exceed 50 physical lines. In
[`executeBound`](compose/layout.go) (58), the ordered checks, complete
versus bounded fit, cancellation and publication form one operation.
In [`sequenceScope.build`](compose/sequence.go) (53), a single traversal
checks issued leaves, detects duplicates and shifts nested keep ranges
by their exact offsets. Splitting either would separate the checks from
the state they protect. None of the 712 declarations in test files
exceeds 100 lines. The longest test spans 98 lines and the longest
helper 88.

**Checks.** All three packages passed the ordinary and race runs.
The ordinary run passed 205 top-level tests and 13 executable examples
without skips, with the same 646 passing names including subtests as
step 5. The build, vet, formatting, dependency and whitespace checks
passed. Module files and all nine retained reference SVGs match
`2f3ed45`.
