# C3 — Define each compiled TySE extension in one place

**Historical plan.** The [showcase migration](../SHOWCASE-PLAN.md) supersedes
the decision to ship the three examples in TySE.

**Implementation complete · 6 of 6 steps passed.** The [C2 review](C2-PLAN.md#recommendation-for-c3)
found eleven places that explicitly referenced `labelled` or its
selection field. Adding the formatter required no new operation in `compose`.
The [C3 review](#change-inventory) reduced the name-specific work for
another such formatter to two edits in one file. TySE still ships the
same three extensions.

**Target.** A maintainer adding another formatter with the same input
rules as `labelled` should be able to write the formatter and add one
entry to an ordered list in `tyse/internal/extensions`. That entry
should suffice for selection, help, marker recognition, argument checks,
binding and diagnostics. Test this claim with a fourth name confined
to a test. Ship exactly `admonition`, `columns` and `labelled`.

| Step | Result to review |
| --- | --- |
| [1. Establish the controls](#1-establish-the-controls) | Tests describe the existing behaviour independently of the new representation. |
| [2. Select from ordered definitions](#2-select-from-ordered-definitions) | Help, diagnostics, selection and marker lookup agree on the available names. |
| [3. Declare and extract the arguments](#3-declare-and-extract-the-arguments) | Each occurrence carries its resolved definition. The nesting rule is explicit. |
| [4. Bind the callbacks](#4-bind-the-callbacks) | Each definition supplies the implementation. Each occurrence gets its own binding. |
| [5. Test the cost of another formatter](#5-test-the-cost-of-another-formatter) | A test-only definition traverses the real document path. Existing jobs and trials stay independent. |
| [6. Review the result](#6-review-the-result) | Compare the work with C2, verify the application and document how to add a compiled extension. |

## Scope

- Keep the implementation in the sibling [TySE module](../../tyse/README.md).
  Paths below are relative to that module unless indicated. Its
  [extensions package](../../tyse/internal/extensions/README.md) owns
  the definitions. The CLI needs their names for help. The renderer
  continues to validate the input mode and select extensions before
  opening input files.
- Keep the existing Go option, CLI flags, HTML vocabulary, publication
  descriptor and output behaviour. The [C1 client](C1-PLAN.md#6-publish-the-example-and-assess-the-api)
  remains an independent control. Changes in `tyse-api` are documentation
  only. Leave the layout engines, typography and PDF adapters alone.
- Defer public registration, script loading, user-defined argument
  schemas, new nesting combinations, fragmentation and output hooks.
  No plugin discovery, `init` registration or mutable process-wide list.
  A genuinely different argument structure will still require Go code.

## Worked example

Consider the [mixed article from C2](../../tyse/internal/extensions/labelled_dispatch_test.go).
It contains two labelled blocks and a columns panel with a warning.
Both labels say “Requires” in bold and both descriptions contain
“DocumentationConfiguration”. The job enables all three names.

| Source order | Call | Per-occurrence data | Result at 330 px |
| ---: | --- | --- | --- |
| 1 | `labelled` | Gap 12, first pair of blocks | Row. The description gets 241.359375 px. |
| 2 | `columns` | Gap 12, warning in slot 0, ordinary block in slot 1 | Two 159 px tracks. |
| 3 | `admonition` | Title, resolved style and the exact handle for slot 0 | One prepared heading kept with the first paragraph inside the panel. |
| 4 | `labelled` | Gap 20, second pair of blocks | Stack. The description needs at least 241.162109375 px. |

Three definitions describe **four calls**. The producer runs once.
The document gets **three interiors** and three distinct formatter
capabilities. Reversing the flags or the order of callback bindings
must preserve those assignments. The two labelled calls share the
same rule and reach different decisions on the same page.

### What belongs where

| Scope | Data and responsibility |
| --- | --- |
| Compiled definition | Exact name, call kind, argument rule, allowed direct child call and stateless producer function or formatter constructor. |
| Job | The immutable set of enabled names. A nonempty selection must also recognize a known but disabled name. |
| Document occurrence | Source, ordinary ancestors or enclosing call, child sources, parsed gap or heading request, resolved definition. |
| Prepared occurrence | Original host and child handles, checked substitutions, capability, callback binding and source association. |
| Trial | Active services, width, measurements, placement and result. A retry may choose a different arrangement. |
| Delivery | Frozen pages and retained resources. No extension lookup or callback runs during painting. |

### Private representation

Step 2 introduced [the ordered definitions](../../tyse/internal/extensions/definitions.go).
Each entry describes one compiled extension. It carries no document
or trial state.

```go
type argumentRule uint8

const (
    titledParagraphs argumentRule = iota + 1
    twoBlocks
)

type definition struct {
    name         string
    kind         kind
    arguments    argumentRule
    directChild  string
    produce      compose.ProducerFunc
    newFormatter func(gap float32) compose.ContainerFormatter
}
```

| Name | Kind | Argument rule | Permitted direct call | Implementation |
| --- | --- | --- | --- | --- |
| `admonition` | Producer | `titledParagraphs` | None | [`composeAdmonition`](../../tyse/internal/extensions/admonition.go) |
| `columns` | Formatter | `twoBlocks` | `admonition` in either slot | Construct [`equalColumns`](../../tyse/internal/extensions/columns.go) with the parsed gap. |
| `labelled` | Formatter | `twoBlocks` | None | Construct [`labelledBlock`](../../tyse/internal/extensions/labelled.go) with the parsed gap. |

The argument rule selects ordinary Go checks for the host, attributes,
unmarked children and child count. The formatter constructor receives
only the gap. A producer can reuse a stateless function because
[`compose.ProduceRequest`](../compose/hooks.go) supplies the invocation
data. Construct the producer descriptor and its parameters afresh.
Keep each formatter's typography and packing logic in its existing file.

The entry for `labelled` uses the shared two-block rule and supplies
its own constructor.

```go
definition{
    name:      labelledName,
    kind:      formatter,
    arguments: twoBlocks,
    newFormatter: func(gap float32) compose.ContainerFormatter {
        return labelledBlock{gap: gap}
    },
}
```

An empty `directChild` forbids nested calls. A nonempty value names
the one allowed direct producer. A warning can occupy either or both
slots of `columns`. Its presence does not enable `admonition` for the
job. Keep this permission separate from the two-block argument rule.

### Four uses of the same predicate

In C2, `isPairFormatter` answered four questions by checking names.
Steps 2 and 3 replaced its first two uses. Step 4 moved the last
two callers to the resolved kind and removed the predicate.

| C2 caller | Decision after C3 |
| --- | --- |
| `checkedNames` | [`validateDefinitions`](../../tyse/internal/extensions/definitions.go) checks the kind, argument rule, callback and nesting permission for every entry. |
| [`collectChildren`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/declarations.go) | `checkChildCount` uses the argument rule to check the number of participating children. |
| `produceWarnings` | [`stageCalls`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/production.go) uses the kind to stage formatters and register each producer with its own callback. |
| [`SetupError`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/errors.go) | A forced boundary inside an indivisible formatter is attributed to the original slot using the formatter kind and source ancestry. |

A possible future three-child formatter illustrates the distinction.
It would need a new argument check while retaining formatter staging
and forced-break handling. C3 does not implement such a formatter.

## Implementation sequence

Keep each step buildable and run its [focused checks](#focused-checks).
Record results under the corresponding step as work proceeds.

### 1. Establish the controls

**Tests only.** Start with the [planning baseline](#planning-baseline).
Keep the expected three names and their order literal in acceptance
tests so a missing definition cannot also remove its own test.

- [x] In [`selection_test.go`](../../tyse/internal/extensions/selection_test.go)
  compare successful selections through `Empty` and `Enabled`. Replace
  expectations built from the three private boolean fields. Preserve
  the zero value and zero result on failure. Exercise every subset and
  permutation of the three exact names, caller slice mutation and
  independent jobs. Keep the existing invalid-definition cases.
- [x] Strengthen [`TestExtensionCLIHelp`](../../tyse/internal/cli/extension_test.go)
  to check the ordered list on the `--extension` line, the repeat
  instruction and default of `none`. Check the same order in a bad
  request's diagnostic, preserving the current punctuation in each
  context. Cover help and version without rendering.
- [x] Add `TestExtensionMarkerSelection` in the extensions package.
  Use [`planContent`](../../tyse/internal/extensions/markers_test.go)
  with one valid occurrence of each name, including an ordinary
  two-div panel. For each host enable its own name, a different
  name and no name. Compare a disabled marker with an unknown marker
  at the same path. A malformed occurrence stays inert with no
  selection. Include a late failure after a valid first occurrence.
- [x] Keep checks for errors at the public entry points in
  [`internal/typeset`](../../tyse/internal/typeset/extension_render_test.go)
  and [`internal/cli`](../../tyse/internal/cli/extension_test.go).
  Reuse the existing missing-input and publication fixtures. Add cases
  only where a distinction in the following table lacks coverage.

| Situation | Required result |
| --- | --- |
| Faulty compiled definition, even when unused | Internal error before checking requests. No `SelectionError` and no partial selection. |
| Invalid option on a valid input mode | First invalid request in caller order. `SelectionError.Index` is zero-based, the CLI prints a one-based request number and exits 2 before file access. |
| Empty selection | No marker observer. Existing resolvers and ordinary HTML behaviour survive. |
| Known, disabled marker | Located `CallError` at `data-tyse` with an enablement hint. CLI exit 1. |
| Unknown marker | Located document error without a suggestion to enable an unknown name. CLI exit 1. |
| Enabled marker with invalid input | Preserve the operation, source, attribute or slot and wrapped cause. No partial declarations, bindings or output. |

**Exit check passed.** The C2 production code is unchanged. The selection
tests cover all 15 nonempty requests with distinct names, plus nil and
empty input. For each host, the marker test changes only the name on
the second occurrence. Both errors identify that occurrence and discard
the valid first declaration. Only a known, disabled name gets an
enablement hint. With no selection the ordinary resolver still sees
all five markers, including the empty and unknown names.

All seven [focused checks](#focused-checks) for step 1 passed. The full
TySE suite passed all 105 top-level tests and examples. `go vet` and
nine focused tests under the race detector also passed.

Temporary Go overlays verified that the controls catch six regressions.
`TestExtensionCLIHelp` and `TestExtensionCLIUsage` each caught a reordered
list. `TestExtensionLabelledSelection` caught a missing `labelled` entry.
`TestExtensionMarkerSelection` caught an enablement hint for an unknown
name, a request error in place of a document error and a partial result
after a late failure.

### 2. Select from ordered definitions

**First intermediate target.** Help, selection diagnostics and marker
recognition obtain their names from the same three entries. This step
can be reviewed before changing argument handling or execution.

- [x] Add [`definitions.go`](../../tyse/internal/extensions/definitions.go). Move the private names,
  kind and definition there. Have `compiledDefinitions()` return a
  fresh ordered slice of keyed values following the table above.
  The list is small enough for linear lookup. There is no global
  registration state, and no callback runs when constructing the list.
- [x] Validate all entries before processing even the first request.
  Check blank, padded, comma-containing and duplicate names in order.
  Reject unknown kinds or argument rules, missing or conflicting
  functions and incompatible combinations. Resolve nonempty child
  permissions against the complete list so declaration order need
  not encode dependencies. Reject missing targets, self-reference,
  formatter children and permissions on a producer. Support only
  the combinations in the [private representation](#private-representation).
- [x] Preserve the package-private `selectFrom` for isolated tests.
  Convert positional definition literals to keyed values. Use copies
  of valid entries to create malformed ones. Test invalid definitions
  before nil, valid and invalid requests. Replace any reliance on a
  second list of legal names with structural checks and an independent
  test of the three shipped mappings. A well-formed extra definition
  supplied to a private test is distinct from an unknown job option.
- [x] In [`selection.go`](../../tyse/internal/extensions/selection.go)
  replace the per-name flags and switches with lookup in the validated
  list. A `Selection` points to private job data. The ordered definitions
  and their enabled flags share the same index. Copy supplied definitions
  before retaining them.
  Build the selection locally and publish it only on success. Return
  `Selection{}` for no requests or any error. Preserve copy safety and
  zero-value comparisons. Use `Enabled` to compare membership.
- [x] Give the selection a private lookup returning the known definition
  and whether it is enabled. Use it in `Enabled` and replace the first
  name switch in [`resolve`](../../tyse/internal/extensions/markers.go). Preserve
  empty, duplicate-attribute, unknown and disabled diagnostics.
  Keep request order for errors, definition order for available names
  and source order for document processing.
- [x] Project fresh name slices from the definitions for help and
  diagnostics. Use `extensions.Names()` and a thin
  `typeset.ExtensionNames()` beside [`ExtensionSelectionError`](../../tyse/internal/typeset/render.go)
  so [`cli.Run`](../../tyse/internal/cli/cli.go) keeps its existing
  dependency on `typeset`. The CLI owns list punctuation and the
  repeat/default wording. Do not select a job to print help.
  [`loadInputs`](../../tyse/internal/typeset/inputs.go) remains the
  single selection point for renders.
- [x] Add [`TestExtensionDefinitions`](../../tyse/internal/extensions/definitions_test.go)
  and [`TestExtensionNames`](../../tyse/internal/typeset/extension_render_test.go).
  Mutate the returned names, the test's definition slice and the caller's request
  after selection. Verify that neither the captured job nor a new
  job changes. Reorder a private list and check the resulting
  diagnostic order. Confirm that lookup never invokes a producer
  or a formatter constructor.

**Exit check passed.** Help, selection diagnostics and marker lookup
now use `compiledDefinitions()`. A temporary build with just the
definitions reversed showed `labelled, columns or admonition` in help
and `labelled, columns, admonition` in both duplicate and unknown name
errors. Both builds rejected the second request before opening a
missing publication, exited 2 and left no output.

The definition tests reject 21 faulty configurations before nil,
valid and invalid requests. A private job containing only `probe`
reports an `admonition` marker as unknown. Ordinary jobs still reject
`probe`. Selection and marker lookup run neither producers nor
formatter constructors. Steps 3 and 4 use the resolved definitions
for argument handling and binding.

All 107 TySE tests and examples passed, including the C2 output and
error cases. The nine [focused checks](#focused-checks) also passed
three shuffled runs under the race detector. `go build` and `go vet`
passed with Go 1.27.4 and `GOWORK=off`.

### 3. Declare and extract the arguments

**Second intermediate target.** A call resolves its definition once.
All checks concerning that occurrence follow the same definition,
including the permission to receive a warning.

- [x] In [`markers.go`](../../tyse/internal/extensions/markers.go)
  carry the resolved definition on each successful `call` and marked
  `sourceScope`. Keep the original marker spelling for diagnostics,
  including failures before resolution. Use a stable reference into
  the job's owned entries or an immutable value. Ordinary scopes
  still link to their outer wrappers. Preserve source identity and
  the order of observation, planning, declaration and preparation.
- [x] In [`declarations.go`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/declarations.go)
  give the argument rules small, named operations to validate the
  host and parse its parameter, check an ordinary child and check the
  final count. Keep the common walk in `collectChildren`. Store
  the actual title request or numeric gap only on the occurrence.
  Reuse `heading` and `formatterGap` with their existing error causes.
  Preserve the distinct hints for a wrong child. Only the columns
  rule may suggest a marked admonition as an alternative to a div.

| Rule | Host and parameter | Participating children |
| --- | --- | --- |
| `titledParagraphs` | `section`, nonblank decoded `data-title`, resolved normal whitespace | One or more direct `p` blocks. Inline styling within a paragraph survives. |
| `twoBlocks` | `div`, required `data-gap` in unsigned decimal whole CSS pixels, exactly representable in `float32` | Exactly two direct blocks in order. Ordinary children must be divs. A permitted marked child occupies one of those slots. |

- [x] Decide nesting at the nearest marked ancestor. Require both the
  parent's explicit permission for the child's exact definition and
  a direct source-parent match. Reuse this rule in
  [`Declarations.extract`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/arguments.go)
  when handing the parent's exact item to the nested call. Keep the
  full source and parent checks. Do not recover ancestry from a path
  string or re-extract the warning through an independent traversal.
- [x] Preserve the current diagnostic order. A parent counts
  participating marked children but leaves their own checks to
  their turn in source order. Check a child's enablement before
  nesting, host and parameter checks. Keep `data-tyse`, `data-title`
  and `data-gap` failures distinct. A wrong unmarked child or a
  wrong count still belongs to the parent. Detect visible direct
  text when matching normalized items during extraction.
- [x] Let the titled rule drive `Prefixes` and
  [`PreparationError`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/errors.go).
  Preserve `admonition.title`, the host's resolved style with weight
  700 and fresh prefix slices in host order. Only a direct warning
  in columns has a nonzero prefix parent. Neither formatter
  contributes a heading.
- [x] Exercise the matrix below using [marker tests](../../tyse/internal/extensions/markers_test.go),
  [labelled cases](../../tyse/internal/extensions/labelled_markers_test.go),
  [prefix checks](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/declarations_test.go)
  and [argument tests](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/arguments_test.go).
  Extend existing cases before adding a new fixture.

| Input | Check |
| --- | --- |
| Standalone calls below `main > article` | Original sources, shared ordinary wrapper traversal, no enclosing call. |
| Warning in slot 0, slot 1 or both slots of columns | Correct parent, ordinal, distinct generated headings and exact issued child handles. |
| Same direct warning in a labelled block | Located nesting failure at the warning. With the warning disabled, its enablement hint wins. |
| Warning one level too deep in columns | The intervening div does not hide the enclosing call. |
| Formatter inside a warning or formatter | Reject the inner call. Check both formatter names and both nesting directions. |
| Collapsed indentation, suppressed or routed branches | Count the participating blocks. Ignore nonparticipating markers. |
| Visible extra text, foreign preparation, repeated or missing source | Reject the batch before production. Preserve the existing operation and cause. |
| Zero gap, missing gap, `1px`, `1.5`, `16777217` | Only zero is valid in this set. Retain the syntax or range error on failure. |

**Exit check passed.** Each successful marker lookup gives the call
and its marked scope the same job-owned definition. `parseHost`,
`checkOrdinaryChild` and `checkChildCount` use its argument rule.
Declaration and extraction both check `allowsDirectChild` and the
original parent. Neither branches on an extension name.

The [private job test](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/arguments_test.go)
renamed the panel and gave it permission to receive only `notice`.
The nested notice received the exact second input handle and its own
`notice.title` heading. The job rejected an enabled `admonition` in
that slot despite its identical argument rule. These test names are
local to declaration, preparation and extraction.

In the shipped list only `columns` permits a direct `admonition`.
Nesting errors now describe the actual parent's permission. A repeated
marker retains its first spelling in the diagnostic. The [wrapped article](B1.9-PLAN.md#10-review-and-publish-the-contract)
keeps its source ancestry, distinct `admonition.title` headings and
document bindings.

All 108 TySE tests and examples passed. The 16 [focused checks](#focused-checks)
also passed three shuffled runs under the race detector. `go build`
and `go vet` passed with Go 1.27.4 and `GOWORK=off`.

### 4. Bind the callbacks

**Third intermediate target.** The checked definition determines
which code runs. The owning call determines which material it receives.
Keep the existing separation between [producer execution](../compose/README.md#keep-a-prepared-heading-with-the-first-paragraph)
and [formatter trials](../compose/README.md#arrange-authored-blocks-during-page-search).

- [x] Keep `composeAdmonition` in [`admonition.go`](../../tyse/internal/extensions/admonition.go).
  Move the batch coordination (`stagedCall`, `Declarations.produce`,
  `produceWarnings` and `productionError`) together into
  [`production.go`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/production.go).
  Rename the staging helper `stageCalls`. Finish extraction for
  the entire batch before running any producer.
- [x] Stage formatters by kind with the original host and a copy of
  the ordered handles. For each producer, build a fresh
  `compose.NewProducer` with its own inputs and title parameter.
  Put that definition's `produce` function on its `ProducerBinding`.
  Remove the single callback parameter currently passed to
  `produceWarnings`. Only open a producer service and execution if
  there is at least one producer.
- [x] Preserve the two production paths. Use `ProduceInterior` for a
  standalone warning and `ProduceSequenceChild` for a warning in a
  panel. Substitute only into its original slot in the staged copy.
  Keep original batch indices until every substitution succeeds.
  Close the producer execution and borrowed service before formatting.
- [x] In [`stageBindings`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/binding.go)
  retain a completed producer interior or call the resolved formatter
  constructor with this occurrence's gap. Create a fresh
  `compose.NewContainer`, `BindInterior` and `FormatterBinding` for
  each formatter. Both shipped callbacks must still implement
  `compose.IntrinsicFormatter` and `compose.ContainerFormatter`.
  Keep `bindingPlan.sources` keyed by exact capability. Reject
  missing or inconsistent definitions before invoking a constructor.
  Keep the [execution checks](../compose/execution.go) for nil
  callbacks and duplicate capabilities. On any failure return no
  bindings and never fall back to another formatter.
- [x] In [`SetupError`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/errors.go) use
  formatter kind to locate forced breaks inside today's indivisible
  hosts. Preserve `Bindings.TrialError` for exact capability failures,
  including unrelated capabilities with identical names. Remove
  `isPairFormatter` once all four callers have migrated.
- [x] Preserve [`bindingPlan.open`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/binding.go)
  and [`selectPages`](../../tyse/internal/typeset/pagination.go).
  One formatter execution serves the document through its last trial.
  The parent fitter supplies the active child services. Close the
  execution before the preparation session, propagate cleanup errors
  and retain only the resources needed to paint frozen pages.
- [x] Adapt the tests that supply a callback directly to the staging
  helper, including [admonition failures](../../tyse/internal/extensions/admonition_test.go),
  [binding checks](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/binding_test.go) and
  [mixed dispatch](../../tyse/internal/extensions/labelled_dispatch_test.go).
  Supply tracing or failing functions on test-local copies of definitions.
  Keep the missing-callback test at the execution boundary by corrupting
  a local binding after validation. Retain the
  [unexpected-name test](../../tyse/internal/extensions/labelled_binding_test.go)
  by checking that a declaration's recorded name agrees with its
  resolved definition during staging and binding.

**Exit check passed.** The job's definitions now supply every callback.
`stageCalls` runs producers only after extracting all inputs. A
formatter-only document opens no producer service. A warning-only
document supplies a nil container executor. `stageBindings` checks the
entire batch before the first constructor runs, then gives each
formatter its own gap, container, capability and source.

The [producer dispatch test](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/binding_test.go)
registered two producers with identical title and body material.
The callbacks ran in source order (`notice`, `admonition`, `notice`)
with their own capabilities. Only the middle call replaced a panel
slot. The mixed article still bound the two labelled blocks around
the panel, even with registration order reversed.

The failure cases cover cancellation, a failed final producer, an
inconsistent second definition, missing callbacks, duplicate capabilities,
expired services and successful retries. The layout algorithms,
[`layoutPair`](../../tyse/internal/extensions/pair.go), formatter execution
lifetime and renderer cleanup order are unchanged.

All 109 TySE tests and examples passed. The [focused checks](#focused-checks)
covered 22 extension tests and 10 renderer tests. Under the race
detector the extension tests passed three shuffled runs and the
renderer tests passed once. `go build` and `go vet` passed with
Go 1.27.4 and `GOWORK=off`.

### 5. Test the cost of another formatter

Use a **test-only fourth name** to detect any surviving list or switch
that the three shipped examples would miss. Reuse the labelled
algorithm so the test isolates registration and invocation.

- [x] Add `TestExtensionDefinitionDispatch` in
  `internal/extensions/definitions_test.go`. Append a complete
  two-block formatter definition called `probe` to a local copy of
  the compiled list. Give it no nested child permission. Its
  constructor records the supplied gap and returns a fresh tracing
  wrapper around `labelledBlock`. Keep all records local to the test.
  Use the private `selectFrom` with this list. Ordinary `Select`,
  the CLI help and subsequent jobs must still know only three names.
- [x] Exercise a job with only `columns` selected from the test list.
  A `probe` marker must be known but disabled. The same marker under
  a nonempty production selection must be unknown. A duplicate
  `probe` request must report its index and the four local names in
  definition order. Repeat with the list reordered independently of
  the request.
- [x] For an enabled job use [`prepareSelectedControl`](../../tyse/internal/extensions/admonition_fit_test.go)
  and the [mixed article](#worked-example) with the two labelled
  markers replaced by `probe`. Pass through the normal declaration,
  preparation, `Declarations.Bind` and fitting path. Verify two
  constructor calls with gaps 12 and 20, fresh capabilities, the
  warning's exact slot, both expected layouts and the correct source
  on a deliberate failure in the second formatter. A constructor
  runs once per binding, even if the fitter tries several widths.
- [x] Exercise a direct warning in `probe`, a bad gap, the wrong
  number of blocks and a forced break before the description.
  Check the same phases, paths, slot and causes as for `labelled`.
  The forced-break case must reach real pagination setup. Pass
  the locally prepared configuration to `pagelayout.NewPagination`
  and locate its error with `Declarations.SetupError`.
- [x] Keep [the original mixed job](../../tyse/internal/extensions/labelled_dispatch_test.go)
  as an independent control with reversed option and callback order.
  Run the [retry](../../tyse/internal/extensions/labelled_retry_test.go)
  and [concurrent jobs](../../tyse/internal/typeset/extension_isolation_test.go)
  under the race detector. Include parallel private lists with
  different probe constructors to expose shared selection state.
- [x] Recheck the [PDF and publication cases](../../tyse/internal/typeset/extension_labelled_pdf_test.go)
  and [file failures](../../tyse/internal/typeset/extension_labelled_failure_test.go).
  Preserve summary and byte equality between equivalent manual
  and verified project inputs, the generation on post-load failures,
  cancellation precedence and unchanged destinations on failure.

**Exit check passed.** The [dispatch test](../../tyse/internal/extensions/definitions_test.go)
added one local `probe` definition and its constructor. The production
code stayed unchanged. Jobs that knew the fourth name could report
it as disabled. Production jobs and both [CLI input modes](../../tyse/internal/cli/extension_test.go)
rejected it as unknown.

At 330 px the 12 px gap produced a row and the 20 px gap produced
a stack. The warning appeared only in the first column. At 360 px
the fitter reused both instances and their original child handles.
A parallel job with a different constructor reported the deliberate
failure at slot 1 of the second `probe`. In a separate document, a
forced break before the description failed during pagination setup.
The error identified the same slot before the formatter ran.

The independent `labelled` control measured a row at 460 px and
composed a stack at 448 px. After the first frame rejected a 540 px
row, the next frame received a complete 360 px stack.

All 110 TySE tests and examples passed, including the 39 renderer
and CLI extension tests. Equivalent manual and verified project
inputs produced identical summaries and PDF bytes. The failure
cases preserved the project generation, cancellation precedence
and existing output files. Under the race detector the five
[focused extension tests](#focused-checks) passed three shuffled
runs and both concurrent renderer tests passed. `go vet` passed
with Go 1.27.4 and `GOWORK=off`.

### 6. Review the result

- [x] Repeat the [C2 count](C2-PLAN.md#change-inventory) for a formatter
  with the same argument rule and no nesting. Count each name-specific
  decision, even if multiple decisions share a function. Exclude its
  layout algorithm, tests and documentation. Record actual functions,
  counts and any exceptions in the table below.
- [x] Check that the definition list contains only reusable policy.
  Look for hidden name checks in diagnostics, defaults or test
  scaffolding, duplicated callback choices and generic machinery
  unused by the three implementations. Remove migration helpers.
  Keep precise, author-facing error messages and the independent
  acceptance expectations.
- [x] Update the [extension guide](../../tyse/internal/extensions/README.md#add-a-compiled-formatter)
  with the actual steps for adding a compiled formatter. Show how
  to reuse argument checks, declare any permitted child and test
  its constructor. Update the [design](../../tyse/doc/DESIGN.md#authoring-policy-and-execution-lifetime),
  [CLI](../../tyse/internal/cli/README.md) and [renderer](../../tyse/internal/typeset/README.md)
  where their internal responsibilities changed. Record the outcome
  in [extension integration](EXTENSION-INTEGRATION.md#c3--define-each-compiled-extension-once).
- [x] Run the [final checks](#final-checks) and compare dependencies
  with [C2](C2-PLAN.md#6-publish-the-example-and-assess-the-integration).
  Check links and snippets. Reproduce the [label comparison](../../tyse/examples/extensions/README.md#compare-two-labels)
  using temporary files outside the modules. Record the outcome of
  each check and any deviation from the plan.

#### Change inventory

The [C2 comparison](C2-PLAN.md#change-inventory) counts each place that
must mention the new name or a dedicated selection field. For a formatter
like `labelled` with no nesting, follow the existing constant convention
and add one row. Both changes are in the same file. The row counts once,
including its references to `twoBlocks` and the constructor.

| Name-specific work | C2 | C3 target | Actual | Where the decision lives now |
| --- | ---: | ---: | ---: | --- |
| Name constant and compiled entry | 2 | 1 or 2 | 2 | [`definitions.go`](../../tyse/internal/extensions/definitions.go) declares the constant and adds one entry in `compiledDefinitions`. |
| Selection storage, membership and assignment | 3 | 0 | 0 | [`selectFrom`](../../tyse/internal/extensions/selection.go) stores enabled flags by definition index. `Enabled` uses `lookup`. |
| Membership in `isPairFormatter` | 1 | 0 | 0 | The predicate is gone. Its [four callers](#four-uses-of-the-same-predicate) use the kind or argument rule. |
| Marker recognition, host and parameter selection | 2 | 0 | 0 | [`resolve`](../../tyse/internal/extensions/markers.go) uses the job's `lookup`. [`parseHost`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/declarations.go) selects the host and gap parser by rule. |
| Ordinary child check | 1 | 0 | 0 | [`collectChildren`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/declarations.go) delegates to `checkOrdinaryChild` and `checkChildCount`. |
| Callback selection outside the entry | 1 | 0 | 0 | [`stageCalls`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/production.go) stages the inputs. [`stageBindings`](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/binding.go) calls `def.newFormatter` with the occurrence's gap. |
| CLI list | 1 | 0 | 0 | [`extensionUsage`](../../tyse/internal/cli/cli.go) gets the names from [`typeset.ExtensionNames`](../../tyse/internal/typeset/render.go), which delegates to `extensions.Names`. |
| **Total** | **11** | **1 or 2** | **2** | **One file.** |

The [private `probe` test](#5-test-the-cost-of-another-formatter)
uses a literal in its single entry. Shipping a formatter also requires
its algorithm, independent tests and author documentation. These fall
outside both counts. A different host, parameter or argument count
would require further Go checks.

#### Review findings

- **Trace from flag to callback.** `cli.Run` passes the requested names
  in order to [`loadInputs`](../../tyse/internal/typeset/inputs.go).
  It calls `Select` once. After planning, `Declare` resolves each marker
  against that selection. [`selectPages`](../../tyse/internal/typeset/pagination.go)
  prepares the document and calls `Bind`. Binding associates a fresh
  capability with the occurrence's callback and source. Retries reuse
  that binding. PDF delivery needs no extension lookup.
- **Policy and state.** The entries hold reusable rules and functions.
  Selection owns the enabled flags. Each call carries its source and
  parsed parameters. Extraction supplies its prepared inputs. Only
  `columns` allows `admonition` in a direct slot. Marker diagnostics
  use that permission.
  There is no default producer or formatter. The old name predicate
  and single-producer staging path are gone.
- **Test independence.** The [argument tests](https://github.com/npillmayer/tyse/blob/da76942b0d9f40c8966a125986919d76866fd22a/internal/extensions/arguments_test.go)
  look up the entries they rename by their original names, independently
  of list order. The panel and warning fixture explicitly rejects
  unexpected calls. The shipped order, CLI
  wording and layout measurements remain independent expectations.
  `selectFrom` serves both production selection and private tests.

**Exit check passed.** Keep the private definitions. The kind determines
when a callback runs. The argument rule determines which markup it can
accept. A three-block formatter could reuse the formatter lifetime and
would need a new rule. TySE uses both rules and both callback paths.
The [maintainer guide](../../tyse/internal/extensions/README.md#add-a-compiled-formatter)
shows how to reuse them. The [independent C1 client](C1-PLAN.md#6-publish-the-example-and-assess-the-api)
already works through `compose`. None of these clients needs a public
registry. Revisit that decision if a project script needs to install
a new implementation into a running TySE job.

#### Verification results

With Go 1.27.4 and `GOWORK=off`, all [final checks](#final-checks) passed.

| Check | Result |
| --- | --- |
| TySE build, tests and vet | `go build` and `go vet` passed. All 110 top-level tests and examples passed. |
| TySE race detector | All packages passed. `internal/typeset` took 975.709 seconds. The full run started before the test cleanup, so the 39 extension tests also ran again under the race detector after the edit. |
| Independent API controls | All eleven labelled tests and `TestProductionDependencies` passed. |
| Local links and snippets | All local links and anchors resolved in the six updated documents and the example guide. All 24 shell blocks parsed in Bash and Zsh. The ten Go snippets passed syntax checks. The CLI and renderer examples compiled in a temporary Go overlay. The documented definition matched the source and its constructor returned the expected formatter for gap 23. |

Production dependency counts matched C2. The command reaches pagination,
typography and PDF through the renderer and excludes test helpers. The
extensions package reaches `compose` and `pagelayout/content` without the
root paginator, concrete typography or PDF adapters. Neither API package
depends on TySE or the other API package.

| Production package | C2 | C3 |
| --- | ---: | ---: |
| `tyse/internal/extensions` | 28 | 28 |
| `tyse/cmd/tyse` | 122 | 122 |
| `tyse-api/compose` | 27 | 27 |
| `tyse-api/flow` | 27 | 27 |

**Label comparison.** The walkthrough ran in a temporary directory
outside both modules. Each Gentium Plus PDF had one 540 × 390 bp page
and 204 painted glyphs. Visual inspection and PDF text positions agreed
with the [C2 measurements](C2-PLAN.md#6-publish-the-example-and-assess-the-integration).
With no selection, both descriptions started 29.296875 px below their
labels and occupied two lines. With `labelled`, the first began
88.640625 px to the right of “Requires” on the same baseline and
occupied three lines. The second started 41.296875 px below
“Operating system”, preserving the two lines and adding the 12 px gap.

**Extra check of the count.** A temporary Go build overlay added only
`probeName` and a `compiledDefinitions` entry reusing `labelledBlock`.
The CLI listed all four names. Changing both markers and the flag to
`probe` produced a byte-identical PDF. The normal build rejected that
flag with exit 2 and wrote no file. The overlay stayed outside the
checkout. No production changes were needed in step 6.

## Verification

### Planning baseline

These commands passed during planning with Go 1.27.4 and `GOWORK=off`.
They ran 34 extension tests, three CLI tests, seven renderer tests and
12 API tests, including the production dependency check. All 56 passed
again before the step 1 changes.

From `tyse` run the two commands below.

```sh
GOWORK=off go test -mod=readonly ./internal/extensions -count=1 -v
GOWORK=off go test -mod=readonly ./internal/cli ./internal/typeset -run '^TestExtension(CLIHelp|CLIUsage|LabelledCLIUsage|RenderSelection|RenderErrors|RenderCleanup|FailureCleanup|IsolationFrozen|LabelledPDF|LabelledFailure)$' -count=1 -v
```

From `tyse-api` run the independent controls.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(Labelled.*|ProductionDependencies)$' -count=1 -v
```

The temporary command check below also passed from `tyse`. The help
line included `admonition, columns or labelled`. The second command
printed `duplicate name for --extension "columns" (request 2). Choose from admonition, columns, labelled`
after the `tyse:` prefix. It exited 2 before opening the missing
project and left no output file.

```sh
work=$(mktemp -d)
GOWORK=off go build -mod=readonly -o "$work/tyse" ./cmd/tyse
"$work/tyse" --help | grep -- '--extension'
code=0
"$work/tyse" --publication "$work/missing" --template "$work/pages.html" \
  --output "$work/book.pdf" --extension columns --extension columns || code=$?
test "$code" -eq 2 && test ! -e "$work/book.pdf"
```

### Focused checks

Run in `tyse` as the steps land. Use verbose output to verify the
intended tests actually ran. New test names below are targets for the
corresponding steps. Run the entire extensions package after each
change to shared types.

```sh
# Steps 1 and 2. Compare selection, marker lookup and CLI help.
GOWORK=off go test -mod=readonly ./internal/extensions -run '^TestExtension(Selection|LabelledSelection|MarkerSelection|Definitions|Names)$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/cli ./internal/typeset -run '^TestExtension(CLIHelp|CLIUsage|LabelledCLIUsage|RenderSelection|Names)$' -count=1 -v

# Step 3. Check source ownership, prefix identity and legal nesting.
GOWORK=off go test -mod=readonly ./internal/extensions -run '^TestExtension(Marker.*|Prefixes|Arguments.*|Wrapped.*|Labelled(Markers|Bindings))$' -count=1 -v

# Step 4. Exercise both kinds, failure paths and cleanup.
GOWORK=off go test -mod=readonly ./internal/extensions -run '^TestExtension(Admonition.*|Bindings.*|Columns.*|Labelled.*)$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/typeset -run '^TestExtension(Render.*|FailureCleanup|IsolationFrozen|LabelledFailure)$' -count=1 -v

# Step 5. Exercise the private definition, mixed jobs and retries.
GOWORK=off go test -race -mod=readonly ./internal/extensions -run '^TestExtension(Definition.*|Labelled(Dispatch|Errors|Retry))$' -count=3 -shuffle=on -timeout=900s -v
GOWORK=off go test -race -mod=readonly ./internal/typeset -run '^TestExtensionIsolation(Labelled)?Concurrent$' -count=1 -timeout=900s -v
GOWORK=off go test -mod=readonly ./internal/typeset ./internal/cli -run '^TestExtension' -count=1 -v
```

### Final checks

Run in `tyse`. Allow time for the race detector. The C2 renderer run
took about 18 minutes.

```sh
GOWORK=off go build -mod=readonly ./...
GOWORK=off go test -mod=readonly ./... -count=1 -v
GOWORK=off go vet -mod=readonly ./...
GOWORK=off go test -race -mod=readonly ./... -count=1 -timeout=1800s
GOWORK=off go list -mod=readonly -deps ./internal/extensions
GOWORK=off go list -mod=readonly -deps ./cmd/tyse
```

In `tyse-api` repeat the [baseline](#planning-baseline) for the API,
then check the production imports.

```sh
GOWORK=off go list -mod=readonly -deps ./compose ./flow
```

Use the [original counting convention](API-REFACTORING.md#import-graph-before-extraction).
C2 reached 28 packages from `internal/extensions`, 122 from the
command and 27 each from `compose` and `flow`. Inspect any difference.
Keep the root paginator, concrete typography and PDF adapters out of
`internal/extensions`, test helpers out of the command, and TySE out of
both API packages.
