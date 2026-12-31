# Architecture

An application decides what a warning means. The CSS engine decides
how a paragraph fits. The paginator decides which legal break wins.
The Go API lets the application supply material and formatting rules
while leaving those decisions with the components that own them.

## Production dependencies

An arrow means **imports**. The diagram shows selected direct Go imports
with the common `github.com/npillmayer/` prefix omitted. Gold identifies
TySE packages, green the API packages used for layout, blue the layout engines
and grey the drawing packages. A callback can run in the opposite direction
to an import because the engine declares the interface it calls.

![TySE selection and rendering use the public extension service, which imports signature, compose, content and CSS layout.](diagrams/package-imports.svg)

[Graphviz source](diagrams/package-imports.dot) ·
[Engine packages](../../pagelayout/doc/API.md#current-package-dependencies) ·
[Production dependency test](../internal/integration/dependencies_test.go)

TySE and the [independent book client](../internal/integration/README.md#run-the-independent-go-client)
share the same service for authored calls.

- [`signature`](../signature/signature.go) uses only the standard library
  to map names to ranges of input positions. The [example](../signature/example_test.go)
  reuses one declaration for lists of different lengths.
- [`extensions`](../extensions/README.md) checks source occurrences and
  collects prefixes before preparation. After preparation it checks the
  whole batch, runs producers and binds formatters to the resulting
  children. It imports `signature`, `compose`, `pagelayout/content` and
  `css-box-layout/layout`. The application supplies markup rules and
  callbacks, connects the bindings to pagination and owns the session.

The two layout packages have independent clients. Their direct imports
outside the standard library are small enough to list in full.

| Package | Direct imports | What the caller gets |
| --- | --- | --- |
| [`compose`](../compose/README.md) | `pagelayout/content`, `css-box-layout/layout` | Reusable content, scoped callbacks, document bindings and checked box assembly |
| [`flow`](../flow/README.md) | The same two packages plus `css-box-layout/registers` | Immutable versions of a queue of custom blocks, fitting trials and explicit acceptance |

Neither imports the other. The interchange value is a `content.Block`.
A client can construct a block directly or obtain one with
`compose.Content.FlowBlock`. A document with an embedded chart can use
the ordinary paginator without constructing any `BlockFlow`.

## Engine ownership

| Owner | Decision or invariant |
| --- | --- |
| [CSS layout](../../css-box-layout/doc/API.md) | Normalise boxes, resolve CSS dimensions and edges, retain bounds, enumerate legal fits and cuts, and assemble immutable `layout.Box` values. |
| [Document content](../../pagelayout/content/README.md) | Preserve the styled source and its routing. Associate prepared paragraphs, source positions and private fitting trees. Validate interior bindings and continuations. |
| [Templates](../../pagelayout/template/README.md) | Resolve declared page and frame geometry into a catalog. |
| [Paginator](../../pagelayout/doc/DESIGN.md) | Plan source ownership and forced stops, advance registers in trial states, compare page sequences and deliver completed spans. |
| [Paint traversal](../../pagelayout/paint/README.md) | Visit selected decorations, paragraph occurrences and retained interiors at their placed coordinates. |

A custom interior has to obey the same width, spacing and overflow checks
as its neighbours. Those checks therefore live with CSS layout. A formatter
supplies interior geometry through a capability. A particular meaning for
`data-gap`, a heading style or the decision to stack a label belongs to
the application. None of those choices needs a special CSS box kind.

The same separation applies to page flow. A declaration can rule out a
break inside a kept group. Only the paginator knows the active channels,
frame chain and alternative templates. It retains control of page state,
including which source events activate other flows. See
[fragmentation](FRAGMENTATION.md) for a case where filling more of a
frame would give a worse page sequence.

## Typography and preparation

[`pagelayout/content`](../../pagelayout/doc/API.md#supplied-paragraphs-and-identity)
defines the preparation and fitting contracts. A client supplies compatible
services. The [typography adapter](../../pagelayout/preparation/typography/README.md)
uses typography and Khipu to prepare text, measure it and fit lines from
exact paragraph checkpoints. TySE supplies font mappings, resource access
and concrete OpenType adapters. Another client can supply the
[fixed-cell test backend](../compose/compose_test.go).

This keeps concrete shaping, font discovery, template search and PDF
dependencies out of the public API packages. The [integration tests](../internal/integration/README.md)
deliberately bring several of them together. For dependency checks, inspect
the production import closure separately from test imports and the module
requirements in [go.mod](../go.mod).

## TySE application dependencies

The [command](../../tyse/cmd/tyse/README.md) reaches the renderer through
the CLI. TySE maintainers own the [official list](../../tyse/internal/extensions/definitions.go).
It is empty. The renderer handles `data-tyse` as an ordinary HTML attribute.

- [`tyse/internal/extensions`](../../tyse/internal/extensions/README.md)
  validates job selections, observes HTML markers and resolves names
  and attributes. It passes each occurrence to `tyse-api/extensions`
  in source order. The [test callbacks](../../tyse/internal/testcontent/probe.go)
  are absent from the shipped command.
- [`tyse/internal/typeset`](../../tyse/internal/typeset/README.md) connects
  the template catalog and typography backend to
  [pagination](../../tyse/internal/typeset/pagination.go) and
  [PDF delivery](../../tyse/internal/typeset/render.go). It prepares the
  declared prefixes with the document and closes the public bindings
  before closing the session and painting the frozen pages. Its document
  path uses the paginator's own registers. The command has no dependency
  on `tyse-api/flow`.

The [showcases](EXTENSION-INTEGRATION.md) live in `tyse-api/internal/integration`
tests. The [standalone client](../internal/integration/README.md#run-the-independent-go-client)
builds a separate typesetter with its own markup, layout policies and page
choices. It imports the public API and layout engines directly.

## PDF adapter boundary

The selected pages already contain the positions and line breaks.
[`docrender/print`](../../docrender/print/README.md) defines drawing
operations, transforms and targets. [`docrender/pdf`](../../docrender/pdf/README.md)
owns PDF resources and serialization. Neither needs the page layout
engine. Two adapters connect selected page decorations to these packages.

| Delivery path | Callback pairing | If a decoration cannot be converted |
| --- | --- | --- |
| [Direct PDF](../../docrender/adapter/pagelayoutpdf/README.md), used by TySE | `pagelayoutpdf.Decorations(page)` and `page.PaintFragmentGlyphs` | Both `print.ErrUnsupported` and `pdf.ErrUnsupported` remain detectable for unsupported border colours. |
| [Drawing target](../../docrender/adapter/pagelayout/README.md) | `pagelayout.Decorations(target)` from the drawing adapter and `typography.FragmentGlyphs(target)` | The same conversion failure carries the print category, even if the target is a PDF page. |

Both use the [shared decoration converter](../../docrender/adapter/internal/decoration/callbacks.go).
A client can capture, transform and replay a drawing. That path can retain
fonts for transparent glyphs so they can be recoloured. Direct PDF output
can skip those glyphs. The choice affects resources and diagnostics.
Validation of one drawing batch also leaves publication of the complete
file to the application.

**Output extensions (B2) are deferred.** The current Go extension API
operates on content before delivery. A drawing transform can change ink
on a selected page. A footer that changes the space available for body
text would need to participate in page layout.

[Design index](README.md) · [Content and boxes](CONTENT-AND-BOXES.md)
