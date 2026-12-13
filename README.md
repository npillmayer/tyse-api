# TySE Go extension API

Use the Go packages in this module to try layouts in regions you supply.
The [TySE typesetter](../tyse/README.md) owns the command line and the job.

| What you want to do | Package | Start here |
| --- | --- | --- |
| Prepare a label, measure a paragraph, compose a panel or format a table | [`compose`](compose/README.md) | [Layout examples](compose/example_test.go) and [callbacks](compose/hook_example_test.go) |
| Fill a region from a queue of custom blocks and decide whether to advance | [`flow`](flow/README.md) | [Try three blocks](flow/example_test.go) |
| Paginate a styled HTML document with a template collection | [`pagelayout`](../pagelayout/README.md) | [Prepare the inputs](../pagelayout/README.md#prepare-the-inputs) |

Use either package independently. To combine them, call
`compose.Content.FlowBlock()` on an admitted custom entry and append the
resulting `content.Block` to a register for `flow.NewBlockFlow`. A successful
trial produces a finished box. The caller chooses whether to keep the result
and resume with its remainder.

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
