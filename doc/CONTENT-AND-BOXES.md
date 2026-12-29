# Content and boxes

A warning has a reading order before it has a width. Its heading can
stay with the first paragraph even though the number of lines is unknown.
The useful distinction is between **what remains to be placed** and
**which geometry has already been chosen**.

| Value | Meaning | What can still change? |
| --- | --- | --- |
| [`content.Box`](../../pagelayout/content/README.md) | A source or normalised box handle | Its source facts identify material. Layout still needs a covered preparation. |
| [`compose.Content`](../compose/content.go) | A whole input, an exact remainder or a declared group | Prepared material can reflow. A custom entry follows its own width and break rules. |
| [`compose.Selection`](../compose/README.md#fill-and-carry-exact-remainders) | One trial's output and exact remainder | The caller chooses whether to keep the result or try the original again. |
| [`content.PreparedInterior`](../../pagelayout/content/interior.go) | A checked sequence or arrangement bound to a particular document host | The fitter can try that binding in different frames while retaining its source and child order. |
| [`compose.Box`](../compose/box.go) | An alias for the immutable `layout.Box` | The caller can place or combine it. Its internal geometry is fixed. |

The same word “box” appears in the source tree and in the result. A
source handle identifies the styled input. The finished box contains
allocations and paintable occurrences. Only the selection connects a
successful placement to the rest of that trial's input.

## Prepared material

Preparation separates the reusable description of a paragraph from the
choice of line breaks for a particular receiver. A snapshot identifies
the covered sources and groups. A matching live session supplies access
to the preparation handles that the backend needs. The document service
borrows that pair. See [service ownership](EXECUTION.md#service-ownership).

Three paths produce reusable material.

- `NewContent` selects a whole covered normal-flow block. Its CSS width
  and edges remain relevant when offered a containing width.
- `PrepareText` prepares literal UTF-8 in one resolved style with a named
  generated origin. The application supplies the final string. A label
  reading “Page 7” carries no connection to the selected page number.
- `PrepareGroup` accepts an unchanged complete paragraph from a snapshot
  or a generated group, including mixed styles and paint spans. A source
  paragraph must be its normal-flow owner's only child. Preparation
  preserves the input's source ranges even when whitespace processing
  changes the byte positions used for fitting.

In the [three-input comparison](../compose/testdata/proof/README.md#supplied-group-proof),
HTML and its supplied group refer to the same original text nodes. The
independently authored paragraph has its own UTF-8 coordinates. All
three break before “Zürich”. Equal appearance does not establish common
source identity. A fresh preparation of the same group still covers the
same source.

## Child scopes

[`Content.Items`](../compose/items.go) exposes the immediate normalised
children that remain. A block can expose block items or an inline group
as a paragraph item. Styled runs inside a paragraph stay together as
one inspection unit. A detached paragraph is a leaf. It can still have
text available even though it has no child items.

Consider blocks containing `ABCD` and `E`. After placing `A`, the first
item still has ordinal 0 and is marked continued. The second keeps
ordinal 1 and is untouched. Extracting the first item with `Item.Content`
gives exactly `BCD`. Finishing it in a separate trial leaves the parent's
remainder at `BCDE`. Rebuilding the first block with `NewContent` starts
at `A` again. [The extraction example](../compose/example_test.go)
checks each view.

A block keeps its own styling and any unconsumed edges. A detached
paragraph takes its line measure from the receiver and omits the
owner's box decoration. Descendants of a service-bound remainder use
the same service, even when a later sibling has yet to start.

An extraction also records its parent and original slot. Binding an
authored host requires the exact handles obtained together from that
host. A second extraction can describe the same source while failing
that check. [Argument tests](../internal/integration/authored_arguments_test.go)
cover repeated hosts, suppressed children and foreign documents.

## Logical sequences and arrangements

A sequence answers **in what order, and where may a break occur?**
An arrangement answers **where does each whole child go at this width?**
These decisions can be combined.

- During authored production, scoped `Sequence` concatenates prepared
  leaves and retains existing keeps. Scoped `Keep` protects the whole
  group. The result is a declaration with ordered leaves and keep ranges.
  It can be inspected but has no layout root of its own.
- `ProduceInterior` checks the final declaration against the original
  host and returns a `content.PreparedInterior` for document fitting.
  The original paragraph owners and the host's CSS edges remain in
  the document. Ordinary fitting can expose breaks outside the keeps.
- `ProduceSequenceChild` checks the declaration for one panel slot and
  returns a usable `Content` rooted at that original child. A prepared
  heading is its first logical item. Keeps introduce no extra items.
  This value can be measured or fitted alone. The parent formatter
  receives the **whole** value in its original slot.
- `NewContainer` associates ordered inputs with a capability. A bound
  formatter chooses the child widths, measures or lays out those inputs
  and places finished boxes. The declaration carries the identity of
  that procedure. The execution supplies the procedure when a width is
  known.

The engine understands the semantics of the declared breaks and checks
the returned geometry. It needs no list of arrangement names. Equal
tracks, a stack and a natural-width label are different application
algorithms with the same contract. The [warning in a column](EXTENSION-INTEGRATION.md#a-warning-in-a-column)
shows how the outer contract limits breaks visible to the paginator.

## Custom blocks and responsive interiors

A document binding preserves the HTML host's position in reading order.
When an application controls the rectangles itself, a custom entry can
instead carry a wrapper supplied through `BlockOptions`. These routes
have different source and continuation requirements.

| Material | In document flow | In caller-supplied rectangles |
| --- | --- | --- |
| Finished geometry | `ResolveBox` supplies a fixed interior. | `NewBoxContent` wraps a fixed box. |
| Generated paragraphs that reflow together | `ResolveContainer` uses `Container.DocumentBlock` with whole independent generated paragraphs. | `NewContainerContent` describes inputs for a bound formatter. |
| Generated paragraphs that may split | `ResolveStructure` supplies unprepared paragraph groups to the document session. | Prepare paragraphs and fill them directly, or declare legal cuts in finished geometry. |
| Original authored children | Bind a checked sequence or an indivisible arrangement to the prepared host. | Extract a prepared scope, or use it as an input to a standalone formatter. |

The three loading resolvers here require an empty static main-flow
host. Even intervening whitespace creates a child. For authored content,
observe the marker and leave the children in place during loading.
[Document binding recipes](../compose/README.md#document-bindings)
show both paths.

A responsive interior is laid out again when an unplaced block is tried
at a new width. The host resolves its own width, borders and padding.
The formatter receives the interior width and returns that allocation
width. A complete interior can overflow. The fitter checks both the
allocation and the retained descendant bounds before placing it.
Compare the [fixed chart](../compose/testdata/proof/custom-document.svg)
with the [responsive warning](../compose/testdata/proof/responsive-document.svg).

## Frozen geometry and source identity

A finished box retains geometry, paint facts, child placements and
the source coverage needed to check composition. `HBox` and `VBox` pack
the existing allocations, including any published margins. `Compose`
permits explicit offsets. None of these operations advances the parent
from which a child was extracted.

There are three different questions about identity.

| Question | Evidence |
| --- | --- |
| Which logical source does this cover? | Qualified `SourceIdentity()` and covered ranges. A local box number can recur in another document. |
| May this callback use this value here? | Its admitted handle, preparation, extraction and, for a checked child, the specific sequence and slot. |
| Where did this result appear? | A placement or paint occurrence in the selected output. A repeated header can have several occurrences. |

Overlapping coordinates are possible. Consuming the same logical text
twice in one assembly fails with `ErrOverlappingContent`. Disjoint exact
fragments can be combined. An empty sourced paragraph may still have
obligations, whereas a spacer claims no text. See the
[coverage tests](../compose/box_test.go) and [repeated header rule](FRAGMENTATION.md#repeated-table-headers).

Keep a box for painting and the exact remainder for resumption. A box
alone carries no service, fitter or resumable checkpoint. Borrowed fonts
and images must remain valid while the box is painted.

[Design index](README.md) · [Execution](EXECUTION.md) · [Fragmentation](FRAGMENTATION.md)
