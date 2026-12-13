# Refactoring the TySE extension API

**Discussion draft · 13 December 2026.** The package names and moves in this note
are proposals. The experiments used temporary copies of the modules.

The existing sibling module [`tyse`](../../tyse/README.md) is home to the
typesetter. [`cmd/tyse`](../../tyse/cmd/tyse/main.go) starts the CLI and
[`internal/typeset`](../../tyse/internal/typeset/README.md) coordinates the
typesetting job. Today the CLI accepts HTML or a prepared publication and
produces PDF. In the planned Markdown workflow, conversion to HTML and CSS
precedes layout.

This note considers which Go APIs for extension authors belong in `tyse-api`
and which should stay with the individual engines.

The current contracts are documented in
[css-box-layout](../../css-box-layout/doc/API.md),
[pagelayout](../../pagelayout/doc/API.md) and
[docrender](../../docrender/doc/API.md). Links assume sibling checkouts.

## Recommendation

**Keep the typesetter in `tyse` and centralize the reusable Go API for extension
authors in `tyse-api`.** The proposed dependency direction is from `tyse` to
`tyse-api`. The typesetter would choose extensions for a job, supply concrete
services and manage their lifetimes. The API packages would use the engines'
public contracts without importing `tyse` or its internal packages.

Each engine retains responsibility for validating and changing the state it
owns. Standalone clients can still supply a formatter, a page eligibility rule
or a drawing target without importing either TySE module.

| Client goal | API used by the client | Owner of the final decision |
| --- | --- | --- |
| Measure a paragraph, compose a custom row or try a prefix | Proposed `tyse-api/compose` based on `pagelayout/extension` | `layout` checks geometry and exact cuts, `content` checks source associations, the facade checks callback scope and issued results |
| Fill a separate FIFO of custom blocks | Proposed `tyse-api/flow` based on `BlockFlow` | The flow accepts a selection only against its original version |
| Supply template constraints or filter templates | Existing `template.ConstraintLoader` and `pagelayout.TemplateEligibility` | Template loader and paginator respectively |
| Insert a custom item into a document flow | Requires an admission and placement contract for that case | Paginator owns source progress, competing placements and final selection |
| Recolor text or suppress backgrounds | Existing `print.Transform` and `print.Rewrite` | `print` constructs a new logical page, the target checks renderability |
| Export to another device | Implement `print.Target` | The destination validates each batch and owns device resources |
| Enable these policies for a publication | Job configuration in `tyse` | The typesetter owns ordering, resource lifetime, failure handling and publication |

A single module can support separate packages. Avoid a root package that imports
every stage, a second copy of the value types, or a global extension registry. The
engines define the Go interfaces they call. For instance,
[layout.ContainerExecutor](../../css-box-layout/layout/extension.go) lets the CSS
engine ask for an intrinsic measurement or a completed interior. The application
supplies an [execution](../../pagelayout/extension/execution.go) that implements the
interface. The engine can call it without importing the facade.

A later Starlark binding could expose the same services through a common namespace.
It would have to preserve capability identity, callback lifetimes and exact
continuations. The Go refactoring can proceed independently of that choice.

## What the import graph says

Counts below come from `go list -deps`, excluding the package itself, the standard
library and test imports. They include other packages in the same module. These
figures describe the import graph in the checkout used for the study. Runtime cost
and binary size were outside the study.

| Production package | Reachable packages | Significant dependencies |
| --- | ---: | --- |
| `css-box-layout/layout` | 3 | Local `text`, HTML and HTML atoms |
| `pagelayout/content` | 26 | Layout, registers, generated styles and DOM |
| `pagelayout/extension` | 27 | Directly imports only `layout` and `content` outside the standard library |
| `pagelayout` | 32 | Content, registers, templates and CSS |
| `pagelayout/paint` | 33 | Selected page structure and content |
| `pagelayout/preparation/typography` | 57 | Concrete typography integration |
| `pagelayout/paint/typography` | 66 | Paint traversal and retained typography |
| `docrender/print` | 1 | Only `typography/fontresource` |
| `docrender/adapter/typography` | 34 | Print and typography |
| `docrender/pdf` | 58 | Print, typography, khipu and Folio |
| `docrender/adapter/pagelayout` | 82 | Page decoration conversion plus PDF through one convenience binding |

No production engine imports `pagelayout/extension`. The existing facade already
runs without the root paginator, template solver, concrete typography or PDF. Moving
it gives `tyse-api` responsibility for the programming model and its documentation. Its
dependency count stayed at 27. Leaving it in `pagelayout` would also be defensible
if the intention were to offer exactly the same high-level API as a permanent
feature of a standalone pagination library. Maintaining two facades would add
versioning work and obscure which contract is authoritative.

Package independence and module version selection are different concerns. For
example, `pagelayout` and `docrender` currently request different versions of
`x/net`, `x/text` and `x/image`. A shared module can select versions across both
even when a particular client imports only one package. Use the main module or a
development workspace to resolve sibling dependencies. A dependency's local
`replace` directives do not configure its clients. Test standalone modules as well
as a joint workspace.

## CSS and user-defined boxes

Three existing concepts deserve different treatment.

1. A [layout.LayoutNode](../../css-box-layout/layout/box.go) participates in the CSS
   formatting tree. An explicitly supplied
   [custom block](../../css-box-layout/layout/custom.go) is a static, childless CSS
   wrapper around a fixed or responsive interior. An ordinary HTML author gets no
   new CSS property from this facility.
2. A finished [layout.Box](../../css-box-layout/layout/composition.go) is reusable
   geometry with ordered placements, bounds, optional baseline, retained output and
   possible cuts. Composition permits overlap and overflow. Physical fitting is
   checked separately. Neither composition nor painting advances a source cursor.
3. A source [content.Box](../../pagelayout/content/document.go#L91) belongs to a
   particular content snapshot. The
   [content adapter](../../pagelayout/content/finished_box.go) knows which source
   occurrences a finished result claims. It also knows when repeating a table header
   is legal.

For example, placing the same finished paragraph twice at disjoint coordinates
can satisfy every geometry check while claiming the same source text twice. The
[checked constructors](../../pagelayout/extension/box.go) call `content.ValidateBox`
in addition to geometric assembly. Reusing an empty spacer carries no such claim.
This is a reason to preserve the two checks even where the constructors have the
same names.

Keep the ability to host a foreign interior in CSS. The
[intrinsic pass](../../css-box-layout/layout/intrinsic.go#L242) asks for width
bounds. CSS resolves the actual width. The
[structural fitter](../../css-box-layout/layout/fit_custom.go#L73) knows how much
height remains after preceding content, margins and opening edges. It also accounts
for closing edges, checks descendant overflow, and carries the exact fixed suffix of
a split box to the next receiver. Recomputing a responsive box at the next width
could change content that was already partially consumed. A standalone client
embedding a diagram or foreign layout can use the same contract.

The engine also
[checks fragment enumeration](../../css-box-layout/layout/fragment_executor.go)
against the declared cuts. A callback can enumerate fitting alternatives, but it
cannot invent a cut or omit a fitting one and report exhaustion. The formatter's
choice of arrangement and the engine's verification of it belong on opposite sides
of this interface.

Move the checked constructors with the facade into `tyse-api/compose`. Put
TeX-like alignment rules, stretch and shrink policies, labels and higher-level
composition there as they become useful. The
[existing `HBox`, `VBox`, `HSpace` and `VSpace` operations](../../css-box-layout/layout/packing.go)
only pack fixed allocations. Their precise rounding is shared with
[vertical cuts](../../css-box-layout/layout/fragmentation.go) and
[sequences](../../css-box-layout/layout/fragment_sequence.go). Keep those primitives
together initially. If the public CSS namespace becomes a problem, an optional
`css-box-layout/pack` could use the same private arithmetic in an internal package.
Extracting the entire box representation would require a reusable lower layer shared
by CSS and other engines. Moving it into an upper package that itself imports layout
would create an import cycle.

## Content and pagination

Move [the existing facade](../../pagelayout/extension/doc.go) as a unit first. Keep
`Content`, `Item`, `LayoutService`, `Selection` and `Execution` together with the
producers, formatters and fragmenters they support. A client can inspect a child and
try several layouts without consuming the parent. A
[selection](../../pagelayout/extension/layout.go) pairs a finished box with progress
and the exact remainder needed to resume through the same service.

The facade's [execution code](../../pagelayout/extension/hook_run.go#L173) can
require a complete issued result for each required child because it knows which
trials the callback was allowed to perform. A composite made from a subset of
children cannot establish a parent continuation. Doing that would require
reconstructing open ancestors, closing edges, pending events and untouched siblings
in the native fitter.

Keep source projection, preparation, continuations, detached output,
[custom block admission and fitting](../../pagelayout/content/block.go) and
[authority to repeat headers](../../pagelayout/content/table_box.go#L201) in
`pagelayout/content`. As a second pass, look at
[content/extension.go](../../pagelayout/content/extension.go).

- `ValidateBox` belongs beside the private source claims. The extra
  `ValidateComposition` check compares the callback's issued trials with its
  returned composition using public operations. Its sole production caller is the
  facade. That extra check could move next to the callback records.
- `ProducerExecutor` has an implementation and a test. The engines reviewed here
  have no production call to `ProduceContent`. TySE can explicitly call
  `Execution.Produce` today. Defer a general producer hook until there is an actual
  point in document processing that consumes it. Keep native preparation and
  checkpoint checks wherever a prepared scope crosses the boundary.

### Two distinct kinds of flow

[BlockFlow](../../pagelayout/block_flow.go) holds a persistent register of
`content.Block` entries. It can try and accept a prefix, including a partial entry
or a zero-height completion. It depends only on content, layout and registers. It
can live beside the facade without pulling in the paginator. One alternative for a
reusable standalone queue is `pagelayout/blockflow`. Choose one home based on who is
expected to use it.

The [document state](../../pagelayout/state.go#L145) instead holds a bank of
`content.Box` entries with a source plan and continuation state.
[Frame trials](../../pagelayout/page_arrangements.go#L99) fit prepared source,
compose fragments and determine which anchors survived.
[Selected frames](../../pagelayout/page.go#L28) carry `content.FitFragment` values.
**Accepting a `BlockFlow` selection cannot advance a document register.** Moving
the packages leaves open how the paginator should admit custom material into a
document flow.

Keep template loading and constraint validation in `pagelayout/template`. Keep
competing arrangements, activation, deferral, scoring, search limits, successor
construction and delivery of frozen pages in the paginator. The
[four-line regression](../../pagelayout/page_test.go#L163) illustrates why. With
room for three lines then two, a local maximum would take three and leave one. The
paginator prefers two and two. A convenience `Fill(MostProgress)` would erase the
winning alternative.

### A possible page arrangement hook

Consider [a row above the main text](../../pagelayout/doc/API.md#L418) anchored
to a paragraph. The extension could distribute widths, format the row and propose
space for it above the main frame. Shrinking that frame could push the very
paragraph that triggered the row onto the next page.

The paginator would refit the main text at the proposed geometry, check that the
anchor is still present or was already active, compare the result with deferral
and construct the successor. The extension could decline to propose an arrangement
without eliminating normal candidates. An interrupted enumeration cannot prove
infeasibility. No extension needs write access to the page state.

## Rendering

Keep [print](../../docrender/print/doc.go) usable directly. It already serves two
independent extension needs. An operation transform edits completed drawing. A
target accepts drawing for an output device. Any client can use either without a
layout engine. [Rewrite](../../docrender/print/rewrite.go) controls emitter lifetime
and discards a failed result. [PDF submission](../../docrender/pdf/target.go) checks
the batch against supported paints and fonts before committing resources. This
guarantee stops at a batch. File publication remains the application's
responsibility.

The concrete coupling worth removing is
[PDFDecorations](../../docrender/adapter/pagelayout/decorations.go#L23). Keep a
common conversion implementation and put the PDF-specific error translation in a
separate adapter. A caller satisfied with neutral conversion errors can already use
`Decorations(page)` since the PDF page implements `print.Target`. Preserve the
specific binding if callers depend on its error classifications.

[TySE currently delivers directly](../../tyse/internal/typeset/render.go#L165).
[The experimental demo](../../tytui/demo/pdf.go#L214) demonstrates capture, optional
rewriting and replay. Let TySE select the path and supply page identity, filter
order and resource lifetime. Use `print.Transform` directly for a simple filter.
Introduce `tyse-api/output` only when there is job-level behavior to express.
Capture retains fonts even for transparent glyphs so they can be recolored. Direct
PDF painting skips those glyphs. Switching paths unconditionally could therefore
change which inputs succeed.

### A useful test case for deciding ownership

Consider [numbered pages](../../tyse/doc/MULTI-SOURCE-CONTENT.md#L150). These
examples describe possible future features.

- Recolor an already painted folio with a drawing transform if the operation is
  identifiable. An operation transform alone cannot add a first mark to an empty
  page.
- A folio in pre-reserved space could use TySE's numbering rules, a separate text
  service to shape and fit the label, and a box paint traversal during delivery.
  Specify overflow handling. A print transform has no shaping service.
- A footer that can push body text to the next page must participate in pagination.
  A numbered table of contents also needs target locations and a bounded
  stabilization strategy owned by the application.

## What the experiments established

Both experiments ran in temporary copies. The measurements use the same dependency
counting method as the production graph above.

| Package or responsibility | Current count | Experimental count |
| --- | ---: | ---: |
| `pagelayout/extension` moved to `tyse-api/compose` | 27 | 27 |
| `BlockFlow` extracted from the root paginator into `tyse-api/flow` | 32 for the root package | 27 |
| `docrender/adapter/pagelayout` with the PDF binding separated | 82 | 37 |
| New `docrender/adapter/pagelayoutpdf` | — | 83 |
| `docrender/print` | 1 | 1 |

**Composition and flow.** After moving the packages and adjusting package
declarations and imports, 56 top-level tests and six examples passed. The full
`pagelayout` suite also passed in a temporary Go workspace after redirecting test
imports, proof paths and the dependency check. This demonstrates that the production
code can move. Independent testing still requires reorganizing the tests.

**Rendering.** Both decoration bindings shared one converter. The neutral adapter
lost its dependencies on PDF and Folio. The adapter, PDF and print tests passed.

The study covered package separation. It did not migrate the application or test an
end-to-end TySE build.

## Suggested migration sequence

1. Initialize `tyse-api` as a separate library module. Move `pagelayout/extension` into
   `tyse-api/compose` and extract `BlockFlow` into `tyse-api/flow`. Update the
   package guides, dependency diagrams and examples together.
2. Preserve independent tests in the same change. Thirteen remaining pagination test
   files import the facade. Move cross-module examples, rendering proofs and
   fixtures up with the API. Split tests that rely on private helpers so native
   invariants remain tested in their own modules. Give the API its own dependency
   checks and run each module outside the workspace as well.
3. Separate the PDF binding and update direct application callers. This change can
   proceed independently of the layout work.
4. Choose a concrete document feature before adding a page hook. Determine whether
   it generates prepared content, proposes a competing placement or edits final
   drawing. Add the smallest missing contract to the engine that must validate its
   result.

## Decisions still open

- Should the standalone pagination library promise the full authoring facade, or
  should `tyse-api` own its evolution?
- Would independent clients use `BlockFlow` enough to justify keeping it in
  `pagelayout/blockflow`?
- Would moving the packing helpers out of the public CSS namespace improve usability
  enough to warrant another package?
- Which custom content should participate in document pagination first? The anchored
  row above would exercise source ownership, refitting and deferral.
- What publication-wide behavior would justify `tyse-api/output` beyond direct use
  of `print.Transform` and `print.Target`?
