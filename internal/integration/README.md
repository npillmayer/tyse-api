# Integration tests

Run these tests to see how a Go application prepares styled text, binds
extensions to HTML, paginates a document and paints the selected pages.
This directory is test-only. Start with [`compose`](../../compose/README.md)
or [`flow`](../../flow/README.md) for the public API.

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

The [example client](showcase_declarations_test.go) reads `data-tyse`,
`data-title` and `data-gap` and validates the marked hosts before
preparing headings. Your Go application can choose its own vocabulary
and callbacks. These tests use the engines and fonts listed above and
run without a TySE checkout. The command ships none of these policies.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(ShowcaseInputs|ShowcaseDeclarations|ShowcaseAttributes)$' -count=1 -v
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(AdmonitionPageControls|WrappedAdmonitionContinuation|ColumnsExample|ColumnsWarningExample|LabelledExample)$' -count=1 -v
```

The first command checks the [HTML inputs](testdata/showcases/README.md)
and declaration rules. The second runs selected layout cases. Read the
[integration guide](../../doc/EXTENSION-INTEGRATION.md) for the expected
measurements and page breaks.

| Policy | What the tests check |
| --- | --- |
| [Admonition](admonition_sequence_test.go) | A [styled heading](admonition_prefix_test.go) stays with the first of one or more paragraphs. Later paragraphs can continue on another page. |
| [Two columns](columns_formatter_test.go) | Equal tracks preserve overflow and fill the offered width exactly. The alternative adaptive policy stacks below 320 px. |
| [Labelled box](labelled_formatter_test.go) | At 220 px, changing only the weight of “Requires” from regular to bold moves the description below it. |
| [Warnings inside columns](columns_warning_slots_test.go) | A warning in either or both slots can split independently. The panel retries as one row and paints each heading once. |

## Run the independent Go client

The [book client](testdata/book/book.go) implements two policies using
the public `compose` package. Run its [layout tests](testdata/book/book_test.go)
from the `tyse-api` root with Gentium Plus Regular available.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestIndependentClient$' -count=1 -v
```

[TestIndependentClient](independent_client_test.go) copies the source into
a temporary `example.org/book` module, supplies the font and points the
module at this checkout and its sibling engines. Go only applies local
replacements from the main module, so the test adds them explicitly.
The client runs with `GOWORK=off` and `GOPROXY=off`. The test checks its
direct imports for private packages and its dependency tree for TySE.

The Go author makes four choices in this example.

1. **Prepare the text.** Load and plan the document, select the font and
   shaper, then prepare the text once for all width trials.
2. **Recognise the input.** Extract the three paragraphs through the
   section handle that will receive the binding. The client interprets
   `data-inset="12"` as 12 whole CSS pixels on the left. It reports the
   source path and invalid value for `data-inset="12px"`.
3. **Choose the callback.** Bind `insetStack` with `Container.BindInterior`
   to try a complete stack at each width. For the chapter example, use
   `Execution.ProduceInterior` to keep the first two paragraphs together.
   The producer adds no title.
4. **Choose the page and delivery.** Supply the frames and inspect the
   selected page's boxes and paragraph order. The chapter test reads the
   frozen page after closing the preparation session. An application can
   also [paint selected pages](columns_document_example_test.go).

At 152 px, changing the inset from 4 to 12 px wraps the middle paragraph
onto a second line. In the chapter example the first and last frames
each fit one line and the middle frame fits two. Ordinary flow gives
paragraph counts `[1 2 0]`.
The keep changes them to `[0 2 1]`.

## Run the examples

Run the four integration examples to see measurements and page positions
in the verbose log. These are Go tests with names starting with `Test`.
Use the [package example commands](../../compose/README.md#run-a-go-example)
for functions starting with `Example`.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test(ColumnsExample|ColumnsDocumentExample|ColumnsWarningExample|LabelledExample)$' -count=1 -v
```

| Task | Test | What to check |
| --- | --- | --- |
| Compare equal and adaptive columns | [`TestColumnsExample`](columns_example_test.go) | At 272 px the equal layout keeps two tracks and the adaptive layout stacks the children. |
| Bind two HTML panels | [`TestColumnsDocumentExample`](columns_document_example_test.go) | Look for x positions 13 and 225 on page one, then 13 and 159 on page two. |
| Put a warning in one column | [`TestColumnsWarningExample`](columns_warning_example_test.go) | Page one holds A alone. Page two holds the whole row followed by B. |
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
| Check the imports of the two public packages | [`TestProductionDependencies`](dependencies_test.go) |

## Inspect a proof

Open [responsive-document.svg](../../compose/testdata/proof/responsive-document.svg)
in a browser. Count two body lines on the wide page and three on the narrow
page. Run the corresponding test to compare the painted result byte for byte.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^TestResponsiveDocumentProof$' -count=1 -v
```

See the [proof gallery](../../compose/testdata/proof/README.md) for all nine
layouts and the [temporary output commands](../../compose/testdata/proof/README.md#reproduce-the-proofs).
