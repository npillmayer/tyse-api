# Integration tests

Run these tests to see how a Go application prepares styled text, binds
extensions to HTML, paginates a document and paints the selected pages.
This directory is test-only. Start with [`extensions`](../../extensions/README.md)
to bind authored calls, [`compose`](../../compose/README.md) for the
callbacks or [`flow`](../../flow/README.md) for custom queues.

## Font fixtures

Use the [module prerequisites](../../README.md#development). The tests read
font files directly from sibling checkouts. Paths below and all commands
in this guide are relative to the `tyse-api` module root.

| Face | File | Used for |
| --- | --- | --- |
| Gentium Plus Regular | `../opentype/testdata/fonts/GentiumPlus-R.ttf` | Regular text and glyph outlines |
| Gentium Plus Bold | `../tytui/demo/testdata/tables/fonts/GentiumPlus-Bold.ttf` | Weight 700 text, including headings and labels |
| Noto Sans Hebrew Regular | `../opentype/testdata/fonts/NotoSansHebrew-Regular.ttf` | The `rtl` case of [`TestSuppliedTextMatchesSourcePreparation`](text_test.go) |

If a font check fails, compare the file with the
[Gentium Plus checksums](../../compose/testdata/proof/README.md#supplied-group-proof)
or the [Hebrew fixture checksum](fixtures_test.go).

## Run the Go showcases

The [example client](showcase_declarations_test.go) uses the public
[extension API](../../doc/EXT-CALL-HOWTO.md) for all three policies.
The tests use the engines and fonts listed above and run without a TySE
checkout. The command ships none of these policies.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestShowcase' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(AdmonitionPageControls|ColumnsDocumentExample|ColumnsWarningExample|LabelledDocumentExample)$' -count=1 -v
```

The first command checks the declarations, a mixed batch and the six
[HTML inputs](testdata/showcases/README.md) through painting. The second
shows how each policy behaves across different offers. Follow one job
from source to page.

1. [Observe](authored_arguments_test.go) marked elements during loading.
2. [Resolve](showcase_declarations_test.go) `data-tyse`, `data-title` and
   `data-gap` into a producer or a formatter factory. The two signatures
   are `(left, right)` and `(label, description)`.
3. [Prepare and bind](showcase_document_test.go) once. Pass the resulting
   interiors and executor to each search, then close bindings and session.
4. [Inspect the selected pages](showcase_inputs_test.go) against the
   [recorded baseline](../../SHOWCASE-PLAN.md#measured-baseline).

The [integration guide](../../doc/EXTENSION-INTEGRATION.md) explains
the measurements and page breaks. For independent controls, run
`TestColumnsExample` and `TestLabelledExample` to measure and fill
standalone containers directly with `compose`. `TestAdmonitionPageControls`
compares direct production with the shared binding service.

| Policy | What the tests check |
| --- | --- |
| [Admonition](admonition_sequence_test.go) | A [styled heading](admonition_prefix_test.go) stays with the first of one or more paragraphs. Later paragraphs can continue on another page. |
| [Two columns](columns_formatter_test.go) | Equal tracks preserve overflow and fill the offered width exactly. The alternative adaptive policy stacks below 320 px. |
| [Labelled box](labelled_formatter_test.go) | At 220 px, changing only the weight of “Requires” from regular to bold moves the description below it. |
| [Warnings inside columns](columns_warning_slots_test.go) | A warning in either or both slots can split independently. The panel retries as one row and paints each heading once. |

## Run the independent Go client

The [book client](testdata/book/book.go) implements two policies with
`compose`, declares its formatter inputs with `signature` and uses
[`extensions`](../../extensions/README.md) to bind the prepared document.
Run its [layout tests](testdata/book/book_test.go) and the
[production dependency checks](dependencies_test.go) from the `tyse-api`
root with Gentium Plus Regular available.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(IndependentClient|ProductionDependencies)$' -count=1 -v
```

[TestIndependentClient](independent_client_test.go) copies the source into
a temporary `example.org/book` module, supplies the font and points the
module at this checkout and its sibling engines. Go only applies local
replacements from the main module, so the test adds them explicitly.
The client runs with `GOWORK=off` and `GOPROXY=off`. The harness requires
the book package itself to import all three public packages. It checks
the client and its tests for private imports, the dependency tree for
TySE and the test log for every expected pass.

Follow one section from HTML to the page.

1. **Recognise the input.** `loadBook` observes sections while loading
   HTML. The book expects three direct paragraphs. A bare section opens
   a chapter. A section with `data-inset="12"` gets a stack with 12 CSS
   pixels on the left. The client rejects `12px` before loading fonts.
2. **Declare the callbacks.** `Observations.Declare` records a Go
   producer for the chapter or a formatter factory for the stack.
   The factory declares one repeated role named `paragraphs`.
3. **Prepare and bind.** The client supplies its font, shaper and frames.
   `bindBook` passes the single preparation to `Declarations.Bind`.
   The producer keeps the first two paragraphs together. Each stack
   reads its own range of items during measurement and layout.
4. **Try the pages.** The client supplies the interiors and executor to
   pagination. The tests inspect the selected children's original
   identities, widths and coordinates. The chapter test reads the
   frozen page after closing the bindings and preparation session.

The [low-level controls](testdata/book/controls_test.go) still bind the
same policies directly with `compose`. Both paths refuse a partial
stack at 300 × 60 px and fit it whole at 120 × 120 px. In the chapter
example the keep changes the three frames' paragraph counts from
`[1 2 0]` to `[0 2 1]`.

`TestRepeatedInset` puts two sections in one document. At 152 px the
middle paragraph wraps with a 12 px inset and fits on one line with a
4 px inset. `TestBadInsetChild` makes the second section's middle
paragraph inline. Binding reports `section[2]` and zero-based slot 1,
and returns no bindings for either section. `TestInsetRetry` retries
the same binding after a 120 px inset leaves no room in a 120 px frame.

## Run the examples

Run the integration examples to see measurements and page positions
in the verbose log. These are Go tests with names starting with `Test`.
Use the [package example commands](../../compose/README.md#run-a-go-example)
for functions starting with `Example`.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(ColumnsExample|ColumnsDocumentExample|ColumnsWarningExample|LabelledExample|LabelledDocumentExample)$' -count=1 -v
```

| Task | Test | What to check |
| --- | --- | --- |
| Compare equal and adaptive columns | [`TestColumnsExample`](columns_example_test.go) | At 272 px the equal layout keeps two tracks and the adaptive layout stacks the children. |
| Bind two HTML panels | [`TestColumnsDocumentExample`](columns_document_example_test.go) | Look for x positions 13 and 225 on page one, then 13 and 159 on page two. |
| Put a warning in one column | [`TestColumnsWarningExample`](columns_warning_example_test.go) | Page one holds A alone. Page two holds the whole row followed by B. |
| Bind two labelled entries | [`TestLabelledDocumentExample`](labelled_example_test.go) | At 330 px, the two gaps give different layouts. At 360 px both entries fit as rows. |
| Choose a row or stack for a label | [`TestLabelledExample`](labelled_example_test.go) | At 360 px “Requires” sits beside its description and “Operating system” sits above it. |

## Find a scenario

Run one test by its exact name or run the entire package. For ordinary
checks leave `TYSE_API_*_PROOF` variables unset.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestAuthoredKeepPages$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/integration -count=1
```

| Feature | Test |
| --- | --- |
| Prepare a styled paragraph and supply it to a producer | [`TestGroupFromStyledTextServiceAndProducer`](styled_text_test.go) |
| Extract a host's direct children | [`TestAuthoredArguments`](authored_arguments_test.go) |
| Keep two authored paragraphs together across page breaks | [`TestAuthoredKeepPages`](authored_keep_pages_test.go) |
| Deliver a warning with a generated heading | [`TestAdmonitionDelivery`](admonition_delivery_test.go) |
| Fit a warning independently of its enclosing panel | [`TestColumnsWarningStandalone`](columns_warning_standalone_test.go) |
| Check label width thresholds | [`TestLabelledPolicy`](labelled_policy_test.go) |
| Place a chart inside an HTML document | [`TestCustomDocumentProof`](paint_custom_document_test.go) |
| Compare an indivisible warning with one that can split | [`TestResponsiveDocumentProof`](responsive_document_test.go) and [`TestStructuredDocumentProof`](structured_proof_test.go) |
| Check the imports of `signature`, `extensions`, `compose`, `flow` and the CSS packages | [`TestProductionDependencies`](dependencies_test.go) |

## Inspect a proof

Open [responsive-document.svg](../../compose/testdata/proof/responsive-document.svg)
in a browser. Count two body lines on the wide page and three on the narrow
page. Run the corresponding test to compare the painted result byte for byte.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestResponsiveDocumentProof$' -count=1 -v
```

See the [proof gallery](../../compose/testdata/proof/README.md) for all nine
layouts and the [temporary output commands](../../compose/testdata/proof/README.md#reproduce-the-proofs).
