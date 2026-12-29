# Retained Box composition proof

Open a linked SVG in a browser to inspect the selected layout. For each
example the test link leads to the Go code that prepares and paints it.
To compare your own run with these files, [reproduce the proofs](#reproduce-the-proofs).

Start with [box-composition.svg](box-composition.svg) from
[`TestRetainedBoxTextImageProof`](../../../internal/integration/paint_box_test.go).
Look for the raised inline box in the left paragraph. A single 12 px gap
separates it from the right column, where a 40 × 40 px image sits 8 px
above the text. The test lays out the two HTML blocks separately and
assembles them after the preparation and layout services close.

## Supplied-text proof

In [supplied-text.svg](supplied-text.svg), check the alignment of the
image and the green “Page 7” label.
[`TestSuppliedTextRetainedProof`](../../../internal/integration/paint_text_test.go)
prepares the label once, tries widths of 100 and 36 CSS pixels and uses
the wider result. The application supplies “Page 7” as literal text.

## Supplied group proof

[`TestPrepareGroupRetainedProof`](../../../internal/integration/paint_group_test.go)
compares three versions of one paragraph in [supplied-group.svg](supplied-group.svg).
The pale rectangles mark the available space. The left column uses HTML,
the middle passes its complete `GroupInput` to `PrepareGroup`, and the right
uses [`GroupFromStyledText`](../../../../pagelayout/preparation/typography/README.md#author-a-paragraph-with-styledtext).

All three should break just before “Zürich” at 224 px and finish in one
line at 404 px. Check the bold “evening train”, teal “Zürich” and orange
“light” in “sunlight”. The two spaces after “The” collapse to one.

To reproduce the proofs, keep these two font files in the sibling checkouts.

| Gentium Plus face | Path from the module root | SHA-256 |
| --- | --- | --- |
| Regular | `../opentype/testdata/fonts/GentiumPlus-R.ttf` | `fa09788adcc651d77eba7d96f8cc3a600d6484c58e3b4ff79c2b2464dbfea6f8` |
| Bold | `../tytui/demo/testdata/tables/fonts/GentiumPlus-Bold.ttf` | `716c4a16887550b13f40b408df5dad6c410c72a00867c5fe802a9ed483e3fb8d` |

## Custom block flow

[`TestCustomFlowRetainedProof`](../../../internal/integration/paint_block_flow_test.go)
tries the same queue at two widths. In [custom-flow.svg](custom-flow.svg)
the entire panel follows a 12 px spacer. Compare the line breaks at 180
and 260 px. Both panels keep the original and supplied text in order with
an 8 px gap, padding and borders.

## Shallow vertical fragmentation

In [split-flow.svg](split-flow.svg) the first region holds two rows.
The last row keeps its original line breaks when it moves from a 180 px
layout to a 260 px region. Check the opening edge on the first fragment,
the side edges on both and the closing edge on the last.
[`TestSplitFlowRetainedProof`](../../../internal/integration/paint_block_split_test.go)
compares the direct and queued continuations.

## Repeated native table header

[`TestRepeatedTableHeaderProof`](../../../internal/integration/paint_table_test.go)
places five body rows in three regions. In [table-fragments.svg](table-fragments.svg)
check that the header appears three times, the column widths stay fixed
and the rows appear once each, in groups of three, one and one.

## Custom box in document flow

[`TestCustomDocumentProof`](../../../internal/integration/paint_custom_document_test.go)
uses `ResolveBox` for a bookshop's sales chart. In
[custom-document.svg](custom-document.svg) check that the chart falls
between the two HTML paragraphs. The three bars and their labels fit a
476 px interior. The dark host adds 24 px of padding on each side to
fill the 524 px frame.

## Responsive warning in document flow

In [responsive-document.svg](responsive-document.svg) compare the same
warning in two templates. The body takes two lines in a 460 px frame
and three in a 254 px frame. The heading and body stay together on both
pages. [`TestResponsiveDocumentProof`](../../../internal/integration/responsive_document_test.go)
checks the selected page against an independent rendering.

## Structured warning across three frames

[`TestStructuredDocumentProof`](../../../internal/integration/structured_proof_test.go)
compares two break policies in [structured-document.svg](structured-document.svg).
The white rectangles show the frames. Both rows keep the heading with the
first paragraph. Above, the last paragraph moves intact to frame three.
Below, it starts in frame two and resumes at “installation” in the wider
frame. The [Go example](../../structure_example_test.go) checks line counts.

## Reproduce the proofs

From the `tyse-api` module root, leave all `TYSE_API_*_PROOF` variables
unset to check the nine reference files byte for byte.

```sh
GOWORK=off go test -mod=readonly ./internal/integration -run '^Test.*Proof$' -count=1 -v
```

Setting a test's output variable tells it to write a fresh SVG to that
path **in place of comparing**. Use absolute paths because Go runs tests
from the package directory. The following subshell prints a temporary
directory, writes all nine files there and compares each with its reference.
The exports expire when the subshell exits.

```sh
(
    set -e
    dir=$(mktemp -d "${TMPDIR:-/tmp}/tyse-proofs.XXXXXXXX")
    echo "$dir"
    export TYSE_API_BOX_PROOF="$dir/box-composition.svg"
    export TYSE_API_TEXT_PROOF="$dir/supplied-text.svg"
    export TYSE_API_GROUP_PROOF="$dir/supplied-group.svg"
    export TYSE_API_CUSTOM_FLOW_PROOF="$dir/custom-flow.svg"
    export TYSE_API_SPLIT_FLOW_PROOF="$dir/split-flow.svg"
    export TYSE_API_TABLE_FRAGMENTS_PROOF="$dir/table-fragments.svg"
    export TYSE_API_CUSTOM_DOCUMENT_PROOF="$dir/custom-document.svg"
    export TYSE_API_RESPONSIVE_DOCUMENT_PROOF="$dir/responsive-document.svg"
    export TYSE_API_STRUCTURED_DOCUMENT_PROOF="$dir/structured-document.svg"
    GOWORK=off go test -mod=readonly ./internal/integration -run '^Test.*Proof$' -count=1 -v
    for reference in compose/testdata/proof/*.svg
    do
        cmp "$reference" "$dir/${reference##*/}"
    done
)
```

A successful comparison prints nothing. For just one proof, keep its
`export` line, use its exact test name in `-run` and compare only that file.
