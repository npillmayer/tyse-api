# Refactoring the TySE extension API

**Status after B1.8.** All six [migration steps](#migration-status)
are complete. [TySE now uses the Go API](#tyse-application-dependencies)
to offer two content extensions per job.
[`compose`](../compose/README.md) and [`flow`](../flow/README.md) now live in
`tyse-api`. The paginator can [place fixed and responsive interiors and
continue generated paragraphs across frames](CUSTOM-BOXES.md).
The [neutral decoration adapter](#rendering) is independent of PDF and
Folio. A hook for alternative page arrangements remains an open question.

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
authors in `tyse-api`.** The dependency runs from `tyse` to
`tyse-api`. The typesetter chooses extensions for a job, supplies concrete
services and manages their lifetimes. The API packages use the engines'
public contracts without importing `tyse` or its internal packages.

Each engine retains responsibility for validating and changing the state it
owns. Standalone clients can still supply a formatter, a page eligibility rule
or a drawing target without importing either TySE module.

| Client goal | API used by the client | Owner of the final decision |
| --- | --- | --- |
| Measure a paragraph, compose a custom row or try a prefix | [`tyse-api/compose`](../compose/README.md) | `layout` checks geometry and exact cuts, `content` checks source associations, the facade checks callback scope and issued results |
| Fill a separate FIFO of custom blocks | [`tyse-api/flow`](../flow/README.md) | The flow accepts a selection only against its original version |
| Supply template constraints or filter templates | Existing `template.ConstraintLoader` and `pagelayout.TemplateEligibility` | Template loader and paginator respectively |
| Wrap an indivisible warning at the trial width | [`Container.DocumentBlock`](../compose/document_example_test.go) supplies `ResolveContainer` | Page trials borrow `PaginationConfig.Containers`. The selected page retains the finished box. |
| Continue a warning across frames | [`compose.KeepTogether` and `compose.Paragraphs`](../compose/structure_example_test.go) build groups for `content.NewStructure` | `ResolveStructure` binds them to an ordinary block. The structural fitter enforces keeps and the paginator selects the break. |
| Insert a fixed custom box between paragraphs | [`content.LoadOptions.ResolveBox`](../../pagelayout/content/load.go) binds the interior to its source element | CSS fits the wrapper. [`WalkPage`](../../pagelayout/paint/paint.go) visits the selected interior in reading order. |
| Recolor text or suppress backgrounds | Existing `print.Transform` and `print.Rewrite` | `print` constructs a new logical page, the target checks renderability |
| Export to another device | Implement `print.Target` | The destination validates each batch and owns device resources |
| Enable the compiled warning and columns implementations | [Job configuration in `tyse`](../../tyse/internal/typeset/README.md#enable-a-warning-inside-a-panel) | The typesetter owns ordering, resource lifetime, failure handling and publication |

A single module can support separate packages. Avoid a root package that imports
every stage, a second copy of the value types, or a global extension registry. The
engines define the Go interfaces they call. For instance,
[layout.ContainerExecutor](../../css-box-layout/layout/extension.go) lets the CSS
engine ask for an intrinsic measurement or a completed interior. The application
supplies an [execution](../compose/execution.go) that implements the
interface. The engine can call it without importing the facade.

A later Starlark binding could expose the same services through a common namespace.
It would have to preserve capability identity, callback lifetimes and exact
continuations. The Go refactoring can proceed independently of that choice.

## Import graph before extraction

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

The original facade already ran without the root paginator, template solver,
concrete typography or PDF. The move gives `tyse-api` responsibility for the
programming model and its documentation. The production dependency count
stayed at 27. The [current dependency diagram](../../pagelayout/doc/API.md#current-package-dependencies)
shows both packages and the engine interfaces they use.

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
3. A source [content.Box](../../pagelayout/content/document.go) belongs to a
   particular content snapshot. The
   [content adapter](../../pagelayout/content/finished_box.go) knows which source
   occurrences a finished result claims. It also knows when repeating a table header
   is legal.

For example, placing the same finished paragraph twice at disjoint coordinates
can satisfy every geometry check while claiming the same source text twice. The
[checked constructors](../compose/box.go) call `content.ValidateBox`
in addition to geometric assembly. Reusing an empty spacer carries no such claim.
This is a reason to preserve the two checks even where the constructors have the
same names.

Keep the ability to host a foreign interior in CSS. The
[intrinsic pass](../../css-box-layout/layout/intrinsic.go) asks for width
bounds. CSS resolves the actual width. The
[structural fitter](../../css-box-layout/layout/fit_custom.go) knows how much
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

The checked constructors live in `tyse-api/compose`. Put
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

[The composition API](../compose/doc.go) keeps `Content`, `Item`, `LayoutService`,
`Selection` and `Execution` together with the
producers, formatters and fragmenters they support. A client can inspect a child and
try several layouts without consuming the parent. A
[selection](../compose/layout.go) pairs a finished box with progress
and the exact remainder needed to resume through the same service.

The facade's [execution code](../compose/hook_run.go) can
require a complete issued result for each required child because it knows which
trials the callback was allowed to perform. A composite made from a subset of
children cannot establish a parent continuation. Doing that would require
reconstructing open ancestors, closing edges, pending events and untouched siblings
in the native fitter.

Keep source projection, preparation, continuations, detached output,
[custom block admission and fitting](../../pagelayout/content/block.go) and
[authority to repeat headers](../../pagelayout/content/table_box.go) in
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

### Who owns generated paragraphs?

The extension decides which text belongs in an empty host and which
paragraphs must stay together. The [Go helpers](../compose/structure.go)
copy their inputs into neutral group values. A client can also use
`pagelayout/content` directly. [`NewStructure`](../../pagelayout/content/structure.go)
checks text and style and owns an immutable declaration. Each binding
gets fresh occurrence identities. The CSS builder creates ordinary
paragraph descendants under the original block and the document session
prepares them alongside HTML paragraphs.

The [package diagram](../../pagelayout/doc/API.md#current-package-dependencies)
shows why the import direction stays the same. The same three packages
support two different choices about when to commit to geometry.

| Document binding | What crosses the boundary | Commitment at a break |
| --- | --- | --- |
| `ResolveBox` or `ResolveContainer` | `RenderNode.Custom` becomes a `BoxCustom` leaf | Place the entire interior or defer it. Only a deferred responsive interior can be formatted again at another width. |
| `ResolveStructure` | `RenderNode.Generated` becomes descendants of the host `BoxBlock` | Retain selected geometry, open containers and the exact paragraph checkpoint. Reflow the remaining text at the next width. |

The second path needs no formatter, fragmenter or additional register.
An observed byte offset cannot replace the fitter's continuation.

### Two distinct kinds of flow

[BlockFlow](../flow/block_flow.go) holds a persistent register of
`content.Block` entries. It can try and accept a prefix, including a partial entry
or a zero-height completion. It depends only on content, layout and registers. It
lives in `tyse-api/flow` and can be used independently of `tyse-api/compose`.

The [document state](../../pagelayout/state.go) holds a bank of
`content.Box` entries with a source plan and continuation state.
[Frame trials](../../pagelayout/page_arrangements.go) fit prepared source,
compose fragments and determine which anchors survived.
[Selected frames](../../pagelayout/page.go) carry `content.FitFragment` values.
**Accepting a `BlockFlow` selection cannot advance a document register.**
For a box between paragraphs, [`LoadOptions.ResolveBox`](../../pagelayout/content/README.md#insert-a-fixed-box-between-paragraphs)
binds a finished, indivisible box to an empty main-flow block. Both paragraphs
and the custom wrapper stay in one tree. The [acceptance cases](CUSTOM-BOXES-PLAN.md#acceptance-test)
check page selection and painting of the fixed interior after preparation closes.
For [responsive interiors](CUSTOM-BOXES.md#responsive-interiors), `pagelayout/content`
owns source reservations and validates each result. Fixed and responsive
bindings share a [native box check](../../pagelayout/content/finished_box.go)
that keeps paint payloads on their original allocations. The application binds
`compose.Execution` through `layout.ContainerExecutor`. Neither engine imports
the facade, and the execution stays outside frozen pages and continuations.

Keep template loading and constraint validation in `pagelayout/template`. Keep
competing arrangements, activation, deferral, scoring, search limits, successor
construction and delivery of frozen pages in the paginator. The
[four-line regression](../../pagelayout/page_test.go) illustrates why. With
room for three lines then two, a local maximum would take three and leave one. The
paginator prefers two and two. A convenience `Fill(MostProgress)` would erase the
winning alternative.

### A possible page arrangement hook

Consider [a row above the main text](../../pagelayout/doc/API.md#container-formatting-and-page-arrangements) anchored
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

Two public bindings share [one converter](../../docrender/adapter/internal/decoration/callbacks.go)
for pages, frames, boxes and markers. The application chooses the binding
and supplies both callbacks to the same walker.

- [TySE](../../tyse/internal/typeset/render.go) pairs
  [`pagelayoutpdf.Decorations(page)`](../../docrender/adapter/pagelayoutpdf/README.md)
  with `page.PaintFragmentGlyphs`. If two visible border colors prevent
  conversion, callers can detect both `print.ErrUnsupported` and
  `pdf.ErrUnsupported` before the page receives any part of that decoration.
- [The demo](../../tytui/demo/pdf.go) pairs
  [`pagelayout.Decorations(target)`](../../docrender/adapter/pagelayout/README.md)
  with `typography.FragmentGlyphs(target)` for capture, optional rewriting
  and replay. A PDF page can also serve as the target. In either case
  the same conversion failure carries only `print.ErrUnsupported`.

Let TySE select the path and supply page identity, filter
order and resource lifetime. Use `print.Transform` directly for a simple filter.
Introduce `tyse-api/output` only when there is job-level behavior to express.
Capture retains fonts even for transparent glyphs so they can be recolored. Direct
PDF painting skips those glyphs. Switching paths unconditionally could therefore
change which inputs succeed.

### A useful test case for deciding ownership

Consider [numbered pages](../../tyse/doc/MULTI-SOURCE-CONTENT.md#later-page-numbers-and-numbered-contents). These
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

| Package or responsibility | Original count | Experimental count |
| --- | ---: | ---: |
| `pagelayout/extension` moved to `tyse-api/compose` | 27 | 27 |
| `BlockFlow` extracted from the root paginator into `tyse-api/flow` | 32 for the root package | 27 |
| `docrender/adapter/pagelayout` with the PDF binding separated | 82 | 37 |
| New `docrender/adapter/pagelayoutpdf` | — | 83 |
| `docrender/print` | 1 | 1 |

**Composition and flow.** After moving the packages and adjusting package
declarations and imports, 56 top-level tests and six examples passed. The full
`pagelayout` suite also passed in a temporary Go workspace after redirecting test
imports, proof paths and the dependency check. These temporary test imports were removed during the migration.

**Rendering.** Both decoration bindings shared one converter. The neutral adapter
lost its dependencies on PDF and Folio. The adapter, PDF and print tests passed.

The study covered package separation. It did not migrate the application or test an
end-to-end TySE build.

## Migration status

1. **Complete.** The `tyse-api` library module contains [`compose`](../compose/)
   and [`flow`](../flow/). The former `pagelayout/extension` API retains its
   exported names under `compose`. The custom queue operations now use the
   `flow` qualifier. Document pagination remains in `pagelayout`.
2. **Complete with step 1.** Cross-module tests live in
   [`internal/integration`](../internal/integration/) alongside the package
   tests. The [proof fixtures](../compose/testdata/proof/README.md) travel
   with the composition examples. Native preparation, failure and cleanup
   checks remain in the engine. Each module runs its own tests independently.
3. **Complete.** [Fixed custom boxes](CUSTOM-BOXES.md) participate in
   ordinary page selection and painting. See the [verified contract](CUSTOM-BOXES-PLAN.md#checklist)
   and [bookshop proof](../compose/testdata/proof/custom-document.svg).
   Keep `BlockFlow` as a convenience for callers managing their own regions.
4. **Complete.** [Responsive document interiors](RESPONSIVE-BOXES-PLAN.md)
   reflow during ordinary page search. See the [two-width proof](../compose/testdata/proof/responsive-document.svg).
5. **Complete.** [Structured content](STRUCTURED-CONTENT-PLAN.md) supports
   breaks inside a generated document subtree. The [three-frame proof](../compose/testdata/proof/structured-document.svg)
   compares whole paragraphs with a flowing body. Splitting finished
   geometry in document flow remains outside this contract.
6. **Complete.** [The PDF adapter split](PDF-ADAPTER-PLAN.md#6-publish-and-verify-the-split)
   moved direct rendering to `docrender/adapter/pagelayoutpdf` and migrated
   TySE. [Existing PDF callers](../../docrender/adapter/pagelayoutpdf/README.md#migrate-an-existing-pdf-caller)
   change the import and function name. Neutral callers keep their API.

### Production measurements after the PDF split

On 19 December 2026, the [standalone module checks](PDF-ADAPTER-PLAN.md#verification)
used Go 1.27.4 with `GOWORK=off`. Counting nonstandard production
dependencies, excluding each package itself, gave the following results.

| Package in `docrender` | Before extraction | After migration |
| --- | ---: | ---: |
| `adapter/pagelayout` | 82 | 37 |
| `adapter/pagelayoutpdf` | — | 83 |
| `adapter/internal/decoration` | — | 36 |
| `adapter/typography` | 34 | 34 |
| `pdf` | 58 | 58 |
| `print` | 1 | 1 |

The [import tests](../../docrender/adapter/pagelayout/dependencies_test.go)
keep PDF and Folio out of the neutral adapter and shared converter.
The [two-page comparison](../../docrender/adapter/pagelayoutpdf/pdf_target_test.go)
found the same drawing through direct PDF callbacks, neutral callbacks
targeting PDF and unchanged capture followed by replay. The
[TySE failure test](../../tyse/internal/typeset/render_test.go) also
verified that a late decoration error preserves the existing output file.

## TySE application dependencies

The [runnable examples](../../tyse/examples/extensions/README.md) show
where application policy enters the layout. TySE recognizes `data-tyse`
and enables `admonition`, `columns` and `labelled` per job. It chooses
the heading style and keep for a warning, equal tracks for columns
and a row or stack for a label and its description. Other applications
can supply their own producers and formatters through [`compose`](../compose/README.md).

The [B1.8 checks](B1.8-PLAN.md#final-checks) used `GOWORK=off` and
the counting convention of the [original study](#import-graph-before-extraction).
The [C2 checks](C2-PLAN.md#6-publish-the-example-and-assess-the-integration)
found the same counts after adding `labelled`.

| Production package | Reachable packages | Responsibility |
| --- | ---: | --- |
| [`tyse/internal/extensions`](../../tyse/internal/extensions/README.md) | 28 | Its only direct imports outside the standard library are `tyse-api/compose`, `pagelayout/content` and `css-box-layout/layout`. |
| [`tyse/cmd/tyse`](../../tyse/cmd/tyse/README.md) | 122 | The CLI reaches the shared renderer, prepared publication reader, content extensions, font services and `docrender/adapter/pagelayoutpdf`. |

[`internal/typeset`](../../tyse/internal/typeset/pagination.go) connects
the callbacks to the paginator. The extensions package has no dependency
on the command, template solver, root paginator, concrete typography or
PDF. The command does not need `tyse-api/flow`. The Go API remains
independent of the application, and the engines remain independent of
both TySE modules. [Output extensions](OUTPUT-EXTENSIONS.md) and page
arrangement hooks remain separate decisions.

## Decisions still open

- Does a feature such as the anchored row justify a page arrangement hook?
- Would moving the packing helpers out of the public CSS namespace improve usability
  enough to warrant another package?
- What publication-wide behavior would justify `tyse-api/output` beyond direct use
  of `print.Transform` and `print.Target`?
