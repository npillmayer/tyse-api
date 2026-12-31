# TySE Go API design

A warning can move between frames, or it can occupy one column of a
panel that must move as a unit. The paragraphs can be identical. What
changes is **who chooses the break** and **when the geometry becomes
fixed**. The chapters below follow those choices from source to output.

For a first run, start with the [package and example index](../README.md).
For the application as a whole, see [TySE's design](../../tyse/doc/DESIGN.md).

The [signature example](../signature/example_test.go) assigns names to
the positions of a heading and its entries. The [extension service](../extensions/README.md)
checks those positions against the source, then binds the actual prepared
children for pagination. The [independent book client](../internal/integration/README.md#run-the-independent-go-client)
uses the service from its own Go module. The [extension call design](EXT-CALL-DESIGN.md)
and [implementation plan](EXT-CALL-PLAN.md) describe the TySE migration
and the [Starlark formatter bridge](../../tyse-starlark/README.md#named-block-formatters).

## Reading order

| Question | Design chapter | Example to follow |
| --- | --- | --- |
| Where does an extension belong? | [Architecture](ARCHITECTURE.md) maps Go imports, engine responsibilities and the output boundary. | [Production dependency check](../internal/integration/dependencies_test.go) |
| What can I still lay out at a new width? | [Content and boxes](CONTENT-AND-BOXES.md) distinguishes prepared inputs, extracted children, declarations and finished geometry. | [Fill a paragraph and inspect its remainder](../compose/example_test.go) |
| What can a callback use and return? | [Execution](EXECUTION.md) describes bindings, service lifetimes, failure and rollback. | [Pass through a fixed box or generate a label](../compose/hook_example_test.go) |
| Why does a page end here? | [Fragmentation](FRAGMENTATION.md) traces legal breaks, alternatives, scoring, retries and acceptance. | [Compare a kept warning with ordinary HTML](../internal/integration/authored_keep_pages_test.go) |
| How does a marker reach the selected page? | [Extension integration](EXTENSION-INTEGRATION.md) follows three Go showcases through preparation and delivery. | [Run the showcases](../internal/integration/README.md#run-the-go-showcases) |

## Follow one decision

- **Keep a heading with its paragraph.** Start with the
  [admonition producer](EXTENSION-INTEGRATION.md#the-admonition),
  then follow the [same continuation at two widths](FRAGMENTATION.md#a-generated-heading).
- **Arrange siblings.** Compare [columns](EXTENSION-INTEGRATION.md#columns)
  and [labelled blocks](EXTENSION-INTEGRATION.md#labelled-blocks).
  See why a [warning inside a column](EXTENSION-INTEGRATION.md#a-warning-in-a-column)
  loses its independent page breaks.
- **Supply your own rectangles.** Compare [one exact remainder](../compose/README.md#fill-and-carry-exact-remainders)
  with [a queue of custom blocks](../flow/README.md). For a finished
  table, see [how a repeated header counts](FRAGMENTATION.md#repeated-table-headers).

The [compose guide](../compose/README.md) and [flow guide](../flow/README.md)
contain the Go recipes. The [integration test index](../internal/integration/README.md)
lists the font fixtures and commands. The [SVG proofs](../compose/testdata/proof/README.md)
show selected layouts, including the difference between reflow and a fixed cut.
