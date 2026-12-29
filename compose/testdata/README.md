# Check the composition fixtures

Use [`box-ext-00.json`](box-ext-00.json) to check selection outcomes and
geometry against the [core fixtures](../../../css-box-layout/layout/testdata/extension/README.md).
Run the [checker](../../../css-box-layout/layout/testdata/extension/verify.py)
with Python 3 from the `tyse-api` module root. No fonts are needed.

```sh
(cd ../css-box-layout && python3 layout/testdata/extension/verify.py --content-fixtures ../tyse-api/compose/testdata/box-ext-00.json)
```

Expect 40 core records and 22 records labelled `Pagelayout`, followed by
a successful schema and arithmetic check. If a check fails, search the
JSON for the reported `id`.

## Fixture format

The top-level object has `version: 1` and five nonempty arrays. Each case
has a unique `id` across all five arrays. Keep those identifiers stable.
All lengths are CSS pixels. A size is `[width, height]` and a rectangle
is `[x, y, width, height]`.

| Array | Cases | What to check |
| --- | ---: | --- |
| `selection` | 7 | Compare `valid`, `box_valid`, `progress` and `rest` with the outcome table below. Every trial leaves its input unchanged. |
| `native_spacing` | 2 | `core_case` identifies `native-vbox-spacing` or `native-hbox-spacing`. Add each core origin to its `root_frames` position to obtain `placed_frames`. The vertical border gap is 15 px. |
| `text_bounds` | 4 | The allocation must fit the receiver. Only horizontal text overflow with `allow_text_overflow` may extend beyond it. |
| `generated_text` | 2 | Compare the deterministic line counts below. In `prepare-failure` the cause and source survive, with no valid or partial result. |
| `ownership` | 7 | Each `action` or `input` has an `expect` description. In `independent-local-ids` the same box number belongs to two different snapshots. |

## Selection outcomes

| `outcome` | `valid` | `box_valid` | `progress` | `rest` |
| --- | --- | --- | --- | --- |
| `complete` | true | true | true | `exhausted` |
| `partial` | true | true | true | `exact-remainder` |
| `no-fit` | true | false | false | `same-input` |
| `exhausted` | true | false | false | `same-exhausted-input` |
| `error` or `interrupted` | false | false | false | `invalid` |

The extra complete case, `zero-height-logical-completion`, consumes one
logical unit with a valid 0 × 0 box. Check progress independently of size.

## Paragraph metrics and limits

In `supplied-text-reuse`, each word in `AA BB CC` is 20 px wide. Spaces
are 5 px and lines are 10 px high. Greedy packing without hyphenation
gives intrinsic widths `[20, 70]`. A 70 px receiver takes one line and a
40 px receiver takes three. Both trials use one prepared input.

The checker evaluates the data without calling Go or shaping glyphs.
Use the [box tests](../box_test.go) for source coverage, the
[text tests](../text_test.go) for preparation and reuse, and the
[flow tests](../../flow/block_flow_test.go) for trial acceptance.
For real fonts and painted output, follow the [SVG proof guide](proof/README.md).
