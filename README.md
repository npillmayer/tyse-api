# TySE Go extension API

Use these Go packages to supply paragraphs, compose finished boxes for a
document or try layouts in regions you supply.
The [TySE typesetter](../tyse/README.md) owns the command line and the job.
To try the extensions on HTML, run [TySE's PDF examples](../tyse/examples/extensions/README.md).
The table below shows how to implement similar features in your own Go application.

| What you want to do | Entry point | Start here |
| --- | --- | --- |
| Prepare a label, measure a paragraph, compose a panel or format a table | [`compose`](compose/README.md) | [Layout examples](compose/example_test.go) and [callbacks](compose/hook_example_test.go) |
| Insert a finished chart between HTML paragraphs | [`content.LoadOptions.ResolveBox`](../pagelayout/content/README.md#insert-a-fixed-box-between-paragraphs) | [Bookshop example](internal/integration/paint_custom_document_test.go) and [rendered page](compose/testdata/proof/custom-document.svg) |
| Reflow a warning that stays together | [`Container.DocumentBlock`](compose/README.md#reflow-a-warning-in-a-document) | [Runnable example](compose/document_example_test.go) and [side-by-side proof](compose/testdata/proof/responsive-document.svg) |
| Arrange a marked HTML block's children at each candidate frame width | [`Container.BindInterior`](compose/README.md#arrange-authored-blocks-during-page-search) | [Two hosts, two gaps and a narrower second page](internal/integration/columns_document_example_test.go) |
| Decide whether a label fits beside its description | [Measure both prepared blocks](compose/README.md#arrange-a-label-and-description) | [Go example](internal/integration/labelled_example_test.go) and [TySE walkthrough](../tyse/examples/extensions/README.md#compare-two-labels) |
| Place a warning with a generated heading in one column | [`Execution.ProduceSequenceChild` and `Container.BindInterior`](compose/README.md#use-the-whole-warning-in-a-column) | [One producer, one panel and two pages](internal/integration/columns_warning_example_test.go) |
| Keep the first two paragraphs of an existing HTML warning together | [`Execution.ProduceInterior`](compose/README.md#return-the-authored-paragraphs) | [Runnable example](compose/sequence_example_test.go) and [measured page breaks](doc/B1.3-PLAN.md#real-warning) |
| Add a heading to an existing HTML warning and keep it with the first paragraph | [`PrepareWithPrefixes` and `ProduceInterior`](compose/README.md#keep-a-prepared-heading-with-the-first-paragraph) | [Runnable example](compose/admonition_example_test.go) and [three frames at two final widths](doc/B1.4-PLAN.md#three-frames-with-real-fonts) |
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
The [document guide](doc/CUSTOM-BOXES.md)
follows these bindings from HTML to selected output.

**When you choose the region**, use `flow` independently or combine it with
`compose`. Call `compose.Content.FlowBlock()` on an admitted custom entry and
append the resulting `content.Block` to a register for `flow.NewBlockFlow`.
You choose which trial to accept and when to resume with its remainder.

See the [dependency diagram](../pagelayout/doc/API.md#current-package-dependencies)
and [design notes](doc/API-REFACTORING.md) for the division of responsibilities.

## Development

Use Go 1.27.4 or newer and the sibling checkouts listed in [go.mod](go.mod).
The [structured warning example](compose/structure_example_test.go) and
[integration tests](internal/integration/) also read Gentium Plus font files
from the sibling `opentype` and `tytui` checkouts. The [rendering examples](compose/testdata/proof/README.md)
describe how to inspect and reproduce the SVGs.

Run these commands from the module root.

```sh
go test ./compose ./flow -run '^Example' -v
go test ./...
```
