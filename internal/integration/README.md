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

The [Go formatters](columns_formatter_test.go) demonstrate two policies.
[TySE's columns extension](../../../tyse/internal/extensions/README.md#columns)
uses equal columns.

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
