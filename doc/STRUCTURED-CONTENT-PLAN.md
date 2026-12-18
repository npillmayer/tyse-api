# Implementation plan for extension-generated structured content

**Steps 1 through 8 complete · 18 December 2026.** An extension supplies a warning as a heading
and three paragraphs. One empty HTML element supplies its CSS wrapper. The
ordinary document fitter can put the warning in several frames of different
widths. The heading and first paragraph always travel together.

This builds on the [responsive, indivisible interiors](RESPONSIVE-BOXES-PLAN.md)
work. The loader accepts structured paragraphs through `ResolveStructure`.
`content.Prepare` prepares them alongside HTML text in one session. The
structural fitter enforces declared keeps during pagination. The
[retained painting proof](../compose/testdata/proof/structured-document.svg)
shows both break policies across three frames. The
[compose guide](../compose/README.md#let-a-warning-span-frames) explains
how to run the [Go example](../compose/structure_example_test.go).

## What becomes fixed at a break?

The extension declares the text, styles, order, spacing and legal groupings
once, during loading. Preparation supplies reusable paragraphs. A selected
break fixes the **consumed prefix** and the **exact continuation**. A later
frame supplies the width for the remaining text, even if the break fell
inside a paragraph. Retained pages keep their selected geometry and glyphs.

```text
HTML source       paragraph A    empty section                        paragraph B
                                       │ resolve once
Layout tree       paragraph A    section                              paragraph B
                                 ├─ heading  ┐
                                 ├─ body 1   ┘ keep together
                                 ├─ body 2
                                 └─ body 3

Selected output   A + heading + body 1  │ body 2 + start of 3 │ rest of 3 + B
Content width             426 px        │        220 px       │     426 px
```

The [earlier fragmentation proposal](CUSTOM-BOXES.md#subsequent-work)
concerns a finished box with declared cuts. That remains a separate use
case. A finished `VBox` with `WithVerticalBreaks` already has line breaks
and widths. Its remaining geometry could be too wide for the next frame.
[One page attempt](../../pagelayout/doc/SHIPOUT.md#one-page-attempt)
retains one local winner for a state and template. An alternative that
deferred the box may already be gone when the next frame is tried. Keeping
the remainder as ordinary document content removes that width commitment.
It gives no guarantee that every hard keep can fit every template.

| What the extension knows | Entry point | What the fitter sees |
| --- | --- | --- |
| Finished geometry, such as a chart | `ResolveBox` | One indivisible custom interior |
| How to compose one complete interior at a given width | `ResolveContainer` | One indivisible custom interior per trial |
| Logical paragraphs, with optional keeps | `ResolveStructure` | Ordinary block descendants of the host |
| A separately managed flow of finished blocks | Existing `flow.BlockFlow` | The independent flow's own selections |

The first two document bindings keep their current contracts. This work
requires no partial `BoxCustom` selection, new formatter protocol, private
page search, secondary flow or PDF binding.

## The warning and its acceptance criteria

Start at the HTML boundary. The application maps `backup` to the strings
below. No attribute has a built-in meaning in any library.

```html
<style>
  body { margin: 0; color: #25364b; font-size: 20px; hyphens: none }
  body > p { color: #315958 }
  p { margin: 0 }
  section.warning { padding: 16px; border: 1px solid #bc812c;
                    background-color: #fff1cf; color: #623508 }
</style>
<body><p>Before updating the catalogue, check the following.</p><section
  class="warning" data-tyse-structure="backup"></section><p>Continue when the copy is complete.</p></body>
```

| Key | Generated paragraph | Space before |
| --- | --- | --- |
| H | **Keep a backup** | 0 px |
| P1 | Save a copy of the original catalogue before you replace it. | 4 px |
| P2 | Verify that the backup can be opened and contains all expected entries. | 4 px |
| P3 | Store the backup separately until the installation has completed successfully. | 4 px |

Use the host's resolved text style, with weight 700 for H. Call the ordinary
paragraphs before and after the warning A and B. Use the same pinned Gentium
fixture and shaping services as the [responsive proof](../internal/integration/responsive_document_test.go).

Run two policies. Both keep H and **all** of P1 together. In **whole
paragraphs**, keep P2 and P3 individually. In **flowing body**, allow the
usual line breaks within P2 and P3. A keep still permits line wrapping.

Use three 520 × 520 CSS pixel pages, each with a single main frame at
(0, 0). Select the templates in order through `Eligible` and the next page
number. The table gives observed line counts for the reference fixtures.
The inner width deducts the host's two 16 px paddings and two 1 px borders.

| Frame | Inner width | Whole paragraphs | Flowing body | Host `First / Last` |
| --- | ---: | --- | --- | --- |
| 460 × 150 | 426 | A (1), H (1), P1 (2) | A (1), H (1), P1 (2) | true / false |
| 254 × 171 | 220 | P2 (3) | P2 (3), start of P3 (2) | false / false |
| 460 × 190 | 426 | P3 (2), B (1) | remainder of P3 (1), B (1) | false / true |

The wrapper paints its background and side edges on each fragment, its
top border and padding once at the start, and its bottom padding and border
once at the end. P2 starts 4 px down in frame two. In frame three a fresh
P3 starts 4 px down and a continued P3 starts at 0. A and B lie outside
the wrapper. Exactly one heading appears across all three pages.

## Go declaration and host binding

[`content.LoadOptions`](../../pagelayout/content/load.go) has an optional resolver.

```go
ResolveStructure func(SourceInfo) (Structure, bool, error)
```

`pagelayout/content` owns an opaque, immutable `Structure` and a checked
`NewStructure(groups ...ParagraphGroup) (Structure, error)`. A paragraph
group contains an ordered slice of `StructuredParagraph` and a `KeepTogether`
flag. A paragraph contains a [`TextRequest`](../../pagelayout/content/text.go)
and `SpaceBefore` in CSS pixels. A group with the flag clear contributes
independent paragraphs. A group with the flag set forbids breaks throughout
its range. Grouping adds no painted box, artificial paragraph or padding.

[`tyse-api/compose`](../compose/structure.go) provides construction helpers.
The following resolver sketch uses the four strings above and an
application-owned attribute lookup.

```go
func resolveWarning(src content.SourceInfo) (content.Structure, bool, error) {
    if src.Name != "section" || attr(src, "data-tyse-structure") != "backup" {
        return content.Structure{}, false, nil
    }
    paragraph := func(name, text string, gap float32) compose.Paragraph {
        return compose.Paragraph{
            Text: compose.TextRequest{
                Text: text, Style: src.TextStyle,
                Origin: compose.GeneratedOrigin{Name: "backup." + name},
            },
            SpaceBefore: gap,
        }
    }
    h := paragraph("heading", heading, 0)
    h.Text.Style.Weight = 700
    p1 := paragraph("first", first, 4)
    p2 := paragraph("second", second, 4)
    p3 := paragraph("third", third, 4)
    warning, err := content.NewStructure(
        compose.KeepTogether(h, p1),
        compose.Paragraphs(p2, p3),
    )
    return warning, true, err
}
```

Pass `content.LoadOptions{ResolveStructure: resolveWarning}` to
`content.Load`. Then use the usual `pagelayout.Plan`, `content.Prepare`
and `pagelayout.NewPagination` calls. For the whole-paragraph policy
replace the final group with
`compose.KeepTogether(p2), compose.KeepTogether(p3)`. A single keep around
both would prevent the break between them. `compose.Paragraph` aliases the
neutral paragraph type. Both helpers return neutral group values. Clients
can also construct the same declaration using `content` alone.

The initial vocabulary is deliberately small. Each paragraph has one
resolved style, literal UTF-8 and a named origin. Spacing maps to the
paragraph owner's top margin, subject to normal CSS margin handling.
The host supplies the box style and decoration. Generated children do not
participate in selectors or a second cascade. Extensions that already
produce ordinary HTML paragraphs can continue using them directly.

## Ownership and dependencies

| Layer | Responsibility |
| --- | --- |
| Application or future `tyse` integration | Recognize the host, look up text, choose styles and keeps, supply fonts and templates. |
| `tyse-api/compose` | Construct neutral data, provide the example and prove the public workflow. No live `Content`, `Execution` or `LayoutService` is needed for this binding. |
| `pagelayout/content` | Own resolver admission, generated text storage, source identity, preparation and translation to typed layout input. |
| `css-box-layout/layout` | Build the host and ordinary descendants in one normalization pass. Preserve structural boundaries and enforce legal cuts in the structural fitter. |
| `pagelayout` | Plan the main flow, enumerate frames, compare alternatives and retain selected pages using existing checkpoints. |
| Typography adapters and `pagelayout/paint` | Shape, fit and replay the paragraphs through their existing paths. Keep borrowed fonts available through replay. |

Keep `css-box-layout` independent of `pagelayout` and TySE. Keep
`pagelayout/content` independent of `compose` and concrete typography.
Neither `docrender` nor the Markdown converter needs to change.

## Implementation sequence

### 1. Establish the three-frame reference tests

**Completed in `tyse-api/internal/integration`.**
[`TestStructuredDocumentReference`](../internal/integration/structured_document_test.go)
uses the existing public APIs.

- [x] Extract the shared story, real font setup, frame catalog and selected
  page observations into test helpers. Reuse the existing `backupFormatter`,
  `gentiumPreparation` and `boxFitter`. Scope any shared test refactoring to
  the two warning examples.
- [x] For whole paragraphs, put three empty `div` children in the section.
  Bind each via `ResolveContainer` and its own `DocumentBlock`. The first
  formatter lays out H, a 4 px gap and P1 in a `VBox`. Each other formatter
  lays out one complete paragraph at the requested width.
- [x] For a flowing body, retain the first `div` and replace the other two
  with ordinary HTML `p` children. In both controls give the second and
  third children a 4 px top margin and the first zero. Keep the markup
  compact so whitespace adds no accidental input.
- [x] Assert completion, page count, wrapper bounds and flags, paragraph
  order, line counts and positions from the table. Record selected glyphs,
  colors and source coverage separately from speculative formatter calls.
  Compare equivalent content across fixtures by its role and text, as
  each document has independent source identities.
- [x] Add a roomy one-frame control and a frame with room for A and H
  alone. The latter must leave the entire warning for the next frame.
  Close services and preparation before walking the selected pages twice.

**Exit check passed.** Both policies match the three-frame table. In the
flowing body, frame two consumes the first 38 bytes of P3, including the
space after “the”. The last frame starts with “installation”. The tests
check the exact join separately from glyph coverage because the space at
the break has no glyph.

Both policies produce identical output in a 460 × 396 px frame. With a
460 × 90 px frame first, only A appears there. The complete warning and B
move to the next 460 × 396 px frame. Each of the six selections replays
twice after closure. Step 7 compares the single-host output with these controls.

### 2. Define and validate the neutral declaration

**Completed in [`pagelayout/content`](../../pagelayout/content/structure.go)
and [`tyse-api/compose`](../compose/structure.go).** The helpers copy the
input paragraphs. Only `content.NewStructure` validates the declaration.

- [x] Require at least one group and at least one paragraph per group.
  Reject an empty or entirely collapsible paragraph in this first profile.
  Use the existing whitespace rules, including preserved whitespace under
  `pre`. Leave standalone generated-text behavior unchanged.
- [x] Reuse the [generated text checks](../../pagelayout/content/text.go)
  for valid UTF-8, origin, foreground, resolved style and supported text
  policies. Require finite, nonnegative spacing representable in layout
  units. Preserve the underlying error and identify the group and paragraph.
- [x] Copy all caller-owned slices. Lower the groups to ordered paragraphs
  and disjoint half-open keep ranges over their ordinals. Check bounds and
  reject the zero declaration on admission. Keep declaration construction
  independent of fonts, document identities, width and page state.
- [x] Test post-construction mutation, reused text and names, one-paragraph
  keeps, adjacent keeps, invalid late inputs and both neutral and convenience
  construction. No failure may publish a partially valid declaration.

**Exit check passed for declaration construction.** The
[content tests](../../pagelayout/content/structure_test.go) verify that
copies retain their paragraph values and separate keeps after caller
edits. The [helper tests](../compose/structure_test.go) construct both
warning policies. `StructureError` locates failures by one-based group
and paragraph within that group. Zero indicates an absent coordinate.

`Structure.Valid` rejects the zero value and invalid keep ranges. The private
binding checks it before assigning fresh identities to each occurrence.
The [occurrence tests](../../pagelayout/content/structure_prepare_test.go)
reuse a declaration across hosts and documents through the public loader.

### 3. Build paragraph descendants in the normal CSS tree

**Completed in `css-box-layout/layout`.**
[`RenderNode.Generated`](../../css-box-layout/layout/render.go) accepts
[`GeneratedContent`](../../css-box-layout/layout/generated.go) on an empty
static block. The host remains the only source element. The builder issues
the paragraph descendants directly during normalization.

- [x] Define a layout-only descriptor for paragraph text references,
  resolved box inputs and optional consecutive keep ranges. Layout needs
  text ranges, font size, whitespace, spacing and the owner overflow policy.
  Keep origin names, text lookup, resolved glyph styles and callbacks in
  the adapter. Validate the dedicated input and reject combinations with
  source children, replaced content, a custom interior or unsupported hosts.
- [x] Extend the [block builder](../../css-box-layout/layout/flow.go) to
  issue one `BoxAnonymousBlock → BoxAnonymousInline → BoxText` chain per
  paragraph, using the current builder's ID allocator. Set explicit owner
  and inline styles. Ensure [`setAnonymousStyles`](../../css-box-layout/layout/build_style.go)
  cannot erase the paragraph's font size, whitespace or margin. Apply
  `AllowTextOverflow` only to the exact `pre` owner.
- [x] Have [normalization provenance](../../css-box-layout/layout/provenance.go)
  report the host, paragraph ordinal and issued owner, group and leaf IDs.
  Emit structural boundaries in traversal order. Exclude generated
  descendants from HTML source occurrences using explicit membership.
  `layout.NodeID(0)` is valid for a source supplied by another adapter.
- [x] Require `BuildOptions.ReadText` for generated paragraphs and check
  every text reference. Exercise missing text, malformed ranges,
  invalid keep endpoints and invalid combinations through both tree
  builders, including the path without requested provenance. Return
  located `BuildError` values and no partial result.
- [x] Test two hosts among ordinary siblings, the root as host, one
  real source ID of zero, copied input ownership, [`InlineGroups`](../../css-box-layout/layout/groups.go)
  order and stable structural edges. Compare intrinsic measurement and
  complete layout with equivalent authored paragraphs at both widths.

**Exit check passed.** The [builder tests](../../css-box-layout/layout/generated_test.go)
verify one ordinary `BoxBlock` host with four paragraph owners, as well as
two separate hosts among authored siblings. With a deterministic inline
service, generated and authored blocks have matching intrinsic widths and
complete geometry at 460 and 254 px. The real-font reference tests remain
in step 1.

The binding uses `NormalizationProvenance.GeneratedParagraphs()` to join
host and zero-based ordinal to issued box IDs. `LayoutNode.GeneratedText`
identifies generated leaves independently of the source ID. The builder
copies keep ranges onto the host for the structural fitter.

### 4. Prepare generated and HTML paragraphs in one document

**Completed in `pagelayout/content`.** The
[private binding](../../pagelayout/content/structure_binding.go) works on
the residual projection. Preparation tests use the public loader.
Binding tests exercise the private projection directly.

- [x] Add a private binding helper that lowers a validated declaration
  onto a host before [normalization](../../pagelayout/content/normalize.go).
  Allocate a fresh `TextSourceID` per paragraph occurrence beyond the
  original document's reserved IDs, including excluded and routed sources.
  Check for ID overflow. Register the decoded string in the document text store.
  Keep `validatePartition` and original source coverage checks intact.
- [x] Join builder provenance to the declaration by host and ordinal.
  Validate all owner, group, leaf, tree, style and text correspondences
  exactly once in `indexTree`. Reject missing, duplicate or foreign
  mappings, even for equal strings. Preserve the existing source ID
  equality checks on HTML leaves.
  Never infer group membership from sequential box IDs or matching text.
- [x] Replace snapshot-wide decisions about paragraph origin with
  per-occurrence lookup for [`Box.Info`](../../pagelayout/content/document.go),
  group extraction and errors. Keep the separate distinction between a
  standalone preparation and a prepared document. A standalone
  `NewGeneratedGroup` has a private scope and cannot be grafted into a tree.
- [x] For embedded paragraphs expose the named `GeneratedOrigin` and
  use the host as owner `Context` and `GroupInfo.Source` for diagnostics.
  Leave generated box and text-span `Source` empty. Byte ranges refer to
  the supplied string. Keep standalone context empty. Preserve optional
  `Origin.Template` as metadata. Origin names convey no ownership.
- [x] Use [`extractGroup`](../../pagelayout/content/extract.go) and the
  existing inline whitespace transformation once per extraction. Preserve
  every collapsed-space contributor, style, paint and hyphenation range.
  Check [group validation](../../pagelayout/content/prepare_validate.go)
  and [error enrichment](../../pagelayout/content/prepare_error.go) against
  the particular paragraph, including when names repeat.
- [x] Check [standalone admission](../../pagelayout/content/admission.go)
  by re-extracting the exact group. A copied input with a leaf swapped
  from another paragraph must fail even when both use the same style,
  name and bytes. Preserve source identity during independent preparation.
- [x] Use [`content.Prepare`](../../pagelayout/content/prepare.go) once for
  the mixed document. Validate all inputs before backend work and preserve
  preflight, reverse cleanup on failure and normal session closure.
  `PreparedSnapshot.Document()` must identify the loaded document.
  Check the [responsive declaration guard](../../pagelayout/content/container.go)
  explicitly for standalone input. A generated name alone no longer proves
  that an input is independent of the document.
- [x] Test multibyte text, collapsed whitespace, preserved tabs, forged
  spans from another group, two equal warnings and a failure on the final
  paragraph. Check generated origin and host location through the typography
  bridge. Re-run standalone `PrepareText` and `PrepareGroup` tests.

**Exit check passed.** The [preparation tests](../../pagelayout/content/structure_prepare_test.go)
observe A, H, P1, P2, P3, B in order, each with a separate source identity
and a reusable handle. The prepared document retains its source identity.
HTML inspection still reports an empty section. The snapshot keeps the
supplied text, styles and origins without a resolver, formatter or live
service. Independent preparation preserves the paragraph's document
ownership, so it remains ineligible as a standalone responsive input.

The [binding tests](../../pagelayout/content/structure_binding_test.go)
exercise repeated declarations, reserved IDs, overflow and incorrect
provenance. The [typography test](../../pagelayout/content/structure_bridge_test.go)
prepares mixed text with Gentium Plus. With a required hyphenator absent,
preflight identifies the exact paragraph, named origin, host path and
original byte range before opening a shaping stream.

### 5. Enforce the limited keep rule during structural fitting

**Completed in `css-box-layout/layout`.** A
[paragraph keep](../../css-box-layout/doc/Fitting.md#paragraph-keeps)
constrains where a fit may **end**. Paragraphs still use normal width resolution,
line breaking, spacing, edge calculation and fragment replay.

- [x] In the [fit snapshot](../../css-box-layout/layout/fit_snapshot.go),
  replace the guard against unenforced keeps and its regression test.
  Copy the host's ordered ranges and resolve them to the operations for
  their direct paragraph owners. Preserve all structural positions for
  inspection. Mark cuts strictly inside each range as unavailable,
  including cuts between H and P1. Keep the two outside boundaries legal.
- [x] Apply the rule to [enumeration](../../css-box-layout/layout/fit_enumerate.go).
  Discard partial choices inside kept paragraphs. Explore complete choices
  through the end of the range, suppressing shorter prefixes inside it.
  Check publication centrally, including a partial paragraph whose cursor
  still points at its first operation. Preserve the option to stop before
  the keep. Closing ancestor edges belong with the last consumed child.
- [x] Use the existing `Boundary` distinction between a known unsupported
  cut and an unknown position. Test `Stop` before, inside and after a keep,
  including equivalent edges on adjacent siblings. A detached paragraph
  can still be laid out independently. Its checkpoint cannot advance the
  enclosing document through a forbidden cut.
- [x] Preserve enumeration order among legal alternatives, complete layout,
  deferred vertical checks, empty alternatives, work limits, cancellation
  and early visitor termination. Do not treat interrupted exploration as
  proof of infeasibility. No opening decoration or gap alone counts as
  consuming a keep.
- [x] Test all yielded alternatives at exact fit, just below fit, enough
  for H plus part of P1, a singleton keep, two adjacent keeps and a keep
  that ends the host. A too-tall keep can defer to another frame. If no
  eligible frame can take it, the fitter exhausts its alternatives without
  progress. Never drop content, split the keep or retry empty pages forever.

**Exit check passed.** The [fitting tests](../../css-box-layout/layout/fit_keep_test.go)
use a deterministic line service to inspect every prefix. At 36 px wide,
the fixture fits A, H and P1 in exactly 25 px of height. Just below that
height, only A fits. At 38 px wide the deferred pair wraps into fewer
lines and fits in 23 px including the opening decoration. With the keep
removed, the narrower frame can end after H or within P1.

The fitter retains the structural positions for child projection. It
checks the next operation's paragraph owner and the exact paragraph
position before accepting a stop or publishing a prefix. A projected
host retains its keeps. A detached paragraph can split independently.

### 6. Expose host resolution and verify pagination

**Completed in `pagelayout/content` and `pagelayout`.** The
[loader example](../../pagelayout/content/resolve_structure_example_test.go)
binds a heading and two paragraphs to one empty section.

- [x] Extend the [existing resolver walk](../../pagelayout/content/resolve_box.go)
  and its activation condition. Try `ResolveBox`, `ResolveContainer`,
  then `ResolveStructure` in source order after routing. Each callback
  gets a fresh copy. A match ends resolution for the element. Any error
  aborts loading, including an error paired with a decline.
- [x] Share the original empty, static, non-list block host and supported
  ancestry checks. Reject even whitespace, hidden or routed source children.
  Do not visit suppressed sources, secondary trees or generated paragraphs.
  Preserve normal processing after three declines and when all hooks are nil.
  Test a structured-only configuration and all combinations of precedence.
- [x] Report resolver, host and declaration failures as located `LoadError`
  values. Preserve `errors.Is` and `errors.As`, the host path and any
  paragraph ordinal and underlying cause. Publish no document on a late
  failure. Verify ordinary CSS paint, inheritance and source lookup.
- [x] Check [logical positions and events](../../pagelayout/content/positions.go),
  [empty ranges](../../pagelayout/content/empty.go), `BoundaryAt` and
  [child inspection](../../pagelayout/content/children.go). Use the
  document's real structural provenance for embedded groups. Keep the
  standalone fallback in [`content.Fitter`](../../pagelayout/content/fit.go)
  limited to standalone sources. Generated text counts as material.
- [x] For event affinity use the host to locate generated material in
  HTML source order. Keep byte coverage tied to the generated paragraph.
  Test an anchor enclosing the host and empty anchors on either side.
  Verify a single activation even when the host spans several pages.
- [x] Exercise `pagelayout.Plan` with `break-before: page` on the section
  and on an enclosing block. Require the ordinary block boundary before
  the warning, with no synthetic event inside it. Preserve the existing
  limits of the [dynamic height profile](../../pagelayout/page_constraints.go),
  including when the body itself is the structured host.
- [x] Use ordinary pagination with no `Containers` executor for the
  structured-only story. Retry from the same state in opposite width
  orders and run competing templates. Check exact continuation ownership,
  including a break within P3. Resume from the backend checkpoint and
  open-container state. A line count, byte offset or `LogicalPosition`
  alone cannot reconstruct either.
- [x] Test lack of space after A, an oversized keep, a cancelled attempt,
  a successful retry and a mixed document containing fixed, responsive
  and structured hosts. Expect `SearchInfeasible` only after exhaustive
  failure. Preserve the distinct [outcomes for pruning and limits](../../pagelayout/doc/SHIPOUT.md#searching-one-pagespan).
  Keep the existing indivisibility checks in
  [custom fitting](../../css-box-layout/layout/fit_custom.go) and document
  fragment freezing intact.

**Exit check passed.** The [loader tests](../../pagelayout/content/resolve_structure_test.go)
exercise resolver order, copied source facts, CSS inheritance and atomic
failure. The [position tests](../../pagelayout/content/structure_positions_test.go)
distinguish the host's place in HTML from byte ranges in supplied text.
A stop inside a keep fails even when the paragraph edge is inspectable.

In the [page trials](../../pagelayout/page_structure_test.go), P3 resumes
from the same checkpoint after `abcd`. The remaining `efgh` takes four
lines at 50 px and two at 100 px in either trial order. Neither trial
changes the selected prefix. An enclosing or preceding anchor activates
its note once on page one. A trailing empty anchor activates it once on
page five. Oversized keeps distinguish exhaustive failure from beam
pruning and work limits. The [mixed document](../../pagelayout/responsive_search_test.go)
keeps fixed and responsive interiors intact while the structured host
continues on the next page. Step 7 checks the real-font result through
retained painting.

### 7. Prove the single-host workflow through retained painting

**Completed in `tyse-api/internal/integration`.**
[`TestStructuredDocumentProof`](../internal/integration/structured_proof_test.go)
uses the original empty section, one resolver match and the public
`compose.KeepTogether` and `compose.Paragraphs` helpers.

- [x] Run both policies against the table and the step 1 observations.
  Check the six input groups, four distinct generated identities and one
  wrapper. Verify full-width and narrow trials on the same preparation.
  Assert that loading and preparation never repeat during page search.
- [x] Compare selected paragraph positions, line counts, glyph placement,
  color, sliced edges and spacing. For P3 verify that selected intervals
  join exactly, with no gaps or duplicate coverage, against the processed
  text and original source spans. Branch from the same P3 checkpoint
  into roomy frames with 220 px and 426 px of inner width. Both suffixes
  must cover the same remaining text. Verify the resulting line breaks
  independently and ensure neither trial changes the other.
- [x] Exercise [`paint.WalkPage`](../../pagelayout/paint/paint.go) and
  [glyph replay](../../pagelayout/paint/typography/README.md) twice after
  closing preparation. Seal fitting, measurement and shaping services.
  Keep borrowed fonts alive. Test a visitor failure and a clean replay.
  Verify identical selected-page output and unchanged service counters.
- [x] Generate `compose/testdata/proof/structured-document.svg` with both
  policies using the [SVG helpers](../internal/integration/svg_test.go).
  Compare bytes in ordinary tests. Allow deliberate regeneration through
  `TYSE_API_STRUCTURED_DOCUMENT_PROOF` and inspect the rendered result.
  Investigate differences from the controls before accepting a new golden.

**Exit check passed.** Both policies match the controls in the three-frame,
roomy and deferred layouts. Each policy uses one document preflight and
six prepared groups for all trials. Both opening frames paint identically.
The whole-paragraph policy puts all of P3 in frame three. With a flowing
body, frame two consumes bytes `[0, 38)` of P3, including the unpainted space
after “the”. The original source spans join exactly at that byte.

Starting from the selected second page's successor, the 220 px trial
sets “installation has completed” and “successfully.” on separate lines.
At 426 px the same suffix occupies one line. Both trial orders preserve
the selected pages. A visitor failure at the heading leaves a clean replay
after session closure, with no further layout or shaping calls.

The [SVG comparison](../compose/testdata/proof/structured-document.svg)
shows the six frames at a common scale. The [renderer](../internal/integration/structured_svg_test.go)
translates each frame as a unit. Raster inspection confirmed that the
opening and closing borders appear only once in each row. See the
[proof guide](../compose/testdata/proof/README.md#structured-warning-across-three-frames)
for regeneration.

### 8. Consolidate the API, examples and design documents

**Completed.** The [public example](../compose/structure_example_test.go)
uses the same warning, Gentium Plus faces and frame sizes as the proof.

- [x] Add a runnable public example to [`compose`](../compose/README.md)
  showing the empty host, style copy, two grouping choices, loading,
  preparation, pagination, closure and replay. Explain when to use HTML,
  fixed boxes, responsive interiors, structured paragraphs or `BlockFlow`.
  Document regeneration in the [proof guide](../compose/testdata/proof/README.md).
- [x] Update [custom boxes](CUSTOM-BOXES.md) and the
  [API boundaries](API-REFACTORING.md). Link the completed example from
  the [responsive plan](RESPONSIVE-BOXES-PLAN.md). Keep the distinction
  between an indivisible formatter result and a fragmentable document
  subtree explicit in examples and dependency diagrams.
- [x] In `css-box-layout` update the [algorithm contract](../../css-box-layout/doc/CSS-Algo-Overview.md),
  [tree model](../../css-box-layout/doc/Tree-Type.md),
  [fitting rules](../../css-box-layout/doc/Fitting.md) and
  [extension guide](../../css-box-layout/doc/API.md). Specify generated
  membership, structural positions, permitted stops and keep behavior.
- [x] In `pagelayout` update the [content guide](../../pagelayout/content/README.md),
  [loading](../../pagelayout/doc/CONTENT-LOADING.md),
  [preparation](../../pagelayout/doc/PREPARATION.md),
  [pagination](../../pagelayout/doc/SHIPOUT.md) and [API](../../pagelayout/doc/API.md)
  contracts. Show source versus context, error locations, resource lifetime
  and restrictions. Keep package comments current as each step lands.
- [x] Review ownership, copied data, admission and comments across all
  three modules. Remove duplicated validators and test-only production
  paths. Check the [dependency tests](../internal/integration/dependencies_test.go),
  links and examples. Record completed steps and observed results here.

The [dependency diagram](../../pagelayout/doc/API.md#current-package-dependencies)
and [preparation diagram](../../pagelayout/doc/diagrams/preparation-pipeline.svg)
show how structured paragraphs enter document preparation. Typography
and painting imports in the example are confined to test code. The
production dependencies of `compose` and `flow` are unchanged.

The declaration, tree builder and fitter now share
[`layout.ValidateParagraphKeeps`](../../css-box-layout/layout/generated.go).
Each host receives its own copy of the ranges, even when two hosts share
a declaration. The [binding tests](../../pagelayout/content/structure_binding_test.go)
check this isolation. Text extraction and range validation share the
same UTF-8 boundary check.

**Exit check passed.** `ExampleKeepTogether` prepares a fresh document for
each policy, closes its session and replays the selected pages twice.
Including the surrounding HTML, the line counts per page are `[4 3 3]`
with whole paragraphs and `[4 5 2]` with a flowing body. Both replays
agree. The fixed, responsive and independent flow proofs are unchanged.

## Verification

Builds, vet, full tests and race tests passed in all three modules.
Run the following checks from `tyse-api` to reproduce the results.

```sh
go test ./compose -run '^ExampleKeepTogether$' -count=1 -v
go test ./internal/integration -run '^TestProductionDependencies$' -count=1
go test ./internal/integration -run '^TestStructuredDocument' -count=1
(cd ../css-box-layout && go test ./layout -count=1)
(cd ../css-box-layout && go test ./layout -run '^Test(ValidateParagraphKeeps|ParagraphKeep|Generated)' -count=1)
(cd ../pagelayout && go test ./content -run 'Test(Structure|PrepareStructured|PrepareGroup|PrepareText)' -count=1)
(cd ../pagelayout && go test . ./content -run 'Test(Structured|ResolveStructure)|ExampleLoadOptions_resolveStructure' -count=1)
(cd ../pagelayout && go test ./content ./preparation/typography . ./paint/... -count=1)
go test ./compose ./flow ./internal/integration -count=1

(cd ../css-box-layout && go build ./... && go vet ./... && go test ./... -count=1 && go test -race ./... -count=1)
(cd ../pagelayout && go build ./... && go vet ./... && go test ./... -count=1 && go test -race ./... -count=1)
go build ./... && go vet ./... && go test ./... -count=1 && go test -race ./... -count=1
```

## Completion boundary

A single extension declaration enters the normal content tree. The existing
fitter, paginator and painter carry it across unequal frames under both
policies. The only new break constraint is the explicit keep on consecutive
generated paragraphs.

Leave arbitrary nesting, styled runs in the new declaration, nonempty
host replacement, generated secondary flows, widows and orphans, soft
keeps, repeated headings, page-dependent decorations and splitting
finished formatter output for separate proposals. None is needed to
prove that the last paragraph can resume at a new width.
