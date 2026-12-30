# Fragmentation

A formatter may change the height of a warning at every width without
providing a single legal break inside it. Conversely, an ordinary
paragraph can continue in a narrower frame without a formatter. The
first question is **what may the receiver take?** The second is **which
of the legal choices should it take?**

## Choosing a break

| Material | Legal unit of progress | What survives a partial placement? |
| --- | --- | --- |
| Prepared block or paragraph | A structural or paragraph break offered by the fitter | Exact continuation, including pending edges and paragraph state |
| A sequence with keeps | A legal break outside every protected range | The continuation in the same bound order |
| Fixed or responsive document interior, including an authored arrangement | The complete host interior | If it cannot fit, the whole host stays pending |
| Custom entry with declared cuts | A fitting prefix of complete children or row groups | A fixed suffix of the finished geometry |

`Intrinsic` reports width bounds. `Layout` completes the available input
and can retain overflow. Only a finite fit checks the actual receiver.
The fitter considers allocations, retained descendant bounds and the
owner's text overflow policy. A box can be too wide even when its
declared allocation matches the offer.

For [direct filling](../compose/layout.go), `MostProgress` chooses the
furthest logical endpoint after complete enumeration. Equal endpoints
keep stable enumeration order and the exact selected checkpoint.
With explicit enumeration, only `FitExhausted` means every alternative
was considered. A visitor can stop with `FitStopped`. Cancellation, a
work limit or a backend error fails the operation. An interrupted
selection cannot publish a provisional best.

For [document pagination](../../pagelayout/doc/SHIPOUT.md), the engine
can retain shorter alternatives and compare whole sequences of pages.
A template may have several receivers. A frame can stay empty while a
later frame on that page takes the pending block. A trial state is
immutable. Each candidate has its own successor, and only the selected
path determines which source events and register advances reach output.

## Exact continuation and no fit

A successful selection with `Progress()` has a finished box, even if a
zero-height obligation was consumed. Its `Rest()` is the exact suffix or
a valid exhausted value. No fit gives a valid selection without progress
and returns the original input. Already exhausted input also makes no
progress. Check errors first. A failed trial has no valid selection.

A continued paragraph can carry a discretionary break, an inline object
or a consumed space. A section can still owe side and closing edges.
A byte offset describes a position in a test. It cannot reconstruct all
of this state. Continue with the actual remainder and its originating
service, or with the paginator's actual successor. The [unequal-width
example](../compose/README.md#fill-and-carry-exact-remainders) illustrates
the distinction.

At page level, `NoFit` applies to a particular attempt. Exhausting the
available search without a feasible path gives `SearchInfeasible` when
the search was exhaustive. `SearchHeuristicExhausted` reports that
pruning prevented that conclusion. Check both the error and document
completion. An unsuccessful later span preserves completed spans and
the entry state for retry. [Search outcome tests](../internal/integration/columns_search_outcomes_test.go)
distinguish an infeasible catalog from interrupted work.

## Authored paragraph keeps

A keep protects **all lines** in its range. Internal line wrapping is
still allowed. Two independent keeps admit a break between them.
Wrapping them in an outer keep removes that break. The fitter can stop
before a kept group, leaving its opening edges for the next receiver.
A forced stop inside a protected range conflicts with that binding.
The paginator checks effective stops before search. See the
[CSS keep rules](../../css-box-layout/doc/Fitting.md#paragraph-keeps)
and [page trials](../../pagelayout/page_interior_keep_test.go).

### Two policies on the same warning

[`TestAuthoredKeepPages`](../internal/integration/authored_keep_pages_test.go)
uses [the catalogue warning](../internal/integration/authored_pages_test.go)
between paragraphs A and B. The warning has three authored paragraphs,
P1 through P3, and no title in this comparison. The sheet is 520 × 520
CSS px with one main frame. Text uses the [Gentium Plus fixtures](../compose/testdata/proof/README.md#supplied-group-proof)
at 20 px, with 29.296875 px lines. The section has 16 px padding and a
1 px border on each side.

Ordinary HTML and a [flat sequence](../internal/integration/authored_keep_test.go)
give the same breaks. The kept variant groups P1 and P2. In the table,
`∣` separates pages and `[a,b)` denotes processed UTF-8 bytes within one
paragraph, including any consumed trailing space.

| Frame, CSS px | Ordinary or flat, both policies | Kept, default loss | Kept, `LossPolicy{Page: 1}` |
| --- | --- | --- | --- |
| 412 × 200 | A P1 P2[0,136) ∣ P2[136,166) P3 B | A ∣ P1 P2 ∣ P3 B | A ∣ P1 P2 ∣ P3 B |
| 272 × 290 | A P1 P2[0,143) ∣ P2[143,166) P3 B | A ∣ P1 P2 ∣ P3 B | A ∣ P1 P2 P3[0,22) ∣ P3[22,38) B |

The opening needs 17 px plus six lines at 412 px or eight lines at
272 px. With A this totals 222.078125 or 309.96875 px. Neither fits
on page one. Once A has moved out of the way, the narrow frame can
take the opening alone (251.375 px) or also the first line of P3
(280.671875 px). The second cut leaves “separate device.” for page three.

The default score favours the shorter prefix. Splitting P3 saves
16,704 underfill units but costs 10,000,000 units on each side of the
one-line split. With only a page cost, both kept choices cost three
units over three pages. Greater progress breaks the tie.

| Kept result | Page 1 | Page 2 | Page 3 | Total in default loss units |
| --- | ---: | ---: | ---: | ---: |
| Wide, cut after P2 | 1,728,489 | 1,001,303 | 1,000,000 | 3,729,792 |
| Narrow, cut after P2 | 1,636,728 | 1,017,739 | 1,000,000 | 3,654,467 |
| Narrow, cut inside P3, rescored with the default policy | 1,636,728 | 11,001,035 | 11,000,000 | 23,637,763 |

The third row applies `AssessPage` to the page-only winner. Font
metrics and frame dimensions determine the available choices. Policy
determines which legal sequence wins.

## A generated heading

Now keep the bold heading H (“Warning”) with P1 only. P2 is free to
split. [The control](../internal/integration/admonition_reference_test.go)
uses an authored paragraph of weight 700. [The generated version](../internal/integration/admonition_delivery_test.go)
uses the [admonition producer](EXTENSION-INTEGRATION.md#the-admonition).
Both use the same text styles and section edges as above and give the
same breaks.

![Page two ends at byte 88 of P2. The same continuation takes three more P2 lines at 238 px or two at 378 px.](diagrams/warning-continuation.svg)

[Graphviz source](diagrams/warning-continuation.dot)

| Page | Frame, CSS px | Selected content | Lines | Used height, CSS px |
| --- | --- | --- | --- | ---: |
| 1 | 412 × 90 | A | 1 | 29.296875 |
| 2 | 412 × 170 | H, P1, P2[0,88) | 1 + 2 + 2 | 163.484375 |
| 3, narrow | 272 × 260 | P2[88,166), P3, B | 3 + 2 + 2 | 222.078125 |
| 3, wide | 412 × 260 | Same suffix, P3, B | 2 + 1 + 1 | 134.1875 |

The opening alone requires 104.890625 px, so page one shows no section
edge. Page two consumes the space after “Check the first”. On page three
the side edges subtract 34 px. The paragraph resumes as follows.

| Inner width | Remaining P2 lines |
| --- | --- |
| 238 px | and last entries against the<br>original catalogue before you<br>install the update. |
| 378 px | and last entries against the original catalogue<br>before you install the update. |

Only the fragment finishing P3 closes the section. Both final widths
yield 3,456,391 default loss units in this fixture. The different line
counts come from fitting the same checkpoint at a new width.

## Retrying an indivisible panel

In [the columns search](../internal/integration/columns_search_test.go)
C is a panel with two original children, a 12 px gap and the same
29.296875 px line height. At 412 px the two 200 px tracks need
58.59375 px of height. C alone gives `NoFit` in a 412 × 58 px frame.
From the unchanged state, a 272 × 118 px frame takes the complete row
on 130 px tracks. Both children start at their beginning.

| Width | Equal columns | Adaptive Go formatter |
| --- | ---: | ---: |
| 412 px | 58.59375 px | 58.59375 px |
| 272 px | 117.1875 px | 99.890625 px |

The [adaptive example](../internal/integration/columns_formatter_test.go)
stacks below 320 px. Only the stack fits a 272 × 100 px frame. A Go client can
bind either formatter to the same pair of children.

With surrounding paragraphs A and B, a forced 412 × 87 px opening
takes A and leaves the checkpoint before C. At 272 × 148 px, C and B
together occupy 146.484375 px for equal columns or 129.1875 px for the
stack. Reversing the widths with an 87 px opening and a 118 px second
frame gives 87.890625 px for C and B under either policy.

When both templates compete, the [scoring test](../internal/integration/columns_search_outcomes_test.go)
sets page and underfill weights to 100. The narrow opening takes A and
C. B finishes on the wide page for a total of 200 units. Every wide
opening costs at least 244. The formatter supplies geometry at each
offer. The paginator compares the page sequences.

## Declared cuts in finished geometry

These operations apply to custom entries in caller-managed regions.
They do not give an authored document panel internal page breaks.

`WithVerticalBreaks` declares cuts on an undecorated vertical assembly
without a baseline. Each immediate child stays intact. A cut cannot
sit beside a spacer. In a stack of three content-bearing children of
heights 20, 30 and 40 px, a 55 px budget admits 20 and 50 px. Nesting
the first two as one group removes the 20 px alternative. A plain
`VBox` has no such cuts.

Even when a responsive formatter creates the first assembly, a split
leaves an exact **fixed** suffix. It can resume after the formatter
closes. A wider receiver preserves the interior width. A narrower one
can yield no fit. The opening edges occur on the first fragment and
the closing edges on the last. [The split proof](../compose/testdata/proof/README.md#shallow-vertical-fragmentation)
shows this at 180 and 260 px.

### Repeated table headers

[`NewTableContent`](../compose/fragmentation.go) admits a completely
laid-out native table with a repeatable header. Positive group sizes
must cover all body rows in order. With no groups specified, a break is
possible after each row. The same fragmenter capability is required on
every continuation. The fragmenter can offer only declared cuts on the
exact input. It must enumerate every fitting choice before reporting
exhaustion. The fitter rejects missing, duplicate or foreign choices.

Each fragment pays for the header, spacing and applicable decoration.
Only body groups advance the input. A header alone cannot make progress,
and a header with owning events cannot be repeated. The original header
subtree has distinct presentation occurrences. Cell geometry and column
widths stay fixed. In [the five-row example](../internal/integration/paint_table_test.go),
the regions take three, one and one rows. See [the retained table](../compose/testdata/proof/table-fragments.svg).

## Caller-managed BlockFlow acceptance

[`BlockFlow`](../flow/block_flow.go) holds an immutable version of an
ordered register of custom entries with distinct source identities.
`FillBlockFlow` selects the most progress. `EnumerateBlockFlow` lets the
caller compare shorter alternatives. A trial leaves the queue available
for another rectangle.

Check `Progress()` before painting. `Count()` counts only completed
entries. A split in the first entry can give progress with count zero.
Accepting that trial puts the fixed remainder ahead of the untouched
entries. A completed zero-height entry advances too.

`Accept` requires the exact input version. Repeating acceptance against
that version returns the same result. A no-progress trial returns the
original version. Applying a selection to a different version, including
a new queue built from equal entries, fails. Keeping the original version
is sufficient to reject a trial. Neither a box nor queue acceptance
can advance the document paginator. See [the two trials](../flow/README.md#choose-a-trial)
and [partial head tests](../flow/block_split_test.go).

[Design index](README.md) · [Extension integration](EXTENSION-INTEGRATION.md)
