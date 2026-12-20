# Integrating Go extensions into TySE

**Stage B1 · Revised proposal for review · 19 December 2026.** An author
should be able to mark an HTML element as an extension call and pass its
**styled children as arguments**. The first design question is how to let
an extension use those children while preserving their place in the
document. We can decide the public Go API and CLI syntax once we have
tested that idea.

Two examples guide the design. They share an authoring convention but
need different services at different times.

| Extension | Arguments | When it runs | Result |
| --- | --- | --- | --- |
| [Admonition](#the-admonition) | Title and styled paragraphs | Once per occurrence during document construction | A generated heading kept with the first authored paragraph, followed by flowing text |
| [Columns formatter](#the-columns-formatter) | Gap and two styled blocks | During measurement and layout, possibly at several widths | One indivisible row of finished child boxes for each composition trial |

[Stage B2](OUTPUT-EXTENSIONS.md) is deferred. This note covers B1 only.

## The admonition

A maintenance guide contains a warning about a particular file. The
author knows the filename and the instructions. The extension supplies
the presentation shared by all such warnings.

```html
<p>Before updating the catalogue, check the following.</p>
<section data-tyse="admonition" class="warning" data-title="Warning">
    <p>Save a copy of <strong>catalogue.db</strong> before replacing it.</p>
    <p>Store the backup on a separate device.</p>
</section>
<p>Continue when the copy is complete.</p>
```

The proposed extension generates a heading from `data-title`, using the
section's text style with a heavier weight. It asks the engine to keep
that heading with the first paragraph. The section keeps its CSS border,
background and padding. The authored paragraphs keep their own styles,
including the emphasis on the filename.

```text
section.warning
    ├── Warning                        generated heading  ┐
    ├── Save a copy of catalogue.db …  authored paragraph ┘ keep together
    └── Store the backup …             authored paragraph   may split
```

This is a **content transformation**. Its result describes reading order
and permitted breaks. The extension can make these decisions before it
knows the frame width. The document session prepares the heading and body
together. The fitter can wrap the opening but must place all of it in one
frame. Later text can continue at a different width.

A useful first proof leaves room for the heading alone at the foot of a
frame. The heading and first paragraph must move together. Make the second
paragraph long enough to continue into a narrower frame. Check that the
filename retains its styling and source range and that the following
paragraph appears exactly once, after the warning.

### What changes from the earlier example?

The [existing example](../compose/structure_example_test.go) uses an empty
`<section data-tyse-structure="backup"></section>`. Its resolver supplies
**all** the paragraphs. The [three-frame proof](../compose/testdata/proof/structured-document.svg)
demonstrates keeps and continuation for that case.

Here only the heading is new. The first body paragraph still belongs to
the author. Copying its text into a new [`compose.Paragraph`](../compose/structure.go)
would give it a generated identity and a single text style. It would lose
the original association between the filename, its emphasis and the
source bytes.

We need a way to combine a generated paragraph with references to
existing children and keep the first two paragraphs together.
The engine would check the references and
retain the original children in the document. The existing
[`content.Structure`](../../pagelayout/content/structure.go) describes
generated paragraphs only. Its [binding](../../pagelayout/content/structure_binding.go)
and the [fitter's keep checks](../../css-box-layout/layout/fit_snapshot.go)
both assume a particular generated paragraph structure.

## The columns formatter

Here the author supplies two blocks. Each should retain its own internal
paragraphs, inline styles and source associations.

```html
<div data-tyse="columns" data-gap="12">
    <div><p>Save the original catalogue.</p></div>
    <div><p>Verify the copy before installing the update.</p></div>
</div>
```

For the first experiment, take two ordinary auto-width blocks with zero
margins, borders and padding. Interpret the gap in CSS pixels. Divide the
remaining content width equally, lay out the two children independently
and align their tops. The taller result determines the height of the row.

| Host content width | Left child | Gap | Right child |
| ---: | ---: | ---: | ---: |
| 412 px | 200 px | 12 px | 200 px |
| 272 px | 130 px | 12 px | 130 px |

This is **container formatting**. At loading time TySE can identify the
formatter and its arguments. During layout the engine may ask for intrinsic
measurements and try several widths. Each composition returns one finished
interior box for the width offered. CSS owns the surrounding host and
its edges. Start with an indivisible row. If it does not fit, the paginator
can defer it and try again at the next frame's width.

The first proof should force that deferral. Verify that both children
wrap at their new widths and that only the selected row appears on the
page. No trial may consume a child or leave an extra copy in ordinary
vertical flow.

### What can we reuse?

[`compose.ComposeRequest`](../compose/hooks.go) already supplies
`Items []Content`, `ContentWidth` and scoped services. A formatter can
request layout of each item and assemble the results with
[`HSpace` and `HBox`](../compose/box.go). A [real-font test](../internal/integration/hook_test.go)
does this for an HTML block and a generated caption in a caller-managed
composition.

The missing step is to do it for **the host's own children during
pagination**. Today's [responsive document binding](../../pagelayout/content/container.go)
accepts whole, independently generated paragraphs. The document fitter
holds its preparation session during callbacks. A composition service
that tries to use that session again encounters
[`content.ErrSessionBusy`](../../pagelayout/doc/API.md#responsive-boxes-in-document-flow).
We need a way for the engine to authorize measurement and layout of just
these child scopes during a trial, while retaining control of the parent.

The row tests one idea behind a flex layout extension. Full CSS Flexbox
also needs property validation, flex item generation and sizing rules.
The [current CSS profile](../../pagelayout/doc/CONTENT-LOADING.md#supported-html-and-css)
checks display values before the extension resolvers run. The example
uses ordinary blocks and an explicit marker. See the [flex formatting
discussion](../../pagelayout/doc/API.md#container-formatting-and-page-arrangements).

## How a name reaches a Go implementation

Today [TySE](../../tyse/go.mod) has no dependency on `tyse-api` and
its [CLI](../../tyse/internal/cli/cli.go) has no extension selection.
The proposal combines a naming convention in HTML with explicit
registration in the application.

| Decision | Proposed owner | Example |
| --- | --- | --- |
| Register an available implementation | The Go application | Associate `columns` with a formatter compiled into TySE. |
| Enable an extension | The typesetting job | Make `columns` available for this publication. |
| Invoke it at a particular place | The document author | Mark a `div` with `data-tyse="columns"` and supply two children. |

The marker names the feature. An author could keep the same markup if
the implementation of `admonition` later changed. The extension interprets
its parameters, such as `data-title` or `data-gap`. CSS classes remain
available for ordinary styling.

For the first experiment, use one name per marked element and one
implementation per enabled name. Resolve the name directly. Two
occurrences of the same name have separate arguments and source identities.
Reject ambiguous registrations and unknown names explicitly requested
by a job. Keep the selection local to the job and avoid mutable global
registration through Go `init` functions.

The spelling `data-tyse` is a proposal. We still need to decide what
happens when a document names an unavailable extension. Ordinary HTML
processing would preserve the warning text and stack the columns. A
diagnostic would help catch misspellings. An explicit fallback policy
could distinguish optional enhancements from required typesetting
instructions. A later selector mapping might also associate existing
markup such as `section.warning` with an implementation.

## What the arguments mean

An invocation has three parts. The **host** supplies identity, attributes
and resolved style context. **Parameters** carry extension-specific values.
**Content** supplies the ordered material enclosed by the host. A call
can also have no content arguments. Keep the existing
[empty-host bindings](CUSTOM-BOXES.md) for extensions that generate
everything themselves.

The distinction between recognizing a call and executing it matters.
The arrows below follow the proposed document workflow.

```text
Parse HTML, resolve CSS and partition flows
                  │
                  ▼
Recognize the marked host and associate its children
                  │
                  ├── Admonition declares the heading and keep
                  ├── TySE binds the columns formatter for later trials
                  ▼
Normalize and prepare the document
                  │
                  ▼
Measure, fit and paginate
                  ├── Admonition follows ordinary paragraph fitting
                  ├── The columns formatter measures and arranges its items
                  ▼
Deliver the selected pages through TySE's existing renderer
```

| Stage | What an extension needs | What exists today |
| --- | --- | --- |
| Recognition | Host facts and named parameters | [`content.SourceInfo`](../../pagelayout/content/document.go) contains copied attributes, text style and child IDs. The IDs alone give no access to the child material. |
| Transformation | Read-only references to participating styled children, usable in a declaration | The [loader](../../pagelayout/content/resolve_box.go) requires an empty host for each existing binding. Mixed authored and generated content needs a new contract. |
| Formatting | Prepared children, constraints and services scoped to the current trial | [`compose.Content`](../compose/content.go) and [`Item.Content()`](../compose/items.go) support prepared scopes. Their use inside a document formatter needs the integration described above. |

A value such as `styled.Text` can represent the style runs of a paragraph.
An entire block can contain several paragraphs and nested boxes.
For an authored block, [`compose.NewContent`](../compose/content.go)
requires a prepared document, which is unavailable during loading.
A common calling convention can expose different operations at each stage.

### Which children count?

[Source children and layout items](../../pagelayout/doc/CONTENT-LOADING.md#from-html-to-unsized-boxes)
can differ. CSS can suppress a child, routing can assign a subtree to
another flow, and normalization can group inline runs or introduce
anonymous blocks. Even the indentation in the examples creates source
text nodes. `Content.Items()` enumerates normalized items.

For the first proof, use direct participating block children in main flow.
Let the engine account for collapsible indentation and verify the mapping
from the author's blocks to layout items. Preserve inline markup inside
each paragraph. Report unsupported mixtures explicitly. A child routed
to another flow must remain there and cannot also be a main-flow argument.

## Ownership and acceptance

**The engine must account for each required child exactly once.** For
these examples, retain source order. The admonition adds a fresh heading
and keeps the original paragraphs. The formatter places each complete
child once in its interior. In both cases the host keeps its CSS decoration
and position between the surrounding paragraphs.

The engine checks that the children belong to this invocation. The
composition service checks that the formatter used layout results
issued for the current trial. Reject omissions,
duplicates and foreign results. Preserve source ranges, anchors and
break obligations, or report unsupported cases explicitly. A finished
box alone cannot [advance a parent or construct its remainder](../../pagelayout/doc/API.md#deriving-a-parent-selection-from-child-selections).
An independent [`BlockFlow`](CUSTOM-BOXES.md#where-blockflow-fits) would
put the caller in charge of a separate queue. Both examples belong in
ordinary document flow.

Keep the [existing module boundaries](API-REFACTORING.md#recommendation).

- `tyse` selects Go implementations, supplies job services and manages
  diagnostics, resource lifetimes and publication. A possible home for
  compiled-in extensions is `tyse/internal/extensions`.
- `tyse-api/compose` offers extension authors checked operations on
  content and finished boxes. Introduce new public helpers only once
  the two examples establish which operations belong together.
- `pagelayout/content` owns the association with the source document,
  preparation and coverage checks. `css-box-layout` owns normalization,
  geometry and fitting. The paginator compares alternatives and freezes
  selections. The engines remain independent of both TySE modules.

## Recommended sequence for B1

1. **Invocation.** Exercise the two named calls on ordinary HTML. Agree
   how a job enables each name and how unknown names are diagnosed.
2. **Content arguments.** Trace the authored children through styling,
   routing, normalization and preparation. Establish which identities
   and styles each callback can inspect and which operations it can request.
3. **Content transformation.** Prove the admonition first. Test the
   generated heading and its keep with an authored, mixed-style paragraph.
4. **Container formatting.** Prove the two-child row at two widths.
   Resolve the document session and child layout questions before
   generalizing the formatter interface.
5. **Document integration.** Check source coverage, deferral, continuation
   and painting in surrounding text, including failure cases. Keep the
   existing empty-host examples working.
6. **Application integration.** Connect the proven bindings to
   [TySE's renderer](../../tyse/internal/typeset/render.go). Both manual
   files and [prepared publications](../../tyse/doc/PREPARED-PROJECT.md)
   should use the same job selection. Preserve stylesheet order and the
   version 1 descriptor. Verify both examples in PDFs from the executable.

On failure or cancellation, release job resources, preserve the cause
and add the extension name and source location where available. Keep
borrowed fonts alive through painting after preparation closes. Preserve
[TySE's publication guarantee](../../tyse/internal/typeset/output.go).
A failed render returns no bytes and a zero summary, leaves the previous
file intact and cannot affect a subsequent job.

## Questions to revisit

- **Nesting.** Could a column contain an admonition? The natural test is
  whether the outer formatter can lay out the transformed child without
  knowing how the inner extension works.
- **Editing children.** What additional rules would allow omission,
  reordering or intentional repetition? A second occurrence needs a
  decision about source identity and anchors.
- **Public API.** Which parts of the invocation should an extension author
  see in Go? Which values can be retained? A future Starlark adapter could
  use the same boundaries once we have answers from both examples.
