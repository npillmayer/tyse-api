# TySE Go extension API

Use these Go packages to supply paragraphs, compose finished boxes for a
document or try layouts in regions you supply.
[Run the Go showcases](internal/integration/README.md#run-the-go-showcases)
to see an admonition, two columns and a labelled block in styled HTML.
Their [definitions](internal/integration/showcase_declarations_test.go)
and [binding code](internal/integration/showcase_document_test.go) follow
the [extension How-to](doc/EXT-CALL-HOWTO.md) and live in integration
tests. The [TySE command](../tyse/README.md#content-extensions)
ships no content extensions.

To build your own typesetter, start with the
[independent client](internal/integration/README.md#run-the-independent-go-client).
It declares an inset formatter and a chapter producer in a separate Go
module, then uses [`extensions`](extensions/README.md) to bind them to
the prepared document.

See the [design guide](doc/README.md) for the package boundaries and how
content moves from preparation to the selected pages.

| What you want to do | Entry point | Start here |
| --- | --- | --- |
| Give names to positions in a callback's inputs | [`signature.Spec.Bind`](signature/signature.go) | [A heading followed by one or more entries](signature/example_test.go) |
| Check extension calls before preparing a document | [`extensions.Observations.Declare`](extensions/README.md) | [One formatter for two sections](extensions/example_test.go) |
| Bind producers and formatters to the prepared document | [`extensions.Declarations.Bind`](extensions/binding.go) | [Pass the bindings to pagination](extensions/README.md#bind-the-prepared-document) |
| Prepare a label, measure a paragraph, compose a panel or format a table | [`compose`](compose/README.md) | [Layout examples](compose/example_test.go) and [callbacks](compose/hook_example_test.go) |
| Insert a finished chart between HTML paragraphs | [`content.LoadOptions.ResolveBox`](../pagelayout/content/README.md#insert-a-fixed-box-between-paragraphs) | [Bookshop example](internal/integration/paint_custom_document_test.go) and [rendered page](compose/testdata/proof/custom-document.svg) |
| Reflow a warning that stays together | [`Container.DocumentBlock`](compose/README.md#reflow-a-warning-in-a-document) | [Runnable example](compose/document_example_test.go) and [side-by-side proof](compose/testdata/proof/responsive-document.svg) |
| Arrange a marked HTML block's children at each candidate frame width | [`extensions.FormatterFactory`](doc/EXT-CALL-HOWTO.md#51-declare-the-signature-and-build-one-formatter-per-host) | [Two hosts, two gaps and a narrower second page](internal/integration/columns_document_example_test.go) |
| Decide whether a label fits beside its description | [Measure both prepared blocks](compose/README.md#arrange-a-label-and-description) | [Integration test](internal/integration/labelled_example_test.go) and [HTML input](internal/integration/testdata/showcases/labelled.html) |
| Place a warning with a generated heading in one column | [`extensions.Definition.DirectChild`](doc/EXTENSION-INTEGRATION.md#a-warning-in-a-column) | [One producer, one panel and two pages](internal/integration/columns_warning_example_test.go) |
| Keep the first two paragraphs of an existing HTML warning together | [`Execution.ProduceInterior`](compose/README.md#return-the-authored-paragraphs) | [Runnable example](compose/sequence_example_test.go) and [measured page breaks](internal/integration/authored_keep_pages_test.go) |
| Add a heading to an existing HTML warning and keep it with the first paragraph | [`PrepareWithPrefixes` and `ProduceInterior`](compose/README.md#keep-a-prepared-heading-with-the-first-paragraph) | [Runnable example](compose/admonition_example_test.go) and [three frames at two final widths](internal/integration/admonition_delivery_test.go) |
| Supply a warning for an empty block and keep its heading with the first paragraph | [`KeepTogether` and `Paragraphs`](compose/README.md#let-a-warning-span-frames) | [Runnable example](compose/structure_example_test.go) and [three-frame proof](compose/testdata/proof/structured-document.svg) |
| Fill a region from a queue of custom blocks and decide whether to advance | [`flow`](flow/README.md) | [Try three blocks](flow/example_test.go) |
| Paginate a styled HTML document with a template collection | [`pagelayout`](../pagelayout/README.md) | [Prepare the inputs](../pagelayout/README.md#prepare-the-inputs) |

**When the paginator chooses the frame**, ordinary HTML paragraphs already
participate in page breaking. A producer can group a section's prepared
paragraphs and restrict the breaks between and within them. A formatter
can also lay out a host's original blocks as one indivisible interior.
The host keeps its CSS edges and position in the main flow. An extension
can also bind an empty static block to a fixed box, a responsive formatter
or a sequence of paragraphs. Only the paragraphs can split across frames.

**When you choose the region**, use [`LayoutService.Fill`](compose/README.md#fill-and-carry-exact-remainders)
for a prepared paragraph or block. Give its `Rest()` to the next region.
For a queue of custom blocks, call `compose.Content.FlowBlock()` on each
entry, append the results to a register and pass it to `flow.NewBlockFlow`.
You choose which trial to accept and when to resume with its remainder.

## Development

Use Go 1.27.4 or newer. Keep the local replacements in [go.mod](go.mod)
beside `tyse-api`. Run the following commands from the module root.

Start with a [producer that returns its input](compose/hook_example_test.go).
It needs no font files. Go checks the output, including `Same box = true`.

```sh
GOWORK=off go test -mod=readonly ./compose -run '^ExampleExecution_Produce$' -count=1 -v
```

For all examples and tests, also make the [font fixtures](internal/integration/README.md#font-fixtures)
available, including the bold face from `../tytui`. Run the Go examples,
then the full suite including the [integration tests](internal/integration/README.md).

```sh
GOWORK=off go test -mod=readonly ./compose ./flow ./signature ./extensions -run '^Example' -count=1 -v
GOWORK=off go test -mod=readonly ./... -count=1
```

To compare layouts visually, open the [SVG proofs](compose/testdata/proof/README.md).
The guide also shows how to reproduce them in a temporary directory.
