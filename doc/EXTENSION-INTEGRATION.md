# Integrating Go extensions into TySE

**Stage B · Proposal for review · 19 December 2026.** The engines already
accept Go callbacks. The next step is to let a user select extensions for
one run of the [TySE executable](../../tyse/README.md). Start with a
generated warning that can span pages. Then let the user print the same
document with less background ink.

The two examples ask different questions. **What belongs in the document?**
The answer can change line and page breaks. **How should the selected
pages look on paper?** By then the positions and breaks are fixed. TySE
can support both decisions while keeping the extensions independent.

## One document, four runs

Imagine a maintenance guide with a placeholder for backup instructions.

```html
<p>Before updating the catalogue, check the following.</p>
<section class="warning" data-tyse-structure="backup"></section>
<p>Continue when the copy is complete.</p>
```

The proposed `admonition` extension recognizes this particular section.
The HTML attribute is a convention of the example. It has no built-in
meaning to the loader. The proposed `printer-friendly` extension works
on drawing operations throughout the publication.

| Extensions selected for this run | Expected result |
| --- | --- |
| None | Ordinary HTML and CSS. The section stays empty and its CSS decoration still applies. |
| `admonition` | TySE inserts the warning. Its heading stays with the first paragraph. The rest can continue into another frame. |
| `printer-friendly` | The ordinary document keeps its page breaks. Background fills disappear and opaque text and list markers become black. |
| Both | The warning occupies exactly the same space as in the admonition-only run. The print policy applies to it and the surrounding text alike. |

One possible command for the combined run is shown below. The extension
names, flag and example inputs are illustrative. Today's CLI accepts
neither extension.

```sh
tyse --html catalogue.html --template pages.html --fonts fonts.yaml \
    --extension admonition --extension printer-friendly \
    --output catalogue-print.pdf
```

The test document should deliberately leave room for the heading alone
at the foot of a frame. With the admonition enabled, both the heading
and first paragraph must move on. Enabling the print policy must leave
that decision intact, even though the colored background disappears.
This is the most useful comparison to make when reviewing the PDFs.

## Where the application fits

The [API refactoring](API-REFACTORING.md#migration-status) established
reusable Go packages and [Stage A](PDF-ADAPTER-PLAN.md) separated the
PDF binding. Today [TySE's module](../../tyse/go.mod) has no dependency
on `tyse-api`. Its [renderer](../../tyse/internal/typeset/render.go)
loads the document without extension resolvers and paints selected pages
directly into PDF.

Stage B would introduce two places where a job can supply callbacks.
The arrows show the order of work during a render.

```text
Manual files or verified publication + page templates
                       │
                       ▼
             Load styled content  ◄── B1 · ResolveStructure
                       │
                       ▼
           Prepare, fit and paginate
                       │
                       ▼
          Close preparation and deliver
             each frozen page in order
                       │
              Output transforms?
           ┌── No ─────┴──── Yes ───┐
           ▼                        ▼
    Direct PDF callbacks      Capture drawing
           │                        │
           │                        ▼
           │                  Rewrite page  ◄── B2 · print.Transform
           │                        │
           │                        ▼
           │                   Replay to PDF
           └───────────┬────────────┘
                       ▼
           Serialize the complete PDF
             and publish on success
```

An **extension** is a named feature the user selects. A **contribution**
is a typed callback it supplies to one stage. A feature could supply
several callbacks. Each stage asks only for the ones it can use. Even
if the user lists the print policy first, content generation always
precedes painting.

| Owner | Responsibility |
| --- | --- |
| `tyse` | Choose extensions for the job, bind callbacks, supply services, report errors and publish output. |
| Extension author | Decide which elements to handle, what to generate or how to change drawing. |
| `tyse-api/compose` | Provide reusable Go helpers for declaring and composing content. |
| `pagelayout` and `css-box-layout` | Validate the host and content, fit paragraphs, enforce keeps, select pages and deliver the selected geometry. |
| `docrender` | Convert drawing, capture and rewrite immutable pages, validate PDF operations and serialize the document. |

Initially the executable would contain a small explicit set of Go
extensions. A possible home for their implementations and selection by
name is `tyse/internal/extensions`. The [CLI](../../tyse/internal/cli/cli.go)
would pass the requested names to [`internal/typeset`](../../tyse/internal/typeset/README.md),
which would connect the resulting callbacks to each render. The extension
implementations would use public library APIs. Neither the engines nor
`tyse-api` would import the application.

This would let users choose features compiled into their copy of TySE.
Adding a new Go implementation would still require building the executable.
The internal selection mechanism can evolve as we learn what extension
authors need.

## B1 · Generate the admonition during loading

Start with the [existing Go example](../compose/structure_example_test.go).
It already demonstrates the [warning across three frames](../compose/testdata/proof/structured-document.svg).
The next test is a finished PDF from TySE using its own input handling,
fonts, page templates and publication code.

1. Both manual and prepared-project inputs converge in
   [`renderLoaded`](../../tyse/internal/typeset/render.go). Just before
   `content.Load`, install the selected resolver on a copy of the
   [content options](../../tyse/internal/typeset/inputs.go). Preserve
   source names and stylesheet order.
2. The resolver examines the copied `content.SourceInfo`. It declines
   unrelated elements. For the matching section, it uses the host's
   resolved text style, requests a bold heading and supplies four
   paragraphs. The backup instructions are fixture text for this proof.
3. The extension returns a [`content.Structure`](../../pagelayout/content/structure.go).
   The loader checks that the host is an empty static block in normal
   main flow. Even a whitespace text node counts as a child. The section
   keeps its source identity, padding, border and background.
4. The document session prepares the generated text alongside the HTML
   paragraphs. The paginator chooses where to break. TySE paints the
   selected fragments through its existing page walker.

The extension's entire break policy fits in the following declaration,
given a heading and three body paragraphs of type `compose.Paragraph`.

```go
return content.NewStructure(
    compose.KeepTogether(heading, first),
    compose.Paragraphs(second, third),
)
```

The opening can wrap, but all its lines must fit in one frame. Later
paragraphs can break across frames and reflow at the next width. If no
eligible frame can take the opening, TySE must report incomplete pagination.

This is a good first integration because it needs no separate text service,
formatter execution or drawing callback. A [responsive interior](CUSTOM-BOXES.md#responsive-interiors)
would also require TySE to manage a formatter during layout trials.
An independent [`BlockFlow`](CUSTOM-BOXES.md#where-blockflow-fits) would
leave the caller responsible for placing a separate queue. Here the
warning belongs between two paragraphs in the main document.

## B2 · Change drawing after page selection

With no output transforms, keep [direct PDF delivery](../../docrender/adapter/pagelayoutpdf/README.md),
including when a content extension is active. With transforms, process
one selected page at a time.

1. Use [`print.CapturePage`](../../docrender/print/README.md#capture-a-complete-page)
   and bind both [neutral callbacks](../../docrender/adapter/pagelayout/README.md)
   to its temporary target. Walk the selected page once.
2. Apply [`print.Rewrite`](../../docrender/print/rewrite.go) for each
   selected transform in order. A transform sees one operation at a
   time. It can emit, replace or omit that operation. Each pass produces
   the immutable page used by the next pass. A failed pass stops delivery.
3. Create a PDF page using the captured dimensions in big points and
   [replay](../../docrender/print/replay.go) the final drawing as one batch.
   Continue with the next selected page.

For the first policy, use [paint roles](../../docrender/doc/API.md#roles-and-producer-decisions)
to distinguish a square bullet, a border strip and a background.
All three can be rectangles.

| Drawing operation | Proposed printer-friendly treatment |
| --- | --- |
| Page, frame or box background fill | Omit it. |
| Opaque text or geometric list marker | Use `WithColor` to replace the ink with opaque black. |
| Transparent or partially transparent text or marker | Preserve the original paint. Invisible text stays invisible. PDF validation still rejects partial alpha. |
| Border or other drawing | Pass it through unchanged. |

The [demo](../../tytui/demo/pdf.go) illustrates the delivery sequence.
TySE can implement its own policy without depending on the demo. This
policy affects every matching operation. A paint role alone cannot
identify the warning's HTML element.

The choice of delivery path has observable consequences. Direct PDF
painting skips transparent glyphs. Capture retains their fonts for possible
recoloring. A decoration conversion failure during neutral capture carries
the print error category, while the direct binding also supplies a PDF
category. Keep the [Stage A guarantees](PDF-ADAPTER-PLAN.md#error-matrix)
for the default path and test failures on each path separately.

## Rules for one job

These are proposed defaults for evaluating the two examples.

- **Selection.** Start each job with an explicit, ordered selection.
  An empty selection preserves today's behavior. Reject unknown or
  duplicate names before rendering. Keep mutable state local to the job.
  Use the same options for both input modes and leave the
  [version 1 project descriptor](../../tyse/doc/PREPARED-PROJECT.md) unchanged.
- **Resolution.** Try structure resolvers in selection order, giving
  each an independent copy of the source facts. The first match wins.
  An error stops loading. If all decline, ordinary processing continues.
  Future fixed and responsive bindings must respect the loader's
  [existing precedence](../../pagelayout/content/load.go).
- **Lifetime.** Close preparation before delivery and keep borrowed
  fonts usable through painting. Capture targets and rewrite emitters
  expire with their callbacks. Release job resources on success, failure
  and cancellation. Complete any cleanup that can fail before publishing.
- **Diagnostics and publication.** Preserve underlying errors and add
  the extension name and source or page context where available. A late
  failure returns no PDF bytes and a zero summary. Keep the existing
  [file protection](../../tyse/internal/typeset/output.go) even if earlier
  pages have already been drawn.

## How to decide whether to go further

**Review B1 on its own first.** Run the example through both input modes.
Check that the heading travels with the first paragraph, the warning
continues correctly and the surrounding text and CSS decoration appear
in the right places. A rejected host or an opening too tall for any frame
must leave an existing destination intact. A subsequent run without the
extension should behave just like a fresh invocation.

**Then compare all four runs.** For each pair that differs only in the
print policy, compare page sizes, glyph positions, drawing order and the
surviving borders. Check the intended paint changes independently. A
transform that fails on a later page should identify the failing extension
and page and leave the previous file intact.

Three design questions are worth revisiting after these experiments.

1. **What should authors configure?** The empty section and fixed backup
   text make a reproducible example. A general admonition needs a source
   for its text and a decision about what readers see when the extension
   is disabled. Ordinary HTML may already be sufficient for many warnings.
2. **When would `tyse-api/output` earn a place?** The printer-friendly
   policy uses `print.Transform` directly. A policy that depends on the
   selected template, chapter or page number could justify a reusable
   description of publication context. A footer that changes the space
   available to body text still belongs in pagination.
3. **Which contracts should become public?** A future Starlark adapter
   could supply the same typed contributions. First establish which
   values an author needs, what can be retained and how failures cross
   each callback boundary. Keep scripting, dynamic loading, a general
   configuration language and new layout hooks outside Stage B.
