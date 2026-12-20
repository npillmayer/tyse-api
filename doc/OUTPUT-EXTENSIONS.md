# Output extensions for TySE

**Stage B2 · Deferred for reconsideration · 19 December 2026.** This note
preserves the proposed printer-friendly output policy and its integration
with TySE. [Stage B1](EXTENSION-INTEGRATION.md) can proceed independently.
The [current renderer](../../tyse/internal/typeset/render.go) delivers
selected pages directly into PDF. The CLI has no output extension option.

## What should change on paper?

Imagine a maintenance guide with a colored page, shaded frames and a
warning inside a bordered box. A reader wants to save ink when printing
it. Remove the background fills, keep the borders and print opaque text
and list markers in black. Every line, glyph and page break should stay
where the typesetter placed it.

This policy operates after page selection. It can change a warning's ink
regardless of how the warning entered the document. The policy has no
reason to invoke a content resolver or run pagination again.

## Delivery of one selected page

The [PDF adapter split](PDF-ADAPTER-PLAN.md) gives the application two
callback pairs. The arrows below show the proposed runtime choice.

```text
              Selected page from Shipout
                         │
                Output transforms?
            ┌── No ──────┴──── Yes ────┐
            ▼                          ▼
    Direct PDF callbacks        Capture drawing
            │                          │
            │                          ▼
            │                   Rewrite in order
            │                          │
            │                          ▼
            │                   Replay to PDF
            └────────────┬─────────────┘
                         ▼
           Serialize after all pages succeed
```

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

## A printer-friendly transform

Use [paint roles](../../docrender/doc/API.md#roles-and-producer-decisions)
to distinguish a square bullet, a border strip and a background.
All three can be rectangles.

| Drawing operation | Proposed printer-friendly treatment |
| --- | --- |
| Page, frame or box background fill | Omit it. |
| Opaque text or geometric list marker | Use `WithColor` to replace the ink with opaque black. |
| Transparent or partially transparent text or marker | Preserve the original paint. Invisible text stays invisible. PDF validation still rejects partial alpha. |
| Border or other drawing | Pass it through unchanged. |

The [demo](../../tytui/demo/pdf.go) illustrates the delivery sequence.
Its [transform](../../tytui/demo/rewrite.go) shows how to select operations.
TySE can implement its own policy without depending on the demo. This
policy affects every matching operation. A paint role alone cannot
identify the warning's HTML element.

The choice of delivery path has observable consequences. Direct PDF
painting skips transparent glyphs. Capture retains their fonts for possible
recoloring. A decoration conversion failure during neutral capture carries
the print error category, while the direct binding also supplies a PDF
category. Keep the [Stage A guarantees](PDF-ADAPTER-PLAN.md#error-matrix)
for the default path and test failures on each path separately.

## Responsibilities and failure handling

- TySE selects named transforms for one job, fixes their order before
  delivery and keeps mutable state local to the job. The same selection
  should work for manual inputs and prepared publications. The
  [version 1 descriptor](../../tyse/doc/PREPARED-PROJECT.md) can stay unchanged.
- The extension supplies a [`print.Transform`](../../docrender/print/rewrite.go).
  It decides which operations to emit. The capture target and each
  rewrite emitter expire with their respective callbacks.
- [`docrender/print`](../../docrender/doc/API.md#capture-inspection-rewriting-and-replay)
  owns the immutable drawing and the order of operations. The
  [PDF backend](../../docrender/doc/API.md#target-validation-and-pdf-output)
  validates the final batch before changing the destination page.
- TySE closes preparation before delivery, keeps borrowed fonts available
  through painting and releases job resources on success, failure and
  cancellation. It should identify the failing stage, page and applicable
  extension while preserving the original cause. A late failure must
  return no PDF bytes and a zero summary, and preserve the
  [previous output file](../../tyse/internal/typeset/output.go).

## One document, four runs

Use the [authored warning](EXTENSION-INTEGRATION.md#the-admonition) with
room for its generated heading alone at the foot of a frame. Include
colored text, a border and a geometric list marker elsewhere on the page.
The four runs below assume that an inactive admonition leaves its
authored children in ordinary flow. Revisit that assumption when B1
settles how unavailable extensions behave.

| Selection | Expected result |
| --- | --- |
| None | Ordinary HTML and CSS, including the authored warning paragraphs. |
| `admonition` | The generated heading moves with the first paragraph. The rest can continue in another frame. |
| `printer-friendly` | The ordinary document keeps its page breaks. Background fills disappear and opaque text and list markers become black. |
| Both | The heading and warning occupy the same space as in the admonition-only run. The print policy affects the warning and surrounding material alike. |

A possible combined invocation follows. The option, names and inputs
are illustrative.

```sh
tyse --html catalogue.html --template pages.html --fonts fonts.yaml \
    --extension admonition --extension printer-friendly \
    --output catalogue-print.pdf
```

For each pair that differs only in the print policy, compare page sizes,
glyph positions, the relative order of surviving operations and border
geometry. Check the paint changes separately, including transparent text.
Exercise a failing transform on a later page and cancellation before
publication. A fresh render should see none of the previous job's state.

## Questions to reopen

- Does a publication need an ordered selection of several transforms?
  Successive rewrites give each pass a well-defined input and place to
  report failure. Measure the cost before combining passes.
- What should the render summary count if a later policy can remove or
  insert glyphs? The current renderer counts submitted glyph ranges.
- What would justify `tyse-api/output`? The first policy can use
  `print.Transform` directly. A policy that depends on a chapter, page
  number or selected template could justify a reusable description of
  publication context. A transform receives no calls on a blank page.
  Adding the first mark there needs a different operation. A footer that
  changes the available body height belongs in pagination. See the
  [numbering examples](API-REFACTORING.md#a-useful-test-case-for-deciding-ownership).
