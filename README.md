# TySE Go extension API

Use these Go packages to compose finished boxes for a document or to try
layouts in regions you supply.
The [TySE typesetter](../tyse/README.md) owns the command line and the job.

| What you want to do | Entry point | Start here |
| --- | --- | --- |
| Prepare a label, measure a paragraph, compose a panel or format a table | [`compose`](compose/README.md) | [Layout examples](compose/example_test.go) and [callbacks](compose/hook_example_test.go) |
| Insert a finished chart between HTML paragraphs | [`content.LoadOptions.ResolveBox`](../pagelayout/content/README.md#insert-a-fixed-box-between-paragraphs) | [Bookshop example](internal/integration/paint_custom_document_test.go) and [rendered page](compose/testdata/proof/custom-document.svg) |
| Reflow a warning at each frame width | [`Container.DocumentBlock`](compose/README.md#reflow-a-warning-in-a-document) | [Runnable example](compose/document_example_test.go) and [side-by-side proof](compose/testdata/proof/responsive-document.svg) |
| Fill a region from a queue of custom blocks and decide whether to advance | [`flow`](flow/README.md) | [Try three blocks](flow/example_test.go) |
| Paginate a styled HTML document with a template collection | [`pagelayout`](../pagelayout/README.md) | [Prepare the inputs](../pagelayout/README.md#prepare-the-inputs) |

**When the paginator chooses the frame**, bind an empty static main-flow block
to a finished box or a formatter declaration. Both move as a unit.
CSS supplies the wrapper and `WalkPage` paints the interior in reading order.
The [document guide](doc/CUSTOM-BOXES.md) follows the chart from HTML to SVG.

**When you choose the region**, use `flow` independently or combine it with
`compose`. Call `compose.Content.FlowBlock()` on an admitted custom entry and
append the resulting `content.Block` to a register for `flow.NewBlockFlow`.
You choose which trial to accept and when to resume with its remainder.

See the [dependency diagram](../pagelayout/doc/API.md#current-package-dependencies)
and [design notes](doc/API-REFACTORING.md) for the division of responsibilities.

## Development

Use Go 1.27.4 or newer and the sibling checkouts listed in [go.mod](go.mod).
The [integration tests](internal/integration/) also read pinned font fixtures
from the sibling `opentype` and `tytui` checkouts. The [rendering examples](compose/testdata/proof/README.md)
describe how to inspect and reproduce the SVGs.

Run these commands from the module root.

```sh
go test ./compose ./flow -run '^Example' -v
go test ./...
```
